package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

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
	for range 4 {
		data, retry, err := c.sendAttempt(ctx, &req)
		if !retry {
			return data, err
		}
		lastErr = err
	}
	return nil, lastErr
}

func (c *OpenAI) sendAttempt(ctx context.Context, req *Request) ([]byte, bool, error) {
	body, err := c.body(*req)
	if err != nil {
		return nil, false, err
	}
	prefillBeta := c.provider.IsDeepSeek() && len(req.Messages) > 0 && req.Messages[len(req.Messages)-1].IsPrefix
	httpReq, err := c.makeRequest(ctx, "/chat/completions", body, "application/json", req.AttemptID, prefillBeta)
	if err != nil {
		return nil, false, err
	}
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, false, normalizeError(err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := readHTTPError(ctx, resp)
		_ = resp.Body.Close()
		if apiErr.Kind != ErrHTTP || !retryOpenAIRequest(req, resp.StatusCode, apiErr.Body) {
			return nil, false, apiErr
		}
		return nil, true, apiErr
	}
	data, readErr := readCompletionBody(resp.Body)
	_ = resp.Body.Close()
	if readErr != nil {
		return nil, false, readErr
	}
	return data, false, nil
}

// completePayload decodes one non-streaming reply, and reports the raw body so an
// empty answer can be explained with what the server actually sent.
func (c *OpenAI) completePayload(ctx context.Context, request Request) (*completionResponse, string, error) {
	ctx, cancel := withNonStreamingTimeout(ctx)
	defer cancel()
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
		return nil, raw, &Error{Kind: ErrStream, Detail: sanitizeErrorText(detail)}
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
			args := normalizeToolArgs(call.Function.Arguments)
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

func finishReasonOf(response *completionResponse) FinishReason {
	if len(response.Choices) == 0 || response.Choices[0].FinishReason == nil {
		return FinishReason{}
	}
	return normalizeFinishReason(*response.Choices[0].FinishReason)
}

// Complete returns one non-streaming reply with the think tags removed.
func (c *OpenAI) Complete(ctx context.Context, request Request) (string, error) {
	return completeFromTurn(ctx, c, request, "", "")
}

// CompleteTurn returns prose, reasoning and tool calls from one reply. A reply
// that carries only tool calls is a valid turn, not an empty answer.
func (c *OpenAI) CompleteTurn(ctx context.Context, request Request) (TurnResult, error) {
	response, raw, err := c.completePayload(ctx, request)
	if err != nil {
		return TurnResult{}, err
	}
	if err := truncationError(request, finishReasonOf(response)); err != nil {
		return TurnResult{}, err
	}
	prose, reasoning, calls := turnOf(response, request)
	c.reportUsage(request, response, prose, reasoning, calls)
	if strings.TrimSpace(prose) == "" && len(calls) == 0 {
		if all := strings.TrimSpace(reasoning); all != "" {
			return TurnResult{}, &Error{Kind: ErrEmptyResponse, Detail: fmt.Sprintf("仅返回思考内容（%d 字），正文为空。", utf8.RuneCountInString(all))}
		}
		return TurnResult{}, &Error{Kind: ErrEmptyResponse, Detail: clip(raw)}
	}
	return TurnResult{Text: prose, Reasoning: reasoning, Calls: calls, raw: raw}, nil
}

func (c *OpenAI) completeToolCallPayload(ctx context.Context, request Request) (*completionResponse, string, error) {
	response, raw, err := c.completePayload(ctx, request)
	if err == nil {
		return response, raw, nil
	}
	if apiErr, ok := errors.AsType[*Error](err); ok && apiErr.Kind == ErrHTTP && apiErr.Status == 400 &&
		!request.OmitThinking &&
		!request.ForceThinkingDisabledLiteral {
		if isThinkingToolChoiceConflict(apiErr.Status, apiErr.Body) {
			retry := request
			retry.Thinking = new(false)
			retry.ForceThinkingDisabledLiteral = true
			if base := strings.TrimSpace(retry.AttemptID); base != "" && !strings.HasSuffix(base, "-thinking-disabled") {
				retry.AttemptID = base + "-thinking-disabled"
			}
			return c.completePayload(ctx, retry)
		}
		lower := strings.ToLower(apiErr.Body)
		if strings.Contains(lower, "reasoning") && !strings.Contains(lower, "thinking") {
			retry := request
			retry.ForceThinkingDisabledLiteral = true
			return c.completePayload(ctx, retry)
		}
	}
	return nil, "", err
}

func canDisableThinkingRetry(request Request) bool {
	if request.OmitThinking || request.ForceThinkingDisabledLiteral {
		return false
	}
	return request.Thinking == nil || *request.Thinking
}

// CompleteToolCall returns the tool calls of one reply.
func (c *OpenAI) CompleteToolCall(ctx context.Context, request Request) ([]models.LLMToolCall, error) {
	response, raw, err := c.completeToolCallPayload(ctx, request)
	if err != nil {
		return nil, err
	}
	prose, reasoning, calls := turnOf(response, request)
	c.reportUsage(request, response, prose, reasoning, calls)
	finishReason := finishReasonOf(response)
	if len(calls) == 0 && canDisableThinkingRetry(request) && (finishReason.Truncated() || strings.TrimSpace(reasoning) != "") {
		retry := request
		retry.Thinking = new(false)
		if retryResp, retryRaw, retryErr := c.completeToolCallPayload(ctx, retry); retryErr == nil {
			response, raw = retryResp, retryRaw
			prose, reasoning, calls = turnOf(response, retry)
			c.reportUsage(retry, response, prose, reasoning, calls)
			finishReason = finishReasonOf(response)
		}
	}
	if err := truncationError(request, finishReason); err != nil {
		return nil, err
	}
	if len(calls) == 0 {
		if finishReason.Truncated() {
			return nil, &Error{Kind: ErrTruncated, Detail: "finish_reason=length（未返回 tool_calls）"}
		}
		if all := strings.TrimSpace(reasoning); all != "" {
			return nil, &Error{Kind: ErrEmptyResponse, Detail: fmt.Sprintf("仅返回思考内容（%d 字），未返回 tool_calls。", utf8.RuneCountInString(all))}
		}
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
	return fetchOpenAIModelList(c.httpClient, req)
}

// ModelReasoning reads the per-model reasoning metadata that /models publishes,
// as OpenRouter does: supported efforts, the default effort, whether thinking
// is mandatory and whether a token budget is offered. A provider without the
// object yields an empty map.
func (c *OpenAI) ModelReasoning(ctx context.Context) (map[string]models.ReasoningCapability, error) {
	req, err := c.makeRequest(ctx, "/models", nil, "application/json", "", false)
	if err != nil {
		return nil, err
	}
	data, err := doJSONRequest(c.httpClient, req)
	if err != nil {
		return nil, err
	}
	var decoded struct {
		Data []openAIModelListing `json:"data"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, &Error{Kind: ErrDecoding, Detail: "模型列表结构不符合预期"}
	}
	out := make(map[string]models.ReasoningCapability)
	for _, item := range decoded.Data {
		if capability, ok := openAIReasoningCapability(item); ok {
			out[item.ID] = capability
		}
	}
	return out, nil
}

type openAIModelListing struct {
	ID        string `json:"id"`
	Reasoning *struct {
		SupportedEfforts  []string `json:"supported_efforts"`
		DefaultEffort     string   `json:"default_effort"`
		DefaultEnabled    *bool    `json:"default_enabled"`
		Mandatory         bool     `json:"mandatory"`
		SupportsMaxTokens bool     `json:"supports_max_tokens"`
	} `json:"reasoning"`
}

func openAIReasoningCapability(item openAIModelListing) (models.ReasoningCapability, bool) {
	if item.ID == "" || item.Reasoning == nil {
		return models.ReasoningCapability{}, false
	}
	capability := models.ReasoningCapability{
		Mandatory: item.Reasoning.Mandatory,
		MaxTokens: item.Reasoning.SupportsMaxTokens,
	}
	if item.Reasoning.DefaultEnabled != nil {
		capability.DefaultOn = *item.Reasoning.DefaultEnabled
	}
	if level, ok := models.ParseThinkingLevel(item.Reasoning.DefaultEffort); ok {
		capability.Default = level
	}
	for _, name := range item.Reasoning.SupportedEfforts {
		if level, ok := models.ParseThinkingLevel(name); ok {
			capability.Supported = append(capability.Supported, level)
		}
	}
	slices.SortFunc(capability.Supported, func(a, b models.ThinkingLevel) int {
		return a.Rank() - b.Rank()
	})
	return capability, true
}

// TestConnection sends a short non-streaming request.
func (c *OpenAI) TestConnection(ctx context.Context) error {
	return probeConnection(ctx, c, c.provider.ResolvedModel())
}
