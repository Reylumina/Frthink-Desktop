package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"frthink/internal/core/models"
)

// Gemini speaks the native Generative Language API.
type Gemini struct {
	baseURL    string
	apiKey     string
	provider   models.ProviderSetting
	onUsage    func(int)
	httpClient *http.Client
}

// NewGemini builds a native Gemini client.
func NewGemini(baseURL, apiKey string, provider models.ProviderSetting, onUsage func(int)) *Gemini {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = provider.BaseURLForDisplay()
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if strings.HasSuffix(strings.ToLower(base), "/v1beta") {
		base = strings.TrimRight(base[:len(base)-len("/v1beta")], "/")
	}
	return &Gemini{
		baseURL:  base,
		apiKey:   apiKey,
		provider: provider,
		onUsage:  onUsage,
		httpClient: &http.Client{
			Timeout: 15 * time.Minute,
			Transport: &http.Transport{
				MaxIdleConnsPerHost: 4,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
}

func (c *Gemini) endpoint(subpath string) (string, error) {
	raw := c.baseURL + "/v1beta" + subpath
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", &Error{Kind: ErrBadURL, Detail: raw}
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", &Error{Kind: ErrBadURL, Detail: raw}
	}
	return raw, nil
}

func (c *Gemini) makeRequest(ctx context.Context, subpath string, body []byte, accept string) (*http.Request, error) {
	endpoint, err := c.endpoint(subpath)
	if err != nil {
		return nil, err
	}
	method := http.MethodGet
	if body != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, &Error{Kind: ErrBadURL, Detail: endpoint}
	}
	req.Header.Set("x-goog-api-key", c.apiKey)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Accept", accept)
	return req, nil
}

func (c *Gemini) requestBody(request Request) ([]byte, error) {
	systemParts := make([]string, 0, 1)
	contents := make([]geminiContent, 0, len(request.Messages))
	toolNames := map[string]string{}
	appendPart := func(role string, part map[string]any) {
		if len(contents) > 0 && contents[len(contents)-1].Role == role {
			contents[len(contents)-1].Parts = append(contents[len(contents)-1].Parts, part)
			return
		}
		contents = append(contents, geminiContent{Role: role, Parts: []map[string]any{part}})
	}
	for _, message := range request.Messages {
		switch message.Role {
		case "system":
			if strings.TrimSpace(message.Content) != "" {
				systemParts = append(systemParts, message.Content)
			}
		case "tool":
			name := toolNames[message.ToolCallID]
			if name == "" {
				name = "tool"
			}
			appendPart("user", map[string]any{
				"functionResponse": map[string]any{
					"name":     name,
					"response": map[string]any{"result": message.Content},
				},
			})
		case "assistant":
			if strings.TrimSpace(message.Content) != "" {
				appendPart("model", map[string]any{"text": message.Content})
			}
			for _, call := range message.ToolCalls {
				toolNames[call.ID] = call.FunctionName
				var args any = map[string]any{}
				if strings.TrimSpace(call.Arguments) != "" {
					if err := json.Unmarshal([]byte(call.Arguments), &args); err != nil {
						args = map[string]any{}
					}
				}
				appendPart("model", map[string]any{
					"functionCall": map[string]any{"name": call.FunctionName, "args": args},
				})
			}
		default:
			if strings.TrimSpace(message.Content) == "" {
				continue
			}
			appendPart("user", map[string]any{"text": message.Content})
		}
	}
	if len(contents) == 0 {
		contents = append(contents, geminiContent{Role: "user", Parts: []map[string]any{{"text": " "}}})
	}

	generation := map[string]any{
		"temperature":     min(max(request.Temperature, 0), 2),
		"maxOutputTokens": max(1, request.MaxTokens),
	}
	forcesTool := request.ToolChoiceName != ""
	level := effectiveThinkingLevel(request, c.provider.EffectiveThinkingLevel())
	if !forcesTool && level != models.ThinkingOff {
		geminiLevel := "HIGH"
		if level == models.ThinkingLow {
			geminiLevel = "LOW"
		}
		generation["thinkingConfig"] = map[string]any{
			"includeThoughts": true,
			"thinkingLevel":   geminiLevel,
		}
	}
	body := map[string]any{
		"contents":         contents,
		"generationConfig": generation,
	}
	if len(systemParts) > 0 {
		body["systemInstruction"] = map[string]any{
			"parts": []map[string]any{{"text": strings.Join(systemParts, "\n\n")}},
		}
	}
	if declarations := geminiTools(request.Tools); len(declarations) > 0 {
		body["tools"] = []map[string]any{{"functionDeclarations": declarations}}
		if request.ToolChoiceName != "" {
			body["toolConfig"] = map[string]any{
				"functionCallingConfig": map[string]any{
					"mode":                 "ANY",
					"allowedFunctionNames": []string{request.ToolChoiceName},
				},
			}
		}
	}
	return json.Marshal(body)
}

func geminiTools(tools []models.LLMToolDefinition) []map[string]any {
	out := make([]map[string]any, 0, len(tools))
	for _, tool := range tools {
		var params any
		if err := json.Unmarshal([]byte(tool.ParametersJSON), &params); err != nil {
			continue
		}
		out = append(out, map[string]any{
			"name":        tool.Name,
			"description": tool.Description,
			"parameters":  params,
		})
	}
	return out
}

// Stream sends a streaming generateContent request.
func (c *Gemini) Stream(ctx context.Context, req Request) <-chan Event {
	events := make(chan Event, 32)
	go func() {
		defer close(events)
		c.runStream(ctx, req, events)
	}()
	return events
}

func (c *Gemini) runStream(ctx context.Context, request Request, events chan<- Event) {
	req := request
	req.Stream = true
	body, err := c.requestBody(req)
	if err != nil {
		events <- Event{Type: EventError, Err: normalizeError(err)}
		return
	}
	resp, err := c.openStream(ctx, req.Model, body)
	if err != nil {
		events <- Event{Type: EventError, Err: err}
		return
	}
	defer func() { _ = resp.Close() }()

	state := newGeminiStream(req, events, c.onUsage)
	scanner := bufio.NewScanner(resp)
	scanner.Buffer(make([]byte, 64*1024), 4<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" {
			continue
		}
		if !state.consume(payload) {
			return
		}
	}
	if err := scanner.Err(); err != nil {
		events <- Event{Type: EventError, Err: normalizeError(err)}
		return
	}
	state.finish()
}

// openStream performs the streaming request and hands back the body, so the
// reading loop carries no HTTP bookkeeping.
func (c *Gemini) openStream(ctx context.Context, model string, body []byte) (io.ReadCloser, error) {
	path := "/models/" + url.PathEscape(model) + ":streamGenerateContent?alt=sse"
	httpReq, err := c.makeRequest(ctx, path, body, "text/event-stream")
	if err != nil {
		return nil, normalizeError(err)
	}
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, normalizeError(err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		return nil, &Error{Kind: ErrHTTP, Status: resp.StatusCode, Body: string(data)}
	}
	return resp.Body, nil
}
