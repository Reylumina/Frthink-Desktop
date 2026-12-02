package llm

import (
	"context"
	"encoding/json"
	"io"
	"sort"
	"strings"

	"frthink/internal/core/models"
)

type completedResponsesReply struct {
	text             string
	reasoning        string
	toolCalls        []models.LLMToolCall
	incompleteReason string
}

func (c *OpenAIResponses) performComplete(ctx context.Context, request Request) (completedResponsesReply, error) {
	req := request
	req.Stream = false
	body, err := req.ResponsesJSONBody(c.provider.EffectiveThinkingLevel(), c.provider.EffectiveReasoningOffStyle())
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
	data, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return completedResponsesReply{}, &Error{Kind: ErrHTTP, Status: resp.StatusCode, Body: string(data)}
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
			args := item.Arguments
			if args == "" {
				args = "{}"
			}
			toolCalls = append(toolCalls, models.LLMToolCall{
				ID:           callID,
				FunctionName: name,
				Arguments:    args,
			})
		}
	}
	if len(textParts) == 0 && root.OutputText != "" {
		textParts = append(textParts, root.OutputText)
	}
	prose, reasoning := StripThinkTags(strings.Join(textParts, ""), false)
	var incomplete string
	if root.IncompleteDetails != nil {
		incomplete = root.IncompleteDetails.Reason
	}
	if root.Usage != nil && c.onUsage != nil {
		emitted := prose != "" || len(toolCalls) > 0
		if total := ResolveUsage(root.Usage.InputTokens, root.Usage.OutputTokens, root.Usage.TotalTokens, req, prose, reasoning, toolCalls, emitted); total > 0 {
			c.onUsage(total)
		}
	}
	return completedResponsesReply{
		text:             prose,
		reasoning:        reasoning,
		toolCalls:        toolCalls,
		incompleteReason: incomplete,
	}, nil
}

// Complete sends a non-streaming request and returns the prose.
func (c *OpenAIResponses) Complete(ctx context.Context, req Request) (string, error) {
	parsed, err := c.performComplete(ctx, req)
	if err != nil {
		return "", err
	}
	if req.FailOnLength && parsed.incompleteReason == "max_output_tokens" {
		return "", &Error{Kind: ErrTruncated, Detail: "输出触及 max_output_tokens 上限被截断"}
	}
	if strings.TrimSpace(parsed.text) == "" {
		return "", &Error{Kind: ErrEmptyResponse, Detail: "Responses API 返回空内容"}
	}
	return parsed.text, nil
}

// CompleteTurn sends a non-streaming request that may return both prose and tool calls.
func (c *OpenAIResponses) CompleteTurn(ctx context.Context, req Request) (TurnResult, error) {
	parsed, err := c.performComplete(ctx, req)
	if err != nil {
		return TurnResult{}, err
	}
	if req.FailOnLength && parsed.incompleteReason == "max_output_tokens" {
		return TurnResult{}, &Error{Kind: ErrTruncated, Detail: "输出触及 max_output_tokens 上限被截断"}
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
	if req.FailOnLength && parsed.incompleteReason == "max_output_tokens" {
		return nil, &Error{Kind: ErrTruncated, Detail: "工具调用输出被截断"}
	}
	return parsed.toolCalls, nil
}

// ListModels fetches model ids from GET /models.
func (c *OpenAIResponses) ListModels(ctx context.Context) ([]string, error) {
	httpReq, err := c.makeRequest(ctx, "/models", nil, "application/json", "")
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, normalizeError(err)
	}
	data, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &Error{Kind: ErrHTTP, Status: resp.StatusCode, Body: string(data)}
	}
	var root struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, &Error{Kind: ErrDecoding, Detail: "无法解析模型列表"}
	}
	seen := make(map[string]struct{}, len(root.Data))
	out := make([]string, 0, len(root.Data))
	for _, item := range root.Data {
		if item.ID == "" {
			continue
		}
		if _, ok := seen[item.ID]; ok {
			continue
		}
		seen[item.ID] = struct{}{}
		out = append(out, item.ID)
	}
	sort.Strings(out)
	return out, nil
}

// TestConnection verifies credentials by probing /models or /responses.
func (c *OpenAIResponses) TestConnection(ctx context.Context) error {
	model := c.provider.ResolvedModel()
	if model == "" {
		_, err := c.ListModels(ctx)
		return err
	}
	thinking := false
	probe := Request{
		Model:       model,
		Messages:    []models.LLMMessage{{Role: "user", Content: "ping"}},
		Stream:      false,
		Temperature: 0,
		MaxTokens:   16,
		Thinking:    &thinking,
	}
	_, err := c.performComplete(ctx, probe)
	return err
}
