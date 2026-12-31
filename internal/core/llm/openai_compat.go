package llm

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"frthink/internal/core/models"
)

var toolChoicePattern = regexp.MustCompile(`tool[_\s-]?choice`)

// isThinkingToolChoiceConflict reports an HTTP 400 that rejects combining
// thinking mode with forced tool_choice so callers can retry with thinking
// disabled while keeping tools intact.
func isThinkingToolChoiceConflict(status int, body string) bool {
	if status != http.StatusBadRequest {
		return false
	}
	lower := strings.ToLower(body)
	hasThinking := strings.Contains(lower, "thinking mode") || strings.Contains(lower, "thinking")
	return hasThinking && toolChoicePattern.MatchString(lower)
}

// isUnsupportedTools reports a 4xx that rejects the tool fields, so the caller
// can retry without them instead of failing the whole reply.
func isUnsupportedTools(status int, body string) bool {
	if isThinkingToolChoiceConflict(status, body) {
		return false
	}
	return rejectedField(status, body, "tool", "function", "tool_choice", "parallel_tool_calls")
}

// isUnsupportedPrefill reports a 4xx that rejects an assistant prefill.
func isUnsupportedPrefill(status int, body string) bool {
	if rejectedField(status, body, "prefix", "prefill", "继续") {
		return true
	}
	if !rejectedField(status, body, "assistant") {
		return false
	}
	lower := strings.ToLower(body)
	for _, hint := range []string{"last message", "final message", "trailing", "continue", "continuation", "续写"} {
		if strings.Contains(lower, hint) {
			return true
		}
	}
	return false
}

// isUnsupportedStreamOptions reports a 4xx that rejects stream_options.
func isUnsupportedStreamOptions(status int, body string) bool {
	return rejectedField(status, body, "stream_options", "include_usage")
}

// isUnsupportedReasoning reports a 4xx that rejects reasoning parameters.
func isUnsupportedReasoning(status int, body string) bool {
	return rejectedField(status, body, "reasoning", "effort", "summary", "thinking", "enable_thinking")
}

// requiresReasoning reports a 4xx that refuses to run with reasoning turned
// off. The disable field itself is the error, so the caller retries without it
// and lets the endpoint use its default, which is reasoning on.
func requiresReasoning(status int, body string) bool {
	if status < 400 || status >= 500 {
		return false
	}
	lower := strings.ToLower(body)
	for _, phrase := range []string{
		"reasoning is mandatory",
		"reasoning cannot be disabled",
		"reasoning can not be disabled",
		"reasoning cannot be turned off",
		"reasoning must be enabled",
		"cannot disable reasoning",
		"不能禁用推理", "推理不可关闭", "推理不能关闭", "推理为必选项", "必须开启推理",
	} {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}

// rejectsReasoning reports a 4xx that either forbids switching reasoning off or
// does not know the requested effort. The caller retries without the field and
// lets the endpoint's default apply.
func rejectsReasoning(status int, body string) bool {
	return requiresReasoning(status, body) || isUnsupportedReasoning(status, body)
}

// isUnsupportedTemperature reports a 4xx that rejects temperature.
func isUnsupportedTemperature(status int, body string) bool {
	return rejectedField(status, body, "temperature")
}

// retryOpenAIRequest strips the feature a 4xx rejected and reports whether the
// request should be retried. Streamed requests may also drop stream_options;
// non-streaming bodies never carry it.
func retryOpenAIRequest(req *Request, status int, body string) bool {
	if status < 400 || status >= 500 {
		return false
	}
	if isThinkingToolChoiceConflict(status, body) {
		return false
	}
	if req.Stream && req.SendStreamOptions && isUnsupportedStreamOptions(status, body) {
		req.SendStreamOptions = false
		return true
	}
	if len(req.Tools) > 0 && isUnsupportedTools(status, body) {
		req.Tools = nil
		req.ToolChoiceName = ""
		req.ParallelToolCalls = nil
		return true
	}
	if stripped, ok := stripTrailingPrefill(req.Messages); ok && isUnsupportedPrefill(status, body) {
		req.Messages = stripped
		return true
	}
	if !req.OmitThinking && !req.ForceThinkingDisabledLiteral && rejectsReasoning(status, body) {
		req.OmitThinking = true
		return true
	}
	return false
}

// rejectedField matches a 4xx body that names one of the fields as unknown or
// unsupported. Both the English and the Chinese wording are recognized, because
// compatible servers translate the message.
func rejectedField(status int, body string, fields ...string) bool {
	if status < 400 || status >= 500 {
		return false
	}
	lower := strings.ToLower(body)
	rejected := false
	for _, phrase := range []string{"unsupported", "not supported", "unknown", "unrecognized", "invalid", "not allowed", "unexpected", "不支持", "未知"} {
		if strings.Contains(lower, phrase) {
			rejected = true
			break
		}
	}
	if !rejected {
		return false
	}
	for _, field := range fields {
		if strings.Contains(lower, field) {
			return true
		}
	}
	return false
}

// stripTrailingPrefill drops a trailing assistant prefill, which some servers
// refuse as the last message.
func stripTrailingPrefill(messages []models.LLMMessage) ([]models.LLMMessage, bool) {
	if len(messages) == 0 {
		return messages, false
	}
	last := messages[len(messages)-1]
	if last.Role != "assistant" || !last.IsPrefix {
		return messages, false
	}
	return messages[:len(messages)-1], true
}

// normalizeError classifies a transport failure. A cancellation stays a
// cancellation; anything else is reported as an interrupted exchange so the
// message names what happened rather than showing a bare dial error.
func normalizeError(err error) *Error {
	if err == nil {
		return nil
	}
	if apiErr, ok := errors.AsType[*Error](err); ok {
		return apiErr
	}
	if errors.Is(err, context.Canceled) {
		return &Error{Kind: ErrCancelled, Err: err}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &Error{Kind: ErrTimeout, Err: err}
	}
	return &Error{Kind: ErrStream, Detail: err.Error(), Err: err}
}

func intPtrIfPositive(value int) *int {
	if value <= 0 {
		return nil
	}
	return new(value)
}

// clip shortens a server body so an error message stays readable.
func clip(text string) string {
	const limit = 400
	runes := []rune(sanitizeErrorText(strings.TrimSpace(text)))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit]) + "…"
}
