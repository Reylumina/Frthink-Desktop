package llm

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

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
	baseURL = anthropicBaseFor(baseURL, provider)
	return &Anthropic{
		baseURL:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		apiKey:     apiKey,
		provider:   provider,
		onUsage:    onUsage,
		httpClient: newHTTPClient(),
	}
}

// anthropicBaseFor repairs a provider saved with an OpenAI-compatible address
// while the Messages protocol is selected: that address has no /v1/messages
// route, so the vendor's Anthropic address replaces it. Any custom address
// edited by the author is left alone.
func anthropicBaseFor(baseURL string, provider models.ProviderSetting) string {
	if provider.EffectiveWireProtocol() != models.WireAnthropicMessages {
		return baseURL
	}
	given := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if provider.Kind == models.ProviderDeepSeek {
		def := strings.TrimRight(models.ProviderDeepSeek.DefaultBaseURL(), "/")
		if strings.EqualFold(given, def) {
			return def + "/anthropic"
		}
		return baseURL
	}
	if provider.Kind != models.ProviderOpenAICompatible {
		return baseURL
	}
	for _, preset := range models.AllOpenAICompatiblePresets() {
		alt := preset.AnthropicBaseURL()
		if alt != "" && strings.EqualFold(given, strings.TrimRight(preset.DefaultBaseURL(), "/")) {
			return alt
		}
	}
	return baseURL
}

func (c *Anthropic) endpoint(subpath string) (string, error) {
	base := c.baseURL
	if subpath == "/messages" && strings.HasSuffix(base, "/messages") {
		return validateEndpoint(base)
	}
	if subpath == "/models" && strings.HasSuffix(base, "/messages") {
		base = strings.TrimSuffix(base, "/messages")
	}
	path := subpath
	if !strings.HasSuffix(base, "/v1") {
		path = "/v1" + subpath
	}
	return validateEndpoint(base + path)
}

func (c *Anthropic) makeRequest(ctx context.Context, subpath string, body []byte, accept string) (*http.Request, error) {
	endpoint, err := c.endpoint(subpath)
	if err != nil {
		return nil, err
	}
	req, err := newHTTPRequest(ctx, endpoint, body, accept)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.apiKey) != "" {
		req.Header.Set("x-api-key", c.apiKey)
	}
	req.Header.Set("anthropic-version", anthropicAPIVersion)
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
	systemTokens := 0
	if len(systemParts) > 0 {
		systemText := strings.Join(systemParts, "\n\n")
		systemTokens = Estimate(systemText)
		if systemTokens >= 1024 {
			body["system"] = []map[string]any{{
				"type":          "text",
				"text":          systemText,
				"cache_control": map[string]any{"type": "ephemeral"},
			}}
		} else {
			body["system"] = systemText
		}
	}
	if len(chat) >= 2 {
		applyAnthropicHistoryBreakpoint(chat)
	}
	forcesTool := applyAnthropicTools(body, request, systemTokens)
	applyAnthropicThinking(body, request, c.provider.ClampThinkingLevel(c.provider.EffectiveThinkingLevel()), forcesTool)
	return json.Marshal(body)
}

func applyAnthropicTools(body map[string]any, request Request, systemTokens int) bool {
	forcesTool := request.ToolChoiceName != ""
	tools := anthropicTools(request.Tools)
	if len(tools) == 0 {
		return false
	}
	if systemTokens >= 1024 {
		tools[len(tools)-1]["cache_control"] = map[string]any{"type": "ephemeral"}
	}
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
	return forcesTool
}

// anthropicAPIVersion is the Messages version that accepts adaptive thinking
// and effort. It also rejects temperature, so the request body leaves it out.
const anthropicAPIVersion = "2026-10-21"

// anthropicThinkingRejected reports the 400 older or newer Claude models return
// for a thinking shape they do not support. Callers retry without it.
func anthropicThinkingRejected(err error) bool {
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Kind != ErrHTTP || apiErr.Status != 400 {
		return false
	}
	body := strings.ToLower(apiErr.Body)
	return strings.Contains(body, "thinking") || strings.Contains(body, "output_config")
}

func applyAnthropicThinking(body map[string]any, request Request, providerLevel models.ThinkingLevel, forcesTool bool) {
	level := effectiveThinkingLevel(request, providerLevel)
	if forcesTool || level == models.ThinkingOff || request.MaxTokens <= 1024 {
		return
	}
	body["thinking"] = map[string]any{"type": "adaptive", "display": "summarized"}
	body["output_config"] = map[string]any{"effort": string(level)}
}

func applyAnthropicHistoryBreakpoint(chat []anthropicMessage) {
	stableIdx := -1
	for i := len(chat) - 2; i >= 0; i-- {
		if chat[i].Role == "assistant" && len(chat[i].Content) > 0 {
			if t, _ := chat[i].Content[len(chat[i].Content)-1]["type"].(string); t == "text" {
				stableIdx = i
				break
			}
		}
	}
	if stableIdx < 0 {
		return
	}
	prefixTokens := 0
	for i := 0; i <= stableIdx; i++ {
		for _, block := range chat[i].Content {
			if text, ok := block["text"].(string); ok {
				prefixTokens += Estimate(text)
			}
		}
	}
	if prefixTokens >= 1024 {
		last := chat[stableIdx].Content[len(chat[stableIdx].Content)-1]
		last["cache_control"] = map[string]any{"type": "ephemeral"}
	}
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
	if err != nil && !req.OmitThinking && anthropicThinkingRejected(err) {
		// Current Claude models reject the manual thinking block. Keep the
		// reply rather than failing the turn: retry once without it.
		req.OmitThinking = true
		if body, err = c.requestBody(req); err == nil {
			resp, err = c.openStream(ctx, body)
		}
	}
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
		if ctx.Err() != nil {
			events <- Event{Type: EventError, Err: normalizeError(ctx.Err())}
			return
		}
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
