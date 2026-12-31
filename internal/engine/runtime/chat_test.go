package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestCompleteChat(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":    "chatcmpl-complete",
			"model": "test-model",
			"choices": []map[string]any{
				{
					"index":         0,
					"finish_reason": "stop",
					"message": map[string]any{
						"role":    "assistant",
						"content": "风声渐息。",
					},
				},
			},
		})
	}))
	defer srv.Close()

	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.BaseURL = srv.URL
	provider.Model = "test-model"
	ai := NewProviderRuntime(nil)

	text, err := ai.CompleteChat(t.Context(), ChatParams{
		Provider: provider,
		APIKey:   "test-key",
		Model:    "test-model",
		Messages: []models.LLMMessage{models.UserMessage("续写")},
	})
	if err != nil {
		t.Fatalf("CompleteChat: %v", err)
	}
	if text != "风声渐息。" {
		t.Fatalf("CompleteChat = %q, want %q", text, "风声渐息。")
	}
}

func TestStreamChat(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		chunks := []string{
			`data: {"id":"1","choices":[{"index":0,"delta":{"reasoning_content":"先想"}}]}`,
			`data: {"id":"1","choices":[{"index":0,"delta":{"content":"雨落"}}]}`,
			`data: {"id":"1","choices":[{"index":0,"delta":{"content":"下来。"},"finish_reason":"stop"}]}`,
			`data: {"id":"1","choices":[],"usage":{"prompt_tokens":12,"completion_tokens":5,"total_tokens":17}}`,
			`data: [DONE]`,
		}
		for _, c := range chunks {
			_, _ = w.Write([]byte(c + "\n\n"))
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer srv.Close()

	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.BaseURL = srv.URL
	provider.Model = "test-model"
	ai := NewProviderRuntime(nil)

	var reasoning, content strings.Builder
	var finished bool
	var finishReason string
	var detail UsageDetail
	for ev := range ai.StreamChat(t.Context(), ChatParams{
		Provider:          provider,
		APIKey:            "test-key",
		Model:             "test-model",
		Messages:          []models.LLMMessage{models.UserMessage("写一句")},
		SendStreamOptions: true,
	}) {
		switch ev.Kind {
		case ChatEventReasoning:
			reasoning.WriteString(ev.Text)
		case ChatEventDelta:
			content.WriteString(ev.Text)
		case ChatEventFinished:
			finished = true
			finishReason = ev.Reason
			detail = ev.Detail
		case ChatEventError:
			t.Fatalf("unexpected stream error: %v", ev.Err)
		}
	}
	if !finished {
		t.Fatal("expected ChatEventFinished")
	}
	if reasoning.String() != "先想" {
		t.Fatalf("reasoning = %q, want %q", reasoning.String(), "先想")
	}
	if content.String() != "雨落下来。" {
		t.Fatalf("content = %q, want %q", content.String(), "雨落下来。")
	}
	if finishReason != "stop" {
		t.Fatalf("finishReason = %q, want %q", finishReason, "stop")
	}
	if !detail.Reported || detail.PromptTokens != 12 || detail.CompletionTokens != 5 {
		t.Fatalf("unexpected usage detail: %+v", detail)
	}
}

func TestCompleteTurn(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":    "chatcmpl-turn",
			"model": "test-model",
			"choices": []map[string]any{
				{
					"index":         0,
					"finish_reason": "tool_calls",
					"message": map[string]any{
						"role":    "assistant",
						"content": "我先查阅设定。",
						"tool_calls": []map[string]any{
							{
								"id":   "call_1",
								"type": "function",
								"function": map[string]any{
									"name":      "read_world",
									"arguments": `{"query":"林渊"}`,
								},
							},
						},
					},
				},
			},
		})
	}))
	defer srv.Close()

	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.BaseURL = srv.URL
	provider.Model = "test-model"
	ai := NewProviderRuntime(nil)

	res, supported, err := ai.CompleteTurn(t.Context(), ChatParams{
		Provider: provider,
		APIKey:   "test-key",
		Model:    "test-model",
		Messages: []models.LLMMessage{models.UserMessage("查看林渊")},
		Tools: []models.LLMToolDefinition{
			{
				Name:           "read_world",
				Description:    "read world",
				ParametersJSON: `{"type":"object","properties":{"query":{"type":"string"}}}`,
			},
		},
	})
	if err != nil {
		t.Fatalf("CompleteTurn: %v", err)
	}
	if !supported {
		t.Fatal("expected OpenAI-compatible provider to support CompleteTurn")
	}
	if res.Text != "我先查阅设定。" {
		t.Fatalf("Text = %q, want %q", res.Text, "我先查阅设定。")
	}
	if len(res.Calls) != 1 || res.Calls[0].FunctionName != "read_world" {
		t.Fatalf("unexpected Calls: %+v", res.Calls)
	}
}

func TestIsCancelledAndStreamPolicy(t *testing.T) {
	if !IsCancelled(context.Canceled) {
		t.Fatal("expected context.Canceled to be reported as cancelled")
	}
	if IsCancelled(errors.New("boom")) {
		t.Fatal("expected generic error not to be reported as cancelled")
	}
	if IsCancelled(nil) {
		t.Fatal("expected nil not to be reported as cancelled")
	}
	policy := StreamPolicy{MaxAttempts: 2}
	if policy.ShouldRetry(0, context.Canceled) {
		t.Fatal("cancelled error must not retry")
	}
	if policy.ClassifyError(nil) != "" {
		t.Fatalf("ClassifyError(nil) = %q, want empty", policy.ClassifyError(nil))
	}
	if HTTPStatus(errors.New("plain")) != 0 {
		t.Fatal("expected HTTPStatus(plain) == 0")
	}
	if EmptyResponseError() == nil {
		t.Fatal("expected non-nil EmptyResponseError")
	}
	def := DefaultStreamRetryPolicy()
	if def.MaxAttempts != 6 {
		t.Fatalf("DefaultStreamRetryPolicy().MaxAttempts = %d, want 6", def.MaxAttempts)
	}
	if !def.ShouldRetry(4, errors.New("boom")) && !def.ShouldRetry(4, context.DeadlineExceeded) {
		t.Fatal("expected 5th retry (attempt index 4, 15s backoff) to be allowed")
	}
	if def.ShouldRetry(5, context.DeadlineExceeded) {
		t.Fatal("expected attempt index 5 (beyond 6 total attempts) not to retry")
	}
}
