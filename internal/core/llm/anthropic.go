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

// Anthropic speaks the Messages API at /v1/messages.
type Anthropic struct {
	baseURL    string
	apiKey     string
	provider   models.ProviderSetting
	onUsage    func(int)
	httpClient *http.Client
}

// NewAnthropic builds a Messages API client.
func NewAnthropic(baseURL, apiKey string, provider models.ProviderSetting, onUsage func(int)) *Anthropic {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = provider.BaseURLForDisplay()
	}
	return &Anthropic{
		baseURL:  strings.TrimRight(strings.TrimSpace(baseURL), "/"),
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

func (c *Anthropic) endpoint(subpath string) (string, error) {
	path := subpath
	if !strings.HasSuffix(c.baseURL, "/v1") {
		path = "/v1" + subpath
	}
	raw := c.baseURL + path
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", &Error{Kind: ErrBadURL, Detail: raw}
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", &Error{Kind: ErrBadURL, Detail: raw}
	}
	return raw, nil
}

func (c *Anthropic) makeRequest(ctx context.Context, subpath string, body []byte, accept string) (*http.Request, error) {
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
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Accept", accept)
	return req, nil
}

func (c *Anthropic) requestBody(request Request) ([]byte, error) {
	systemParts := make([]string, 0, 1)
	chat := make([]anthropicMessage, 0, len(request.Messages))
	appendBlock := func(role string, block map[string]any) {
		if len(chat) > 0 && chat[len(chat)-1].Role == role {
			chat[len(chat)-1].Content = append(chat[len(chat)-1].Content, block)
			return
		}
		chat = append(chat, anthropicMessage{Role: role, Content: []map[string]any{block}})
	}
	for _, message := range request.Messages {
		switch message.Role {
		case "system":
			if strings.TrimSpace(message.Content) != "" {
				systemParts = append(systemParts, message.Content)
			}
		case "tool":
			appendBlock("user", map[string]any{
				"type":        "tool_result",
				"tool_use_id": message.ToolCallID,
				"content":     message.Content,
			})
		case "assistant":
			if strings.TrimSpace(message.Content) != "" {
				appendBlock("assistant", map[string]any{"type": "text", "text": message.Content})
			}
			for _, call := range message.ToolCalls {
				var input any = map[string]any{}
				if strings.TrimSpace(call.Arguments) != "" {
					if err := json.Unmarshal([]byte(call.Arguments), &input); err != nil {
						input = map[string]any{}
					}
				}
				appendBlock("assistant", map[string]any{
					"type":  "tool_use",
					"id":    call.ID,
					"name":  call.FunctionName,
					"input": input,
				})
			}
		default:
			if strings.TrimSpace(message.Content) == "" {
				continue
			}
			appendBlock("user", map[string]any{"type": "text", "text": message.Content})
		}
	}
	if len(chat) == 0 {
		chat = append(chat, anthropicMessage{Role: "user", Content: []map[string]any{{"type": "text", "text": " "}}})
	}
	if chat[0].Role == "assistant" {
		chat = append([]anthropicMessage{{Role: "user", Content: []map[string]any{{"type": "text", "text": " "}}}}, chat...)
	}

	body := map[string]any{
		"model":      request.Model,
		"max_tokens": max(1, request.MaxTokens),
		"messages":   chat,
		"stream":     request.Stream,
	}
	if len(systemParts) > 0 {
		systemText := strings.Join(systemParts, "\n\n")
		if Estimate(systemText) >= 1024 {
			body["system"] = []map[string]any{{
				"type":          "text",
				"text":          systemText,
				"cache_control": map[string]any{"type": "ephemeral"},
			}}
		} else {
			body["system"] = systemText
		}
	}
	forcesTool := request.ToolChoiceName != ""
	if tools := anthropicTools(request.Tools); len(tools) > 0 {
		body["tools"] = tools
		if forcesTool {
			choice := map[string]any{"type": "tool", "name": request.ToolChoiceName}
			if request.ParallelToolCalls != nil && !*request.ParallelToolCalls {
				choice["disable_parallel_tool_use"] = true
			}
			body["tool_choice"] = choice
		} else if request.ParallelToolCalls != nil && !*request.ParallelToolCalls {
			body["tool_choice"] = map[string]any{"type": "auto", "disable_parallel_tool_use": true}
		}
	}

	level := effectiveThinkingLevel(request, c.provider.EffectiveThinkingLevel())
	temperature := min(max(request.Temperature, 0), 1)
	if !forcesTool && level != models.ThinkingOff && request.MaxTokens > 1024 {
		budget := 0
		switch level {
		case models.ThinkingLow:
			budget = 2048
		case models.ThinkingHigh:
			budget = 8192
		case models.ThinkingMax:
			budget = 16384
		}
		budget = min(budget, request.MaxTokens-1)
		if budget >= 1024 {
			body["thinking"] = map[string]any{"type": "enabled", "budget_tokens": budget}
			temperature = 1
		}
	}
	body["temperature"] = temperature
	return json.Marshal(body)
}

func effectiveThinkingLevel(request Request, providerLevel models.ThinkingLevel) models.ThinkingLevel {
	if request.OmitThinking || request.ForceThinkingDisabledLiteral {
		return models.ThinkingOff
	}
	if request.Thinking != nil {
		if !*request.Thinking {
			return models.ThinkingOff
		}
		if providerLevel.Rank() < models.ThinkingHigh.Rank() {
			return models.ThinkingHigh
		}
	}
	return providerLevel
}

func anthropicTools(tools []models.LLMToolDefinition) []map[string]any {
	out := make([]map[string]any, 0, len(tools))
	for _, tool := range tools {
		var params any
		if err := json.Unmarshal([]byte(tool.ParametersJSON), &params); err != nil {
			continue
		}
		out = append(out, map[string]any{
			"name":         tool.Name,
			"description":  tool.Description,
			"input_schema": params,
		})
	}
	return out
}

// Stream sends a streaming Messages API request.
func (c *Anthropic) Stream(ctx context.Context, req Request) <-chan Event {
	events := make(chan Event, 32)
	go func() {
		defer close(events)
		c.runStream(ctx, req, events)
	}()
	return events
}

func (c *Anthropic) runStream(ctx context.Context, request Request, events chan<- Event) {
	req := request
	req.Stream = true
	body, err := c.requestBody(req)
	if err != nil {
		events <- Event{Type: EventError, Err: normalizeError(err)}
		return
	}
	resp, err := c.openStream(ctx, body)
	if err != nil {
		events <- Event{Type: EventError, Err: err}
		return
	}
	defer func() { _ = resp.Close() }()

	state := newAnthropicStream(req, events, c.onUsage)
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

// openStream performs the request and hands back the body of a successful
// stream, so the reading loop below carries no HTTP bookkeeping.
func (c *Anthropic) openStream(ctx context.Context, body []byte) (io.ReadCloser, error) {
	httpReq, err := c.makeRequest(ctx, "/messages", body, "text/event-stream")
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

func boolPointer(value bool) *bool { return &value }
