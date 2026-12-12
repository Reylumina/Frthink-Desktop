package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"frthink/internal/core/models"
)

func (c *Gemini) send(ctx context.Context, request Request) (*geminiResponse, string, error) {
	req := request
	req.Stream = false
	cacheKey, cacheName := c.resolveExplicitCacheName(ctx, req)
	resp, raw, err := c.sendOnce(ctx, req, cacheName)
	if err != nil && cacheName != "" {
		var apiErr *Error
		if errors.As(err, &apiErr) && apiErr.Kind == ErrHTTP && (apiErr.Status == 400 || apiErr.Status == 403 || apiErr.Status == 404) {
			invalidateGeminiCache(cacheKey)
			return c.sendOnce(ctx, req, "")
		}
	}
	return resp, raw, err
}

func (c *Gemini) sendOnce(ctx context.Context, req Request, cacheName string) (*geminiResponse, string, error) {
	body, err := c.requestBody(req, cacheName)
	if err != nil {
		return nil, "", err
	}
	model := url.PathEscape(req.Model)
	httpReq, err := c.makeRequest(ctx, "/models/"+model+":generateContent", body, "application/json", req.AttemptID)
	if err != nil {
		return nil, "", err
	}
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, "", normalizeError(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := readCompletionBody(resp.Body)
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, string(data), &Error{Kind: ErrHTTP, Status: resp.StatusCode, Body: string(data)}
	}
	var decoded geminiResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, string(data), &Error{Kind: ErrDecoding, Detail: err.Error()}
	}
	if decoded.Error != nil {
		return nil, string(data), &Error{Kind: ErrStream, Detail: decoded.Error.detail()}
	}
	return &decoded, string(data), nil
}

// Complete returns one non-streaming reply with think tags removed.
func (c *Gemini) Complete(ctx context.Context, request Request) (string, error) {
	response, raw, err := c.send(ctx, request)
	if err != nil {
		return "", err
	}
	if len(response.Candidates) == 0 {
		return "", &Error{Kind: ErrEmptyResponse, Detail: clip(raw)}
	}
	candidate := response.Candidates[0]
	if request.FailOnLength && candidate.FinishReason == "MAX_TOKENS" {
		return "", &Error{Kind: ErrTruncated, Detail: "finish_reason=MAX_TOKENS"}
	}
	var text, thought strings.Builder
	var calls []models.LLMToolCall
	if candidate.Content != nil {
		for _, part := range candidate.Content.Parts {
			if part.Thought {
				thought.WriteString(part.Text)
			} else {
				text.WriteString(part.Text)
			}
			if part.FunctionCall != nil {
				args := strings.TrimSpace(string(part.FunctionCall.Args))
				if args == "" || args == "null" {
					args = "{}"
				}
				calls = append(calls, models.LLMToolCall{ID: models.NewID(), FunctionName: part.FunctionCall.Name, Arguments: args})
			}
		}
	}
	if usage := response.UsageMetadata; usage != nil && c.onUsage != nil {
		total := ResolveUsage(
			intPtrIfPositive(usage.PromptTokenCount),
			intPtrIfPositive(usage.completion()),
			intPtrIfPositive(usage.TotalTokenCount),
			request, text.String(), thought.String(), calls, true,
		)
		if total > 0 {
			c.onUsage(total)
		}
	}
	prose, splitReasoning := StripThinkTags(text.String(), false)
	if strings.TrimSpace(prose) == "" {
		all := thought.String() + splitReasoning
		if strings.TrimSpace(all) != "" {
			return "", &Error{Kind: ErrEmptyResponse, Detail: fmt.Sprintf("仅返回思考内容（%d 字），正文为空。", len([]rune(all)))}
		}
		if len(calls) > 0 {
			return "", &Error{Kind: ErrEmptyResponse, Detail: "Gemini 只返回了函数调用，没有正文。"}
		}
		return "", &Error{Kind: ErrEmptyResponse, Detail: clip(raw)}
	}
	return prose, nil
}

// CompleteTurn returns prose, thought text and function calls from one
// non-streaming reply.
func (c *Gemini) CompleteTurn(ctx context.Context, request Request) (TurnResult, error) {
	response, raw, err := c.send(ctx, request)
	if err != nil {
		return TurnResult{}, err
	}
	if len(response.Candidates) == 0 {
		return TurnResult{}, &Error{Kind: ErrEmptyResponse, Detail: clip(raw)}
	}
	candidate := response.Candidates[0]
	if request.FailOnLength && candidate.FinishReason == "MAX_TOKENS" {
		return TurnResult{}, &Error{Kind: ErrTruncated, Detail: "finish_reason=MAX_TOKENS"}
	}
	var text, thought strings.Builder
	calls := make([]models.LLMToolCall, 0)
	if candidate.Content != nil {
		for _, part := range candidate.Content.Parts {
			if part.Thought {
				thought.WriteString(part.Text)
			} else {
				text.WriteString(part.Text)
			}
			if part.FunctionCall != nil {
				args := strings.TrimSpace(string(part.FunctionCall.Args))
				if args == "" || args == "null" {
					args = "{}"
				}
				calls = append(calls, models.LLMToolCall{ID: models.NewID(), FunctionName: part.FunctionCall.Name, Arguments: args})
			}
		}
	}
	if usage := response.UsageMetadata; usage != nil && c.onUsage != nil {
		total := ResolveUsage(
			intPtrIfPositive(usage.PromptTokenCount), intPtrIfPositive(usage.completion()),
			intPtrIfPositive(usage.TotalTokenCount), request, text.String(), thought.String(), calls, true,
		)
		if total > 0 {
			c.onUsage(total)
		}
	}
	prose, splitReasoning := StripThinkTags(text.String(), false)
	if splitReasoning != "" {
		thought.WriteString(splitReasoning)
	}
	if strings.TrimSpace(prose) == "" && len(calls) == 0 {
		if all := thought.String(); strings.TrimSpace(all) != "" {
			return TurnResult{}, &Error{Kind: ErrEmptyResponse, Detail: fmt.Sprintf("仅返回思考内容（%d 字），正文为空。", len([]rune(all)))}
		}
		return TurnResult{}, &Error{Kind: ErrEmptyResponse, Detail: clip(raw)}
	}
	return TurnResult{Text: prose, Reasoning: thought.String(), Calls: calls}, nil
}

// CompleteToolCall returns functionCall parts from one non-streaming reply.
func (c *Gemini) CompleteToolCall(ctx context.Context, request Request) ([]models.LLMToolCall, error) {
	response, raw, err := c.send(ctx, request)
	if err != nil {
		return nil, err
	}
	if request.FailOnLength && len(response.Candidates) > 0 && response.Candidates[0].FinishReason == "MAX_TOKENS" {
		return nil, &Error{Kind: ErrTruncated, Detail: "finish_reason=MAX_TOKENS"}
	}
	calls := make([]models.LLMToolCall, 0)
	if len(response.Candidates) > 0 && response.Candidates[0].Content != nil {
		for _, part := range response.Candidates[0].Content.Parts {
			if part.FunctionCall == nil {
				continue
			}
			args := strings.TrimSpace(string(part.FunctionCall.Args))
			if args == "" || args == "null" {
				args = "{}"
			}
			calls = append(calls, models.LLMToolCall{ID: models.NewID(), FunctionName: part.FunctionCall.Name, Arguments: args})
		}
	}
	if c.onUsage != nil {
		var promptTokens, completionTokens, totalTokens *int
		if usage := response.UsageMetadata; usage != nil {
			promptTokens = intPtrIfPositive(usage.PromptTokenCount)
			completionTokens = intPtrIfPositive(usage.completion())
			totalTokens = intPtrIfPositive(usage.TotalTokenCount)
		}
		total := ResolveUsage(promptTokens, completionTokens, totalTokens, request, "", "", calls, true)
		if total > 0 {
			c.onUsage(total)
		}
	}
	if len(calls) == 0 {
		return nil, &Error{Kind: ErrEmptyResponse, Detail: "Gemini 未返回 functionCall 块：" + clip(raw)}
	}
	return calls, nil
}

// ListModels reads GET /v1beta/models.
func (c *Gemini) ListModels(ctx context.Context) ([]string, error) {
	req, err := c.makeRequest(ctx, "/models", nil, "application/json", "")
	if err != nil {
		return nil, err
	}
	data, err := doJSONRequest(c.httpClient, req)
	if err != nil {
		return nil, err
	}
	var decoded struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, &Error{Kind: ErrDecoding, Detail: "模型列表结构不符合预期"}
	}
	names := make([]string, 0, len(decoded.Models))
	for _, item := range decoded.Models {
		names = append(names, strings.TrimPrefix(item.Name, "models/"))
	}
	return dedupeSortedStrings(names), nil
}

// TestConnection sends a short non-streaming request.
func (c *Gemini) TestConnection(ctx context.Context) error {
	return probeConnection(ctx, c, c.provider.ResolvedModel())
}
