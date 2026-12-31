package pccore

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type stubStreamingLocalBackend struct {
	deltas []string
}

func (b stubStreamingLocalBackend) ListModels(context.Context) ([]LocalModelEntry, error) {
	return []LocalModelEntry{{ID: "qwen-local", Object: "model"}}, nil
}

func (b stubStreamingLocalBackend) ChatCompletion(_ context.Context, attemptID string, _ json.RawMessage) (json.RawMessage, error) {
	return json.Marshal(map[string]any{
		"id":     attemptID,
		"object": "chat.completion",
		"choices": []map[string]any{
			{"index": 0, "message": map[string]any{"role": "assistant", "content": strings.Join(b.deltas, "")}, "finish_reason": "stop"},
		},
	})
}

func (b stubStreamingLocalBackend) StreamChatCompletion(_ context.Context, attemptID string, _ json.RawMessage, onDelta func(string)) (json.RawMessage, error) {
	var full strings.Builder
	for _, d := range b.deltas {
		full.WriteString(d)
		if onDelta != nil {
			onDelta(d)
		}
	}
	return json.Marshal(map[string]any{
		"id":     attemptID,
		"object": "chat.completion",
		"choices": []map[string]any{
			{"index": 0, "message": map[string]any{"role": "assistant", "content": full.String()}, "finish_reason": "stop"},
		},
		"usage": map[string]any{
			"prompt_tokens":     11,
			"completion_tokens": 7,
			"total_tokens":      18,
		},
	})
}

func TestLocalLLMStreamingSSEAndRecoverySnapshot(t *testing.T) {
	srv, tok, ts := newTestServerWithToken(t)
	srv.SetLocalLLMBackend(stubStreamingLocalBackend{deltas: []string{"你好", "，世界！"}})

	attemptID := "chat-stream-sse-1"
	reqBody := []byte(`{"model":"qwen-local","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+"/v1/local-llm/v1/chat/completions", bytes.NewReader(reqBody))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", attemptID)

	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, raw)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}
	body := string(raw)
	if !strings.Contains(body, `"object":"chat.completion.chunk"`) ||
		!strings.Contains(body, `"content":"你好"`) ||
		!strings.Contains(body, `"content":"，世界！"`) ||
		!strings.Contains(body, `"finish_reason":"stop"`) ||
		!strings.Contains(body, "data: [DONE]") {
		t.Fatalf("unexpected SSE body:\n%s", body)
	}

	// Verify completed snapshot is recorded for recovery and includes usage.
	getReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, ts.URL+"/v1/local-llm/completions/"+attemptID, nil)
	if err != nil {
		t.Fatal(err)
	}
	getReq.Header.Set("Authorization", "Bearer "+tok)
	getResp, err := ts.Client().Do(getReq)
	if err != nil {
		t.Fatal(err)
	}
	getRaw, err := io.ReadAll(getResp.Body)
	_ = getResp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	var st LocalCompletionStatus
	if err := json.Unmarshal(getRaw, &st); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if st.Status != "completed" {
		t.Fatalf("status = %q, want completed", st.Status)
	}
	if got := ExtractCompletionText(st.Response); got != "你好，世界！" {
		t.Fatalf("recovered text = %q, want 你好，世界！", got)
	}
	if !strings.Contains(string(st.Response), `"total_tokens":18`) {
		t.Fatalf("recovered snapshot missing usage: %s", st.Response)
	}
}
