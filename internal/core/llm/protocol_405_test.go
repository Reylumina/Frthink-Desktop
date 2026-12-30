package llm

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"frthink/internal/core/models"
)

func TestOpenAISceneDraftHeaderAndStreamOptionsRetry(t *testing.T) {
	var attempts atomic.Int32
	var gotSceneDraftHeader string
	var secondAttemptHasStreamOptions bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n == 1 {
			gotSceneDraftHeader = r.Header.Get("X-Scene-Draft")
			http.Error(w, `{"error":{"message":"unexpected field stream_options"}}`, http.StatusUnprocessableEntity)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		secondAttemptHasStreamOptions = strings.Contains(string(raw), "stream_options")
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
	}))
	defer srv.Close()

	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.BaseURL = srv.URL
	provider.Model = "gpt-test"
	provider.Stream = true

	client := NewOpenAI(srv.URL, "test-key", provider, nil)
	req := NewRequest("gpt-test", []models.LLMMessage{models.UserMessage("hi")})
	req.Stream = true
	req.SendStreamOptions = true
	req.AttemptID = "scene-draft-123"

	var gotText string
	var gotErr error
	for ev := range client.Stream(context.Background(), req) {
		switch ev.Type {
		case EventDelta:
			gotText += ev.Text
		case EventError:
			gotErr = ev.Err
		}
	}
	if gotErr != nil {
		t.Fatalf("unexpected error: %v", gotErr)
	}
	if gotSceneDraftHeader != "1" {
		t.Fatalf("X-Scene-Draft = %q, want %q", gotSceneDraftHeader, "1")
	}
	if attempts.Load() != 2 {
		t.Fatalf("attempts = %d, want 2", attempts.Load())
	}
	if secondAttemptHasStreamOptions {
		t.Fatal("expected second attempt to omit stream_options")
	}
	if gotText != "ok" {
		t.Fatalf("gotText = %q, want %q", gotText, "ok")
	}
}
