package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"frthink/internal/core/models"
)

func (c *Gemini) send(ctx context.Context, request Request) (*geminiResponse, string, error) {
	ctx, cancel := withNonStreamingTimeout(ctx)
	defer cancel()
	req := request
	req.Stream = false
	cacheKey, cacheName := c.resolveExplicitCacheName(ctx, req)
	resp, raw, err := c.sendOnce(ctx, req, cacheName)
	if err != nil && cacheName != "" {
		if apiErr, ok := errors.AsType[*Error](err); ok && apiErr.Kind == ErrHTTP && (apiErr.Status == 400 || apiErr.Status == 403 || apiErr.Status == 404) {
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
	return doCompletionJSON(c.httpClient, httpReq, func(decoded *geminiResponse) error {
		if decoded.Error == nil {
			return nil
		}
		return &Error{Kind: ErrStream, Detail: decoded.Error.detail()}
	})
}

// Complete returns one non-streaming reply with think tags removed.
func (c *Gemini) Complete(ctx context.Context, request Request) (string, error) {
	return completeFromTurn(ctx, c, request, "Gemini 只返回了函数调用，没有正文。", "")
}

// CompleteTurn returns prose, thought text and function calls from one
// non-streaming reply.
func (c *Gemini) CompleteTurn(ctx context.Context, request Request) (TurnResult, error) {
	response, raw, err := c.send(ctx, request)
	if err != nil {
		return TurnResult{}, err
	}
	if len(response.Candidates) == 0 {
		return TurnResult{raw: raw}, nil
	}
	candidate := response.Candidates[0]
	if err := truncationError(request, normalizeFinishReason(candidate.FinishReason)); err != nil {
		return TurnResult{}, err
	}
	text, thought, calls := collectGeminiCandidate(candidate)
	c.reportGeminiUsage(geminiUsageReport{
		usage:   response.UsageMetadata,
		request: request,
		text:    text.String(),
		thought: thought.String(),
		calls:   calls,
	})
	prose, splitReasoning := StripThinkTags(text.String(), false)
	if splitReasoning != "" {
		thought.WriteString(splitReasoning)
	}
	return TurnResult{Text: prose, Reasoning: thought.String(), Calls: calls, raw: raw}, nil
}

func collectGeminiCandidate(candidate geminiCandidate) (text, thought strings.Builder, calls []models.LLMToolCall) {
	calls = make([]models.LLMToolCall, 0)
	if candidate.Content == nil {
		return text, thought, calls
	}
	for _, part := range candidate.Content.Parts {
		if part.Thought {
			thought.WriteString(part.Text)
		} else {
			text.WriteString(part.Text)
		}
		if part.FunctionCall != nil {
			calls = append(calls, models.LLMToolCall{
				ID:           models.NewID(),
				FunctionName: part.FunctionCall.Name,
				Arguments:    normalizeToolArgs(string(part.FunctionCall.Args)),
			})
		}
	}
	return text, thought, calls
}

type geminiUsageReport struct {
	usage   *geminiUsage
	request Request
	text    string
	thought string
	calls   []models.LLMToolCall
}

func (c *Gemini) reportGeminiUsage(report geminiUsageReport) {
	if report.usage == nil || c.onUsage == nil {
		return
	}
	total := ResolveUsage(
		intPtrIfPositive(report.usage.PromptTokenCount), intPtrIfPositive(report.usage.completion()),
		intPtrIfPositive(report.usage.TotalTokenCount), report.request, report.text, report.thought, report.calls, true,
	)
	if total > 0 {
		c.onUsage(total)
	}
}

// CompleteToolCall returns functionCall parts from one non-streaming reply.
func (c *Gemini) CompleteToolCall(ctx context.Context, request Request) ([]models.LLMToolCall, error) {
	turn, err := c.CompleteTurn(ctx, request)
	if err != nil {
		return nil, err
	}
	if len(turn.Calls) == 0 {
		return nil, &Error{Kind: ErrEmptyResponse, Detail: "Gemini 未返回 functionCall 块：" + clip(turn.raw)}
	}
	return turn.Calls, nil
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
