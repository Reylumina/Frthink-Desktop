package llm

import (
	"context"
	"encoding/json"
	"strings"

	"frthink/internal/core/models"
)

type completedResponsesReply struct {
	text         string
	reasoning    string
	toolCalls    []models.LLMToolCall
	finishReason FinishReason
}

func (c *OpenAIResponses) performComplete(ctx context.Context, request Request) (completedResponsesReply, error) {
	ctx, cancel := withNonStreamingTimeout(ctx)
	defer cancel()
	req := request
	req.Stream = false
	var data []byte
	var lastErr error
	for range 4 {
		body, err := req.ResponsesJSONBody(c.provider.ClampThinkingLevel(c.provider.EffectiveThinkingLevel()), c.provider.EffectiveReasoningOffStyle())
		if err != nil {
			return completedResponsesReply{}, err
		}
		httpReq, err := c.makeRequest(ctx, "/responses", body, "application/json", req.AttemptID)
		if err != nil {
			return completedResponsesReply{}, err
		}
		resp, err := c.httpClient.Do(httpReq)
		if err != nil {
			return completedResponsesReply{}, normalizeError(err)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			apiErr := readHTTPError(ctx, resp)
			if apiErr.Kind != ErrHTTP || !retryResponsesRequest(&req, resp.StatusCode, apiErr.Body) {
				return completedResponsesReply{}, apiErr
			}
			lastErr = apiErr
			continue
		}
		var readErr error
		data, readErr = readCompletionBody(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			return completedResponsesReply{}, readErr
		}
		lastErr = nil
		break
	}
	if lastErr != nil {
		return completedResponsesReply{}, lastErr
	}
	var root struct {
		responsesReply
		Message string `json:"message"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		return completedResponsesReply{}, &Error{Kind: ErrDecoding, Detail: "无法解析 Responses API 返回 JSON"}
	}
	if root.Error != nil {
		return completedResponsesReply{}, &Error{Kind: ErrStream, Detail: extractResponsesError(nil, root.Error, root.Message)}
	}

	var textParts []string
	var toolCalls []models.LLMToolCall
	for _, item := range root.Output {
		switch item.Type {
		case "message":
			for _, part := range item.Content {
				if (part.Type == "output_text" || part.Type == "text") && part.Text != "" {
					textParts = append(textParts, part.Text)
				}
			}
		case "function_call":
			name := strings.TrimSpace(item.Name)
			if name == "" {
				continue
			}
			callID := item.CallID
			if callID == "" {
				callID = item.ID
			}
			if callID == "" {
				callID = models.NewID()
			}
			toolCalls = append(toolCalls, models.LLMToolCall{
				ID:           callID,
				FunctionName: name,
				Arguments:    normalizeToolArgs(item.Arguments),
			})
		}
	}
	if len(textParts) == 0 && root.OutputText != "" {
		textParts = append(textParts, root.OutputText)
	}
	prose, reasoning := StripThinkTags(strings.Join(textParts, ""), false)
	var finishReason FinishReason
	if root.IncompleteDetails != nil {
		finishReason = normalizeFinishReason(root.IncompleteDetails.Reason)
	}
	if finishReason.reason == "" {
		finishReason = normalizeFinishReason(root.Status)
	}
	if root.Usage != nil && c.onUsage != nil {
		emitted := prose != "" || len(toolCalls) > 0
		if total := ResolveUsage(root.Usage.InputTokens, root.Usage.OutputTokens, root.Usage.TotalTokens, req, prose, reasoning, toolCalls, emitted); total > 0 {
			c.onUsage(total)
		}
	}
	return completedResponsesReply{
		text:         prose,
		reasoning:    reasoning,
		toolCalls:    toolCalls,
		finishReason: finishReason,
	}, nil
}

// Complete sends a non-streaming request and returns the prose.
func (c *OpenAIResponses) Complete(ctx context.Context, req Request) (string, error) {
	return completeFromTurn(ctx, c, req, "", "Responses API 返回空内容")
}

// CompleteTurn sends a non-streaming request that may return both prose and tool calls.
func (c *OpenAIResponses) CompleteTurn(ctx context.Context, req Request) (TurnResult, error) {
	parsed, err := c.performComplete(ctx, req)
	if err != nil {
		return TurnResult{}, err
	}
	if err := truncationError(req, parsed.finishReason); err != nil {
		return TurnResult{}, err
	}
	return TurnResult{
		Text:      parsed.text,
		Reasoning: parsed.reasoning,
		Calls:     parsed.toolCalls,
	}, nil
}

// CompleteToolCall sends a non-streaming request and returns tool calls.
func (c *OpenAIResponses) CompleteToolCall(ctx context.Context, req Request) ([]models.LLMToolCall, error) {
	parsed, err := c.performComplete(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := truncationError(req, parsed.finishReason); err != nil {
		return nil, err
	}
	if len(parsed.toolCalls) == 0 {
		return nil, &Error{Kind: ErrEmptyResponse, Detail: "Responses API 未返回工具调用"}
	}
	return parsed.toolCalls, nil
}

// ListModels fetches model ids from GET /models.
func (c *OpenAIResponses) ListModels(ctx context.Context) ([]string, error) {
	httpReq, err := c.makeRequest(ctx, "/models", nil, "application/json", "")
	if err != nil {
		return nil, err
	}
	return fetchOpenAIModelList(c.httpClient, httpReq)
}

// TestConnection verifies credentials by probing /models or /responses.
func (c *OpenAIResponses) TestConnection(ctx context.Context) error {
	model := c.provider.ResolvedModel()
	if model == "" {
		_, err := c.ListModels(ctx)
		return err
	}
	probe := Request{
		Model:        model,
		Messages:     []models.LLMMessage{{Role: "user", Content: "ping"}},
		Stream:       false,
		Temperature:  0,
		MaxTokens:    16,
		Thinking:     new(false),
		OmitThinking: true,
	}
	_, err := c.performComplete(ctx, probe)
	return err
}
