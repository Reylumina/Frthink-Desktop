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

// completionResponse is one non-streaming /chat/completions reply.
type completionResponse struct {
	Choices []struct {
		Message      *completionMessage `json:"message"`
		FinishReason *string            `json:"finish_reason"`
	} `json:"choices"`
	Usage *usage `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Detail  string `json:"detail"`
	} `json:"error"`
}

// send posts one non-streaming request and returns the raw body. It retries with
// the feature that failed removed when a 4xx says the server does not know it,
// which is how older OpenAI-compatible servers answer tool calls and prefill.
func (c *OpenAI) send(ctx context.Context, request Request) ([]byte, error) {
	req := request
	req.Stream = false
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		body, err := c.body(req)
		if err != nil {
			return nil, err
		}
		prefillBeta := c.provider.IsDeepSeek() && len(req.Messages) > 0 && req.Messages[len(req.Messages)-1].IsPrefix
		httpReq, err := c.makeRequest(ctx, "/chat/completions", body, "application/json", req.AttemptID, prefillBeta)
		if err != nil {
			return nil, err
		}
		resp, err := c.httpClient.Do(httpReq)
		if err != nil {
			return nil, normalizeError(err)
		}
		data, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return data, nil
		}
		text := string(data)
		lastErr = &Error{Kind: ErrHTTP, Status: resp.StatusCode, Body: text}
		if resp.StatusCode >= 500 {
			return nil, lastErr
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
		return nil, lastErr
	}
	return nil, lastErr
}

// completePayload decodes one non-streaming reply, and reports the raw body so an
// empty answer can be explained with what the server actually sent.
func (c *OpenAI) completePayload(ctx context.Context, request Request) (*completionResponse, string, error) {
	data, err := c.send(ctx, request)
	if err != nil {
		return nil, "", err
	}
	raw := string(data)
	var decoded completionResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, raw, &Error{Kind: ErrDecoding, Detail: err.Error()}
	}
	if decoded.Error != nil {
		detail := decoded.Error.Message
		if detail == "" {
			detail = decoded.Error.Detail
		}
		return nil, raw, &Error{Kind: ErrStream, Detail: detail}
	}
	if len(decoded.Choices) == 0 {
		return nil, raw, &Error{Kind: ErrEmptyResponse, Detail: clip(raw)}
	}
	return &decoded, raw, nil
}

// reportUsage forwards the token count of one non-streaming reply.
func (c *OpenAI) reportUsage(request Request, response *completionResponse, text, reasoning string, calls []models.LLMToolCall) {
	if c.onUsage == nil {
		return
	}
	var promptTokens, completionTokens, totalTokens *int
	if response.Usage != nil {
		promptTokens = intPtrIfPositive(response.Usage.prompt())
		completionTokens = intPtrIfPositive(response.Usage.completion())
		totalTokens = intPtrIfPositive(response.Usage.total())
	}
	total := ResolveUsage(promptTokens, completionTokens, totalTokens, request, text, reasoning, calls, true)
	if total > 0 {
		c.onUsage(total)
	}
}

// turnOf reads the prose, the reasoning and the tool calls out of one choice.
func turnOf(response *completionResponse, request Request) (prose, reasoning string, calls []models.LLMToolCall) {
	choice := response.Choices[0]
	var text strings.Builder
	if choice.Message != nil {
		text.WriteString(choice.Message.text())
		for _, call := range choice.Message.ToolCalls {
			args := strings.TrimSpace(call.Function.Arguments)
			if args == "" {
				args = "{}"
			}
			calls = append(calls, models.LLMToolCall{ID: call.ID, FunctionName: call.Function.Name, Arguments: args})
		}
	}
	stripped, splitReasoning := StripThinkTags(text.String(), StartsInsideThink(request.Messages))
	reasoning = response.Reason() + splitReasoning
	return stripped, reasoning, calls
}

// Reason returns the reasoning text of the reply, if the provider sent any.
func (c *completionResponse) Reason() string {
	if len(c.Choices) == 0 {
		return ""
	}
	return c.Choices[0].Message.reasoning()
}

func finishReasonOf(response *completionResponse) string {
	if len(response.Choices) == 0 || response.Choices[0].FinishReason == nil {
		return ""
	}
	return *response.Choices[0].FinishReason
}

// Complete returns one non-streaming reply with the think tags removed.
func (c *OpenAI) Complete(ctx context.Context, request Request) (string, error) {
	response, raw, err := c.completePayload(ctx, request)
	if err != nil {
		return "", err
	}
	if request.FailOnLength && strings.EqualFold(finishReasonOf(response), "length") {
		return "", &Error{Kind: ErrTruncated, Detail: "finish_reason=length"}
	}
	prose, reasoning, calls := turnOf(response, request)
	c.reportUsage(request, response, prose, reasoning, calls)
	if strings.TrimSpace(prose) == "" {
		if all := strings.TrimSpace(reasoning); all != "" {
			return "", &Error{Kind: ErrEmptyResponse, Detail: fmt.Sprintf("仅返回思考内容（%d 字），正文为空。", len([]rune(all)))}
		}
		return "", &Error{Kind: ErrEmptyResponse, Detail: clip(raw)}
	}
	return prose, nil
}

// CompleteTurn returns prose, reasoning and tool calls from one reply. A reply
// that carries only tool calls is a valid turn, not an empty answer.
func (c *OpenAI) CompleteTurn(ctx context.Context, request Request) (TurnResult, error) {
	response, raw, err := c.completePayload(ctx, request)
	if err != nil {
		return TurnResult{}, err
	}
	if request.FailOnLength && strings.EqualFold(finishReasonOf(response), "length") {
		return TurnResult{}, &Error{Kind: ErrTruncated, Detail: "finish_reason=length"}
	}
	prose, reasoning, calls := turnOf(response, request)
	c.reportUsage(request, response, prose, reasoning, calls)
	if strings.TrimSpace(prose) == "" && len(calls) == 0 {
		if all := strings.TrimSpace(reasoning); all != "" {
			return TurnResult{}, &Error{Kind: ErrEmptyResponse, Detail: fmt.Sprintf("仅返回思考内容（%d 字），正文为空。", len([]rune(all)))}
		}
		return TurnResult{}, &Error{Kind: ErrEmptyResponse, Detail: clip(raw)}
	}
	return TurnResult{Text: prose, Reasoning: reasoning, Calls: calls}, nil
}

// CompleteToolCall returns the tool calls of one reply.
func (c *OpenAI) CompleteToolCall(ctx context.Context, request Request) ([]models.LLMToolCall, error) {
	response, raw, err := c.completePayload(ctx, request)
	if err != nil {
		var apiErr *Error
		if errors.As(err, &apiErr) && apiErr.Kind == ErrHTTP && apiErr.Status == 400 &&
			!request.ForceThinkingDisabledLiteral &&
			(strings.Contains(strings.ToLower(apiErr.Body), "thinking") || strings.Contains(strings.ToLower(apiErr.Body), "reasoning")) {
			retry := request
			retry.ForceThinkingDisabledLiteral = true
			response, raw, err = c.completePayload(ctx, retry)
		}
		if err != nil {
			return nil, err
		}
	}
	if request.FailOnLength && strings.EqualFold(finishReasonOf(response), "length") {
		return nil, &Error{Kind: ErrTruncated, Detail: "finish_reason=length"}
	}
	_, _, calls := turnOf(response, request)
	if len(calls) == 0 {
		return nil, &Error{Kind: ErrEmptyResponse, Detail: "未返回 tool_calls：" + clip(raw)}
	}
	return calls, nil
}

// ListModels reads GET /models.
func (c *OpenAI) ListModels(ctx context.Context) ([]string, error) {
	req, err := c.makeRequest(ctx, "/models", nil, "application/json", "", false)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, normalizeError(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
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
func (c *OpenAI) TestConnection(ctx context.Context) error {
	return probeConnection(ctx, c, c.provider.ResolvedModel())
}
