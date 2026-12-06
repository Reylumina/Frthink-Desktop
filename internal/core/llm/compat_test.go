package llm

import (
	"context"
	"errors"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

// A 4xx that names a field the server does not accept is the difference between a
// retry that works and a reply the author loses, so the classification has to read
// both the status and the wording of the body.
func TestRejectedFieldNeedsA4xxAndANamedField(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   bool
	}{
		{"openai names the tool field", 400, `{"error":{"message":"Unrecognized request argument supplied: tools"}}`, true},
		{"server says functions are not supported", 422, `functions is not supported for this model`, true},
		{"chinese wording", 400, `不支持的参数：tool_choice`, true},
		{"a different field is rejected", 400, `{"error":"invalid value for temperature"}`, false},
		{"a 500 that mentions tools is a failure, not a rejection", 500, `tool execution failed`, false},
		{"a 4xx with no wording is not a rejection", 400, `bad request`, false},
		{"success", 200, `tools are fine`, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := isUnsupportedTools(testCase.status, testCase.body)
			if got != testCase.want {
				t.Fatalf("isUnsupportedTools(%d, %q) = %v, want %v", testCase.status, testCase.body, got, testCase.want)
			}
		})
	}
	if !isUnsupportedPrefill(400, `assistant prefill is not supported`) {
		t.Fatalf("a rejected prefill went unnoticed")
	}
	if !isUnsupportedStreamOptions(400, `unknown field stream_options`) {
		t.Fatalf("a rejected stream_options went unnoticed")
	}
	if isUnsupportedPrefill(400, `unknown field temperature`) {
		t.Fatalf("a different rejection was read as a prefill")
	}
}

// Some servers refuse an assistant message as the last one, so the retry has to drop
// exactly that message and nothing else.
func TestStripTrailingPrefillRemovesOnlyAPrefill(t *testing.T) {
	prefill := models.AssistantMessage("某人推门")
	prefill.IsPrefix = true
	messages := []models.LLMMessage{models.UserMessage("接着写"), prefill}

	stripped, ok := stripTrailingPrefill(messages)
	if !ok || len(stripped) != 1 || stripped[0].Role != "user" {
		t.Fatalf("stripped = %+v, ok = %v", stripped, ok)
	}
	if len(messages) != 2 {
		t.Fatalf("the input slice was modified")
	}

	// A normal assistant message and an empty list both stay as they are.
	normal := []models.LLMMessage{models.UserMessage("接着写"), models.AssistantMessage("回答")}
	if _, ok := stripTrailingPrefill(normal); ok {
		t.Fatalf("a complete assistant message was stripped")
	}
	if _, ok := stripTrailingPrefill(nil); ok {
		t.Fatalf("an empty list reported a strip")
	}
}

// A canceled request must stay a cancellation; only a real transport failure is
// reported as an interrupted exchange, because the two produce different UI.
func TestNormalizeErrorKeepsCancellationAndWrapsTransportFailures(t *testing.T) {
	if got := normalizeError(context.Canceled); got == nil || got.Kind != ErrCancelled {
		t.Fatalf("cancel = %+v", got)
	}
	if got := normalizeError(context.DeadlineExceeded); got == nil || got.Kind != ErrCancelled {
		t.Fatalf("deadline = %+v", got)
	}
	apiErr := &Error{Kind: ErrTruncated, Detail: "cut"}
	if got := normalizeError(apiErr); got != apiErr {
		t.Fatalf("an api error was replaced: %+v", got)
	}
	transport := normalizeError(errors.New("dial tcp: i/o timeout"))
	if transport == nil || transport.Kind != ErrStream || !strings.Contains(transport.Detail, "i/o timeout") {
		t.Fatalf("transport = %+v", transport)
	}
	if got := normalizeError(nil); got != nil {
		t.Fatalf("nil produced %+v", got)
	}
}

// A server body is attached to the error message, so it is cut to a readable length
// without splitting a character.
func TestClipKeepsTheMessageReadable(t *testing.T) {
	if got := clip(" 短 "); got != "短" {
		t.Fatalf("clip = %q", got)
	}
	long := strings.Repeat("雨", 500)
	clipped := clip(long)
	if runes := []rune(clipped); len(runes) != 401 || runes[400] != '…' {
		t.Fatalf("clipped length = %d", len([]rune(clipped)))
	}
	if !strings.HasPrefix(clipped, "雨雨") {
		t.Fatalf("clipped text is not the head of the body")
	}
}
