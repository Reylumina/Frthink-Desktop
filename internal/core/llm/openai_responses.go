package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"frthink/internal/core/models"
)

// OpenAIResponses speaks the OpenAI Responses API at POST /responses.
type OpenAIResponses struct {
	baseURL    string
	apiKey     string
	provider   models.ProviderSetting
	onUsage    func(int)
	httpClient *http.Client
	sessionID  string
}

// NewOpenAIResponses builds a stateless Responses API client.
func NewOpenAIResponses(baseURL, apiKey string, provider models.ProviderSetting, onUsage func(int)) *OpenAIResponses {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = provider.BaseURLForDisplay()
	}
	return &OpenAIResponses{
		baseURL:    strings.TrimSpace(baseURL),
		apiKey:     apiKey,
		provider:   provider,
		onUsage:    onUsage,
		httpClient: newHTTPClient(),
		sessionID:  models.NewID(),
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
		if before, ok := strings.CutSuffix(base, "/responses"); ok {
			target = before + "/models"
		} else {
			target = base + "/models"
		}
	default:
		target = base + path
	}
	return validateEndpoint(target)
}

func (c *OpenAIResponses) makeRequest(ctx context.Context, path string, body []byte, accept, attemptID string) (*http.Request, error) {
	endpoint, err := c.endpoint(path)
	if err != nil {
		return nil, err
	}
	req, err := newHTTPRequest(ctx, endpoint, body, accept)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	if c.provider.IsOpenCode() {
		req.Header.Set("x-opencode-session", c.sessionID)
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

func responsesEffort(level models.ThinkingLevel) string {
	switch level {
	case models.ThinkingMinimal, models.ThinkingLow, models.ThinkingMedium,
		models.ThinkingHigh, models.ThinkingXHigh, models.ThinkingMax:
		return string(level)
	default:
		return "high"
	}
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
				args := call.Arguments
				if strings.TrimSpace(args) == "" {
					args = "{}"
				}
				inputItems = append(inputItems, map[string]any{
					"type":      "function_call",
					"call_id":   call.ID,
					"name":      call.FunctionName,
					"arguments": args,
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

	maxOutput := max(r.MaxTokens, 1)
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
		effort := responsesEffort(level)
		body["reasoning"] = map[string]any{
			"effort":  effort,
			"summary": "auto",
		}
	} else {
		if !r.OmitTemperature {
			body["temperature"] = r.Temperature
		}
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
			if r.ToolChoiceName != "" {
				body["tool_choice"] = map[string]any{
					"type": "function",
					"name": r.ToolChoiceName,
				}
			}
			if r.ParallelToolCalls != nil {
				body["parallel_tool_calls"] = *r.ParallelToolCalls
			}
		}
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

// retryResponsesRequest strips a rejected optional field on 4xx so Grok,
// reasoning models (o3/gpt-5), and non-reasoning models do not fail on
// reasoning, temperature, or tools.
func retryResponsesRequest(req *Request, status int, body string) bool {
	if status < 400 || status >= 500 {
		return false
	}
	if !req.OmitThinking && !req.ForceThinkingDisabledLiteral && rejectsReasoning(status, body) {
		req.OmitThinking = true
		return true
	}
	if !req.OmitTemperature && isUnsupportedTemperature(status, body) {
		req.OmitTemperature = true
		return true
	}
	if len(req.Tools) > 0 && isUnsupportedTools(status, body) {
		req.Tools = nil
		req.ToolChoiceName = ""
		req.ParallelToolCalls = nil
		return true
	}
	return false
}
