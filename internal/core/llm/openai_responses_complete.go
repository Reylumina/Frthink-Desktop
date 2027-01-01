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
	data, err := c.completeResponsesBody(ctx, &req)
	if err != nil {
		return completedResponsesReply{}, err
	}
	root, err := decodeCompletedResponses(data)
	if err != nil {
		return completedResponsesReply{}, err
	}
	textParts, toolCalls := completedResponsesContent(root)
	prose, reasoning := StripThinkTags(strings.Join(textParts, ""), false)
	finishReason := completedResponsesFinishReason(root)
	c.reportCompletedResponsesUsage(root, req, prose, reasoning, toolCalls)
	return completedResponsesReply{
		text:         prose,
		reasoning:    reasoning,
		toolCalls:    toolCalls,
		finishReason: finishReason,
	}, nil
}

func (c *OpenAIResponses) completeResponsesBody(ctx context.Context, req *Request) ([]byte, error) {
	var data []byte
	var lastErr error
	for range 4 {
		attemptData, retryErr, done, err := c.completeResponsesAttempt(ctx, req)
		if err != nil {
			return nil, err
		}
		if done {
			data = attemptData
			lastErr = nil
			break
		}
		lastErr = retryErr
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return data, nil
}

func (c *OpenAIResponses) completeResponsesAttempt(
	ctx context.Context,
	req *Request,
) (data []byte, retryErr error, done bool, err error) {
	body, err := req.ResponsesJSONBody(c.provider.ClampThinkingLevel(c.provider.EffectiveThinkingLevel()), c.provider.EffectiveReasoningOffStyle())
	if err != nil {
		return nil, nil, false, err
	}
	httpReq, err := c.makeRequest(ctx, "/responses", body, "application/json", req.AttemptID)
	if err != nil {
		return nil, nil, false, err
	}
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, nil, false, normalizeError(err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := readHTTPError(ctx, resp)
		_ = resp.Body.Close()
		if apiErr.Kind != ErrHTTP || !retryResponsesRequest(req, resp.StatusCode, apiErr.Body) {
			return nil, nil, false, apiErr
		}
		return nil, apiErr, false, nil
	}
	data, readErr := readCompletionBody(resp.Body)
	_ = resp.Body.Close()
	if readErr != nil {
		return nil, nil, false, readErr
	}
	return data, nil, true, nil
}

type completedResponsesPayload struct {
	responsesReply
	Message string `json:"message"`
}

func decodeCompletedResponses(data []byte) (completedResponsesPayload, error) {
	var root completedResponsesPayload
	if err := json.Unmarshal(data, &root); err != nil {
		return completedResponsesPayload{}, &Error{Kind: ErrDecoding, Detail: "无法解析 Responses API 返回 JSON"}
	}
	if root.Error != nil {
		return completedResponsesPayload{}, &Error{Kind: ErrStream, Detail: extractResponsesError(nil, root.Error, root.Message)}
	}
	return root, nil
}

func completedResponsesContent(root completedResponsesPayload) ([]string, []models.LLMToolCall) {
	textParts := responsesTextParts(root.Output)
	if len(textParts) == 0 && root.OutputText != "" {
		textParts = append(textParts, root.OutputText)
	}
	return textParts, responsesToolCalls(root.Output)
}

func responsesTextParts(items []responsesItem) []string {
	var textParts []string
	for _, item := range items {
		if item.Type != "message" {
			continue
		}
		for _, part := range item.Content {
			if (part.Type == "output_text" || part.Type == "text") && part.Text != "" {
				textParts = append(textParts, part.Text)
			}
		}
	}
	return textParts
}

func responsesToolCalls(items []responsesItem) []models.LLMToolCall {
	var toolCalls []models.LLMToolCall
	for _, item := range items {
		if item.Type != "function_call" {
			continue
		}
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
	return toolCalls
}

func completedResponsesFinishReason(root completedResponsesPayload) FinishReason {
	var finishReason FinishReason
	if root.IncompleteDetails != nil {
		finishReason = normalizeFinishReason(root.IncompleteDetails.Reason)
	}
	if finishReason.reason == "" {
		finishReason = normalizeFinishReason(root.Status)
	}
	return finishReason
}

func (c *OpenAIResponses) reportCompletedResponsesUsage(
	root completedResponsesPayload,
	req Request,
	prose, reasoning string,
	toolCalls []models.LLMToolCall,
) {
	if root.Usage == nil || c.onUsage == nil {
		return
	}
	emitted := prose != "" || len(toolCalls) > 0
	if total := ResolveUsage(root.Usage.InputTokens, root.Usage.OutputTokens, root.Usage.TotalTokens, req, prose, reasoning, toolCalls, emitted); total > 0 {
		c.onUsage(total)
	}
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
