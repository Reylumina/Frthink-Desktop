package llm

import (
	"context"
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
	return doCompletionJSON(c.httpClient, httpReq, func(decoded *anthropicResponse) error {
		if decoded.Error == nil {
			return nil
		}
		return &Error{Kind: ErrStream, Detail: decoded.Error.detail()}
	})
}

func (c *Anthropic) sendWithThinkingRetry(ctx context.Context, request Request) (*anthropicResponse, string, error) {
	ctx, cancel := withNonStreamingTimeout(ctx)
	defer cancel()
	response, raw, err := c.send(ctx, request)
	if err != nil && !request.OmitThinking && anthropicThinkingRejected(err) {
		request.OmitThinking = true
		response, raw, err = c.send(ctx, request)
	}
	return response, raw, err
}

// Complete returns one non-streaming reply with think tags removed.
func (c *Anthropic) Complete(ctx context.Context, request Request) (string, error) {
	return completeFromTurn(ctx, c, request, "Anthropic 只返回了工具调用，没有正文。", "")
}

// CompleteTurn returns prose, reasoning and tool calls from one non-streaming reply.
func (c *Anthropic) CompleteTurn(ctx context.Context, request Request) (TurnResult, error) {
	response, raw, err := c.sendWithThinkingRetry(ctx, request)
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
			calls = append(calls, models.LLMToolCall{ID: block.ID, FunctionName: block.Name, Arguments: normalizeToolArgs(string(block.Input))})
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
	return TurnResult{Text: prose, Reasoning: reasoning.String(), Calls: calls, raw: raw}, nil
}

// CompleteToolCall returns tool_use blocks from one non-streaming reply.
func (c *Anthropic) CompleteToolCall(ctx context.Context, request Request) ([]models.LLMToolCall, error) {
	turn, err := c.CompleteTurn(ctx, request)
	if err != nil {
		return nil, err
	}
	if len(turn.Calls) == 0 {
		return nil, &Error{Kind: ErrEmptyResponse, Detail: "Anthropic 未返回 tool_use 块：" + clip(turn.raw)}
	}
	return turn.Calls, nil
}

// ListModels reads GET /v1/models.
func (c *Anthropic) ListModels(ctx context.Context) ([]string, error) {
	req, err := c.makeRequest(ctx, "/models", nil, "application/json")
	if err != nil {
		return nil, err
	}
	return fetchOpenAIModelList(c.httpClient, req)
}

// TestConnection sends a short non-streaming request.
func (c *Anthropic) TestConnection(ctx context.Context) error {
	return probeConnection(ctx, c, c.provider.ResolvedModel())
}
