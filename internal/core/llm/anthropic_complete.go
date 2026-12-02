package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"frthink/internal/core/models"
)

func (c *Anthropic) send(ctx context.Context, request Request) (*anthropicResponse, string, error) {
	req := request
	req.Stream = false
	body, err := c.requestBody(req)
	if err != nil {
		return nil, "", err
	}
	httpReq, err := c.makeRequest(ctx, "/messages", body, "application/json")
	if err != nil {
		return nil, "", err
	}
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, "", normalizeError(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, string(data), &Error{Kind: ErrHTTP, Status: resp.StatusCode, Body: string(data)}
	}
	var decoded anthropicResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, string(data), &Error{Kind: ErrDecoding, Detail: err.Error()}
	}
	if decoded.Error != nil {
		return nil, string(data), &Error{Kind: ErrStream, Detail: decoded.Error.detail()}
	}
	return &decoded, string(data), nil
}

// Complete returns one non-streaming reply with think tags removed.
func (c *Anthropic) Complete(ctx context.Context, request Request) (string, error) {
	response, raw, err := c.send(ctx, request)
	if err != nil {
		return "", err
	}
	if request.FailOnLength && response.StopReason == "max_tokens" {
		return "", &Error{Kind: ErrTruncated, Detail: "finish_reason=max_tokens"}
	}
	var text, reasoning strings.Builder
	var calls []models.LLMToolCall
	for _, block := range response.Content {
		switch block.Type {
		case "text":
			text.WriteString(block.Text)
		case "thinking":
			reasoning.WriteString(block.Thinking)
		case "tool_use":
			args := strings.TrimSpace(string(block.Input))
			if args == "" || args == "null" {
				args = "{}"
			}
			calls = append(calls, models.LLMToolCall{ID: block.ID, FunctionName: block.Name, Arguments: args})
		}
	}
	if response.Usage != nil && c.onUsage != nil {
		total := ResolveUsage(
			intPtrIfPositive(response.Usage.prompt()),
			intPtrIfPositive(response.Usage.completion()),
			nil, request, text.String(), reasoning.String(), calls, true,
		)
		if total > 0 {
			c.onUsage(total)
		}
	}
	prose, splitReasoning := StripThinkTags(text.String(), StartsInsideThink(request.Messages))
	if strings.TrimSpace(prose) == "" {
		if all := reasoning.String() + splitReasoning; strings.TrimSpace(all) != "" {
			return "", &Error{Kind: ErrEmptyResponse, Detail: fmt.Sprintf("仅返回思考内容（%d 字），正文为空。", len([]rune(all)))}
		}
		if calls != nil {
			return "", &Error{Kind: ErrEmptyResponse, Detail: "Anthropic 只返回了工具调用，没有正文。"}
		}
		return "", &Error{Kind: ErrEmptyResponse, Detail: clip(raw)}
	}
	return prose, nil
}

// CompleteTurn returns prose, reasoning and tool calls from one non-streaming reply.
func (c *Anthropic) CompleteTurn(ctx context.Context, request Request) (TurnResult, error) {
	response, raw, err := c.send(ctx, request)
	if err != nil {
		return TurnResult{}, err
	}
	if request.FailOnLength && response.StopReason == "max_tokens" {
		return TurnResult{}, &Error{Kind: ErrTruncated, Detail: "finish_reason=max_tokens"}
	}
	var text, reasoning strings.Builder
	calls := make([]models.LLMToolCall, 0)
	for _, block := range response.Content {
		switch block.Type {
		case "text":
			text.WriteString(block.Text)
		case "thinking":
			reasoning.WriteString(block.Thinking)
		case "tool_use":
			args := strings.TrimSpace(string(block.Input))
			if args == "" || args == "null" {
				args = "{}"
			}
			calls = append(calls, models.LLMToolCall{ID: block.ID, FunctionName: block.Name, Arguments: args})
		}
	}
	if response.Usage != nil && c.onUsage != nil {
		total := ResolveUsage(
			intPtrIfPositive(response.Usage.prompt()), intPtrIfPositive(response.Usage.completion()),
			nil, request, text.String(), reasoning.String(), calls, true,
		)
		if total > 0 {
			c.onUsage(total)
		}
	}
	prose, splitReasoning := StripThinkTags(text.String(), StartsInsideThink(request.Messages))
	if splitReasoning != "" {
		reasoning.WriteString(splitReasoning)
	}
	if strings.TrimSpace(prose) == "" && len(calls) == 0 {
		if all := reasoning.String(); strings.TrimSpace(all) != "" {
			return TurnResult{}, &Error{Kind: ErrEmptyResponse, Detail: fmt.Sprintf("仅返回思考内容（%d 字），正文为空。", len([]rune(all)))}
		}
		return TurnResult{}, &Error{Kind: ErrEmptyResponse, Detail: clip(raw)}
	}
	return TurnResult{Text: prose, Reasoning: reasoning.String(), Calls: calls}, nil
}

// CompleteToolCall returns tool_use blocks from one non-streaming reply.
func (c *Anthropic) CompleteToolCall(ctx context.Context, request Request) ([]models.LLMToolCall, error) {
	response, raw, err := c.send(ctx, request)
	if err != nil {
		var apiErr *Error
		if errors.As(err, &apiErr) && apiErr.Kind == ErrHTTP && apiErr.Status == 400 &&
			!request.OmitThinking && strings.Contains(strings.ToLower(apiErr.Body), "thinking") {
			retry := request
			retry.OmitThinking = true
			response, raw, err = c.send(ctx, retry)
		}
		if err != nil {
			return nil, err
		}
	}
	if request.FailOnLength && response.StopReason == "max_tokens" {
		return nil, &Error{Kind: ErrTruncated, Detail: "finish_reason=max_tokens"}
	}
	calls := make([]models.LLMToolCall, 0)
	for _, block := range response.Content {
		if block.Type != "tool_use" {
			continue
		}
		args := strings.TrimSpace(string(block.Input))
		if args == "" || args == "null" {
			args = "{}"
		}
		calls = append(calls, models.LLMToolCall{ID: block.ID, FunctionName: block.Name, Arguments: args})
	}
	if len(calls) == 0 {
		return nil, &Error{Kind: ErrEmptyResponse, Detail: "Anthropic 未返回 tool_use 块：" + clip(raw)}
	}
	return calls, nil
}

// ListModels reads GET /v1/models.
func (c *Anthropic) ListModels(ctx context.Context) ([]string, error) {
	req, err := c.makeRequest(ctx, "/models", nil, "application/json")
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, normalizeError(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &Error{Kind: ErrHTTP, Status: resp.StatusCode, Body: string(data)}
	}
	var decoded struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, &Error{Kind: ErrDecoding, Detail: "模型列表结构不符合预期"}
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(decoded.Data))
	for _, item := range decoded.Data {
		if item.ID == "" || seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		out = append(out, item.ID)
	}
	sort.Strings(out)
	return out, nil
}

// TestConnection sends a short non-streaming request.
func (c *Anthropic) TestConnection(ctx context.Context) error {
	return probeConnection(ctx, c, c.provider.ResolvedModel())
}
