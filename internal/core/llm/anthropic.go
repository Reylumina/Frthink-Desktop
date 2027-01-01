package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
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
	systemParts, chat := buildAnthropicConversation(request.Messages)
	body := map[string]any{
		"model":      request.Model,
		"max_tokens": max(1, request.MaxTokens),
		"messages":   chat,
		"stream":     request.Stream,
	}
	systemTokens := applyAnthropicSystem(body, systemParts)
	if len(chat) >= 2 {
		markHistoryBreakpoint(chat)
	}
	forcesTool := applyAnthropicTools(body, request, systemTokens)
	applyAnthropicThinking(body, request, c.provider.ClampThinkingLevel(c.provider.EffectiveThinkingLevel()), forcesTool)
	return json.Marshal(body)
}

type anthropicConversationBuilder struct {
	systemParts []string
	chat        []anthropicMessage
}

func buildAnthropicConversation(messages []models.LLMMessage) ([]string, []anthropicMessage) {
	conv := anthropicConversationBuilder{
		systemParts: make([]string, 0, 1),
		chat:        make([]anthropicMessage, 0, len(messages)),
	}
	for _, message := range messages {
		conv.add(message)
	}
	if len(conv.chat) == 0 {
		conv.chat = append(conv.chat, anthropicMessage{Role: "user", Content: []map[string]any{{"type": "text", "text": " "}}})
	}
	if conv.chat[0].Role == "assistant" {
		conv.chat = append([]anthropicMessage{{Role: "user", Content: []map[string]any{{"type": "text", "text": " "}}}}, conv.chat...)
	}
	return conv.systemParts, conv.chat
}

func (c *anthropicConversationBuilder) add(message models.LLMMessage) {
	switch message.Role {
	case "system":
		if strings.TrimSpace(message.Content) != "" {
			c.systemParts = append(c.systemParts, message.Content)
		}
	case "tool":
		c.appendBlock("user", map[string]any{
			"type":        "tool_result",
			"tool_use_id": message.ToolCallID,
			"content":     message.Content,
		})
	case "assistant":
		c.addAssistant(message)
	default:
		if strings.TrimSpace(message.Content) != "" {
			c.appendBlock("user", map[string]any{"type": "text", "text": message.Content})
		}
	}
}

func (c *anthropicConversationBuilder) addAssistant(message models.LLMMessage) {
	if strings.TrimSpace(message.Content) != "" {
		c.appendBlock("assistant", map[string]any{"type": "text", "text": message.Content})
	}
	for _, call := range message.ToolCalls {
		c.appendBlock("assistant", map[string]any{
			"type":  "tool_use",
			"id":    call.ID,
			"name":  call.FunctionName,
			"input": decodeToolArguments(call.Arguments),
		})
	}
}

func (c *anthropicConversationBuilder) appendBlock(role string, block map[string]any) {
	if last := len(c.chat) - 1; last >= 0 && c.chat[last].Role == role {
		c.chat[last].Content = append(c.chat[last].Content, block)
		return
	}
	c.chat = append(c.chat, anthropicMessage{Role: role, Content: []map[string]any{block}})
}

func applyAnthropicSystem(body map[string]any, systemParts []string) int {
	if len(systemParts) == 0 {
		return 0
	}
	systemText := strings.Join(systemParts, "\n\n")
	systemTokens := Estimate(systemText)
	if systemTokens >= 1024 {
		body["system"] = []map[string]any{{
			"type":          "text",
			"text":          systemText,
			"cache_control": map[string]any{"type": "ephemeral"},
		}}
	} else {
		body["system"] = systemText
	}
	return systemTokens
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
	apiErr, ok := errors.AsType[*Error](err)
	if !ok || apiErr.Kind != ErrHTTP || apiErr.Status != 400 {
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

func markHistoryBreakpoint(chat []anthropicMessage) {
	stableIdx := lastStableAssistantMessage(chat)
	if stableIdx < 0 || anthropicHistoryTokens(chat[:stableIdx+1]) < 1024 {
		return
	}
	last := chat[stableIdx].Content[len(chat[stableIdx].Content)-1]
	last["cache_control"] = map[string]any{"type": "ephemeral"}
}

func lastStableAssistantMessage(chat []anthropicMessage) int {
	if len(chat) < 2 {
		return -1
	}
	for i := range slices.Backward(chat[:len(chat)-1]) {
		if chat[i].Role == "assistant" && len(chat[i].Content) > 0 {
			if t, _ := chat[i].Content[len(chat[i].Content)-1]["type"].(string); t == "text" {
				return i
			}
		}
	}
	return -1
}

func anthropicHistoryTokens(chat []anthropicMessage) int {
	tokens := 0
	for _, message := range chat {
		for _, block := range message.Content {
			if text, ok := block["text"].(string); ok {
				tokens += Estimate(text)
			}
		}
	}
	return tokens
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
		sendStreamError(ctx, events, streamErrorEvent(normalizeError(err), "", ""))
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
		sendStreamError(ctx, events, streamErrorEvent(err, "", ""))
		return
	}
	defer func() { _ = resp.Close() }()

	reader := newAnthropicStream(ctx, req, events, c.onUsage)
	err = NewSSEDecoder(resp).Decode(ctx, func(event SSEEvent) bool {
		if event.Done {
			reader.state.markDone()
			return true
		}
		return reader.consume(event.Data)
	})
	if err != nil {
		reader.state.fail(err)
	}
	reader.finish()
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
		apiErr := readHTTPError(ctx, resp)
		_ = resp.Body.Close()
		return nil, apiErr
	}
	return resp.Body, nil
}
