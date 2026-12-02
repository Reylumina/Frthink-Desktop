package llm

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"frthink/internal/core/models"
)

// OpenAI speaks the OpenAI-compatible protocol used by DeepSeek, OpenRouter
// and custom gateways.
type OpenAI struct {
	baseURL    string
	apiKey     string
	provider   models.ProviderSetting
	onUsage    func(int)
	httpClient *http.Client
	sessionID  string
}

// NewOpenAI builds a client. baseURL overrides the provider's address.
func NewOpenAI(baseURL, apiKey string, provider models.ProviderSetting, onUsage func(int)) *OpenAI {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = provider.BaseURLForDisplay()
	}
	return &OpenAI{
		baseURL:  strings.TrimSpace(baseURL),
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
		sessionID: models.NewID(),
	}
}

func (c *OpenAI) trimmedBase() string {
	return strings.TrimRight(c.baseURL, "/")
}

func (c *OpenAI) endpoint(path string, deepSeekBeta bool) (string, error) {
	base := c.trimmedBase()
	if deepSeekBeta && c.provider.IsDeepSeek() {
		if strings.HasSuffix(base, "/v1") {
			base = strings.TrimSuffix(base, "/v1") + "/beta"
		} else if !strings.HasSuffix(base, "/beta") {
			base += "/beta"
		}
	}
	raw := base + path
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", &Error{Kind: ErrBadURL, Detail: raw}
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", &Error{Kind: ErrBadURL, Detail: raw}
	}
	return raw, nil
}

func (c *OpenAI) makeRequest(ctx context.Context, path string, body []byte, accept, attemptID string, deepSeekBeta bool) (*http.Request, error) {
	endpoint, err := c.endpoint(path, deepSeekBeta)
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
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Accept", accept)
	if c.provider.IsOpenCode() {
		req.Header.Set("x-opencode-session", c.sessionID)
	} else if !c.isDeepSeek() {
		req.Header.Set("X-Session-Affinity", c.sessionID)
	}
	if strings.TrimSpace(attemptID) != "" {
		req.Header.Set("Idempotency-Key", attemptID)
	}
	return req, nil
}

func (c *OpenAI) body(req Request) ([]byte, error) {
	return req.JSONBody(
		c.isDeepSeek(),
		c.provider.Kind,
		c.provider.EffectiveThinkingLevel(),
		c.provider.EffectiveReasoningOffStyle(),
	)
}

func (c *OpenAI) isDeepSeek() bool {
	return c.provider.Kind == models.ProviderDeepSeek || c.provider.IsDeepSeek()
}

// Stream sends a streaming request and returns its events. The channel is
// closed after EventFinished or EventError.
func (c *OpenAI) Stream(ctx context.Context, req Request) <-chan Event {
	events := make(chan Event, 32)
	go func() {
		defer close(events)
		c.runStream(ctx, req, events)
	}()
	return events
}

func (c *OpenAI) runStream(ctx context.Context, request Request, events chan<- Event) {
	req := request
	req.Stream = true
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		resp, err := c.openStream(ctx, req)
		if err != nil {
			events <- Event{Type: EventError, Err: normalizeError(err)}
			return
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			c.consumeStream(ctx, resp.Body, req, events)
			return
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		text := string(body)
		lastErr = &Error{Kind: ErrHTTP, Status: resp.StatusCode, Body: text}
		if resp.StatusCode >= 400 && resp.StatusCode < 500 {
			if !c.provider.IsDeepSeek() && req.SendStreamOptions && isUnsupportedStreamOptions(resp.StatusCode, text) {
				req.SendStreamOptions = false
				continue
			}
			if len(req.Tools) > 0 && isUnsupportedTools(resp.StatusCode, text) {
				req.Tools = nil
				req.ToolChoiceName = ""
				req.ParallelToolCalls = nil
				continue
			}
			if stripped, ok := stripTrailingPrefill(req.Messages); ok && isUnsupportedPrefill(resp.StatusCode, text) {
				req.Messages = stripped
				continue
			}
		}
		break
	}
	events <- Event{Type: EventError, Err: lastErr}
}

func (c *OpenAI) openStream(ctx context.Context, req Request) (*http.Response, error) {
	body, err := c.body(req)
	if err != nil {
		return nil, err
	}
	usesPrefixBeta := c.provider.IsDeepSeek() && len(req.Messages) > 0 && req.Messages[len(req.Messages)-1].IsPrefix
	httpReq, err := c.makeRequest(ctx, "/chat/completions", body, "text/event-stream", req.AttemptID, usesPrefixBeta)
	if err != nil {
		return nil, err
	}
	return c.httpClient.Do(httpReq)
}

type streamChunk struct {
	Choices []struct {
		Delta struct {
			Content          string          `json:"content"`
			ReasoningContent string          `json:"reasoning_content"`
			Reasoning        string          `json:"reasoning"`
			ToolCalls        []toolCallDelta `json:"tool_calls"`
			StopReason       string          `json:"stop_reason"`
		} `json:"delta"`
		Message      *completionMessage `json:"message"`
		FinishReason *string            `json:"finish_reason"`
	} `json:"choices"`
	Usage *usage `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Detail  string `json:"detail"`
	} `json:"error"`
	Content          string `json:"content"`
	ReasoningContent string `json:"reasoning_content"`
	StopReason       string `json:"stop_reason"`
}

type toolCallDelta struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
	InputTokens      int `json:"input_tokens"`
	OutputTokens     int `json:"output_tokens"`
	// Cache counters differ by gateway. OpenAI and most compatible
	// services report prompt_tokens_details.cached_tokens, DeepSeek
	// reports prompt_cache_hit_tokens, and some Anthropic-compatible
	// gateways use cache_read_input_tokens.
	PromptTokensDetails  *promptTokensDetails `json:"prompt_tokens_details"`
	PromptCacheHitTokens int                  `json:"prompt_cache_hit_tokens"`
	CacheReadInputTokens int                  `json:"cache_read_input_tokens"`
}

type promptTokensDetails struct {
	CachedTokens int `json:"cached_tokens"`
}

// cacheRead is the part of the prompt the provider served from its cache,
// or 0 when the gateway reports no cache breakdown.
func (u *usage) cacheRead() int {
	if u == nil {
		return 0
	}
	if u.PromptTokensDetails != nil && u.PromptTokensDetails.CachedTokens > 0 {
		return u.PromptTokensDetails.CachedTokens
	}
	if u.PromptCacheHitTokens > 0 {
		return u.PromptCacheHitTokens
	}
	return u.CacheReadInputTokens
}

func (u *usage) prompt() int {
	if u == nil {
		return 0
	}
	if u.PromptTokens > 0 {
		return u.PromptTokens
	}
	return u.InputTokens
}

func (u *usage) completion() int {
	if u == nil {
		return 0
	}
	if u.CompletionTokens > 0 {
		return u.CompletionTokens
	}
	return u.OutputTokens
}

func (u *usage) total() int {
	if u == nil {
		return 0
	}
	if u.TotalTokens > 0 {
		return u.TotalTokens
	}
	return u.prompt() + u.completion()
}

type completionMessage struct {
	Content          string `json:"content"`
	Text             string `json:"text"`
	OutputText       string `json:"output_text"`
	ReasoningContent string `json:"reasoning_content"`
	Reasoning        string `json:"reasoning"`
	Analysis         string `json:"analysis"`
	Thinking         string `json:"thinking"`
	Thought          string `json:"thought"`
	ToolCalls        []struct {
		ID       string `json:"id"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	} `json:"tool_calls"`
}

func (m *completionMessage) text() string {
	if m == nil {
		return ""
	}
	for _, value := range []string{m.Content, m.Text, m.OutputText} {
		if value != "" {
			return value
		}
	}
	return ""
}

func (m *completionMessage) reasoning() string {
	if m == nil {
		return ""
	}
	for _, value := range []string{m.ReasoningContent, m.Reasoning, m.Analysis, m.Thinking, m.Thought} {
		if value != "" {
			return value
		}
	}
	return ""
}
