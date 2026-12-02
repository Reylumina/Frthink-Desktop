package llm

import (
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

// OpenAIResponses speaks the OpenAI Responses API at POST /responses.
type OpenAIResponses struct {
	baseURL    string
	apiKey     string
	provider   models.ProviderSetting
	onUsage    func(int)
	httpClient *http.Client
}

// NewOpenAIResponses builds a stateless Responses API client.
func NewOpenAIResponses(baseURL, apiKey string, provider models.ProviderSetting, onUsage func(int)) *OpenAIResponses {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = provider.BaseURLForDisplay()
	}
	return &OpenAIResponses{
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
	}
}

func (c *OpenAIResponses) endpoint(path string) (string, error) {
	base := strings.TrimRight(c.baseURL, "/")
	if base == "" {
		return "", &Error{Kind: ErrBadURL, Detail: c.baseURL}
	}
	var target string
	switch path {
	case "/responses":
		if strings.HasSuffix(base, "/responses") {
			target = base
		} else {
			target = base + "/responses"
		}
	case "/models":
		if strings.HasSuffix(base, "/responses") {
			target = strings.TrimSuffix(base, "/responses") + "/models"
		} else {
			target = base + "/models"
		}
	default:
		target = base + path
	}
	parsed, err := url.Parse(target)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", &Error{Kind: ErrBadURL, Detail: target}
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", &Error{Kind: ErrBadURL, Detail: target}
	}
	return target, nil
}

func (c *OpenAIResponses) makeRequest(ctx context.Context, path string, body []byte, accept, attemptID string) (*http.Request, error) {
	endpoint, err := c.endpoint(path)
	if err != nil {
		return nil, err
	}
	method := http.MethodGet
	var reader io.Reader
	if body != nil {
		method = http.MethodPost
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, &Error{Kind: ErrBadURL, Detail: endpoint}
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", accept)
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	if strings.TrimSpace(attemptID) != "" {
		req.Header.Set("Idempotency-Key", attemptID)
	}
	return req, nil
}

func resolveResponsesThinking(req Request, providerLevel models.ThinkingLevel) models.ThinkingLevel {
	if req.OmitThinking || req.ForceThinkingDisabledLiteral {
		return models.ThinkingOff
	}
	if req.Thinking != nil {
		if !*req.Thinking {
			return models.ThinkingOff
		}
		if providerLevel.Rank() >= models.ThinkingHigh.Rank() {
			return providerLevel
		}
		return models.ThinkingHigh
	}
	return providerLevel
}

// ResponsesJSONBody builds the /responses payload matching OpenAIResponsesClient.
func (r Request) ResponsesJSONBody(providerLevel models.ThinkingLevel, offStyle models.ReasoningOffStyle) ([]byte, error) {
	systemParts := make([]string, 0, 2)
	inputItems := make([]map[string]any, 0, len(r.Messages))

	for _, msg := range r.Messages {
		if msg.Role == "system" {
			if strings.TrimSpace(msg.Content) != "" {
				systemParts = append(systemParts, msg.Content)
			}
			continue
		}
		if msg.Role == "tool" {
			inputItems = append(inputItems, map[string]any{
				"type":    "function_call_output",
				"call_id": msg.ToolCallID,
				"output":  msg.Content,
			})
			continue
		}
		if msg.Role == "assistant" && len(msg.ToolCalls) > 0 {
			if strings.TrimSpace(msg.Content) != "" {
				inputItems = append(inputItems, map[string]any{
					"type":    "message",
					"role":    "assistant",
					"content": []map[string]any{{"type": "output_text", "text": msg.Content}},
				})
			}
			for _, call := range msg.ToolCalls {
				inputItems = append(inputItems, map[string]any{
					"type":      "function_call",
					"call_id":   call.ID,
					"name":      call.FunctionName,
					"arguments": call.Arguments,
				})
			}
			continue
		}
		isAssistant := msg.Role == "assistant"
		role := "user"
		contentType := "input_text"
		if isAssistant {
			role = "assistant"
			contentType = "output_text"
		}
		inputItems = append(inputItems, map[string]any{
			"type": "message",
			"role": role,
			"content": []map[string]any{{
				"type": contentType,
				"text": msg.Content,
			}},
		})
	}

	maxOutput := r.MaxTokens
	if maxOutput < 1 {
		maxOutput = 1
	}
	body := map[string]any{
		"model":             r.Model,
		"input":             inputItems,
		"stream":            r.Stream,
		"store":             false,
		"max_output_tokens": maxOutput,
	}
	if len(systemParts) > 0 {
		body["instructions"] = strings.Join(systemParts, "\n\n")
	}

	level := resolveResponsesThinking(r, providerLevel)
	if level != models.ThinkingOff {
		effort := "high"
		if level == models.ThinkingLow {
			effort = "low"
		}
		body["reasoning"] = map[string]any{
			"effort":  effort,
			"summary": "auto",
		}
	} else {
		body["temperature"] = r.Temperature
		if !r.OmitThinking && offStyle == models.ReasoningEffortNone {
			body["reasoning"] = map[string]any{"effort": "none"}
		}
	}

	if len(r.Tools) > 0 {
		tools := make([]map[string]any, 0, len(r.Tools))
		for _, tool := range r.Tools {
			var params any
			if err := json.Unmarshal([]byte(tool.ParametersJSON), &params); err != nil {
				continue
			}
			tools = append(tools, map[string]any{
				"type":        "function",
				"name":        tool.Name,
				"description": tool.Description,
				"parameters":  params,
			})
		}
		if len(tools) > 0 {
			body["tools"] = tools
		}
	}
	if r.ToolChoiceName != "" {
		body["tool_choice"] = map[string]any{
			"type": "function",
			"name": r.ToolChoiceName,
		}
	}
	if r.ParallelToolCalls != nil {
		body["parallel_tool_calls"] = *r.ParallelToolCalls
	}
	return json.Marshal(body)
}

func extractResponsesError(reply *responsesReply, errObj *responsesErr, fallback string) string {
	if reply != nil && reply.Error != nil {
		errObj = reply.Error
	}
	if errObj != nil {
		if errObj.Message != "" {
			return errObj.Message
		}
		if errObj.Code != "" {
			return errObj.Code
		}
	}
	if fallback != "" {
		return fallback
	}
	return "Responses API 返回错误"
}
