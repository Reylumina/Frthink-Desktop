package llm

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func sseServer(t *testing.T, handler func(http.ResponseWriter, *http.Request)) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	return server
}

func writeSSE(w http.ResponseWriter, payload string) {
	_, _ = fmt.Fprintln(w, "data: "+payload)
	_, _ = fmt.Fprintln(w)
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
}

func collect(t *testing.T, client Client, request Request) (string, string, int) {
	t.Helper()
	var text, reasoning strings.Builder
	usage := 0
	finished := false
	for event := range client.Stream(context.Background(), request) {
		switch event.Type {
		case EventDelta:
			text.WriteString(event.Text)
		case EventReasoning:
			reasoning.WriteString(event.Text)
		case EventFinished:
			finished = true
			usage = event.Usage
		case EventError:
			t.Fatalf("stream error: %v", event.Err)
		}
	}
	if !finished {
		t.Fatal("stream ended without a finished event")
	}
	return text.String(), reasoning.String(), usage
}

func TestAnthropicStream(t *testing.T) {
	server := sseServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "test-key" {
			t.Errorf("x-api-key = %q", r.Header.Get("x-api-key"))
		}
		if r.Header.Get("anthropic-version") == "" {
			t.Error("missing anthropic-version")
		}
		writeSSE(w, `{"type":"message_start","message":{"usage":{"input_tokens":5}}}`)
		writeSSE(w, `{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"想"}}`)
		writeSSE(w, `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"你好"}}`)
		writeSSE(w, `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":3}}`)
		writeSSE(w, `{"type":"message_stop"}`)
	})
	provider := models.NewProviderSetting(models.ProviderAnthropic)
	provider.BaseURL = server.URL
	provider.Model = "claude-test"
	client := NewAnthropic(server.URL, "test-key", provider, nil)
	request := NewRequest("claude-test", []models.LLMMessage{models.UserMessage("hi")})
	text, reasoning, usage := collect(t, client, request)
	if text != "你好" || reasoning != "想" {
		t.Fatalf("text=%q reasoning=%q", text, reasoning)
	}
	if usage != 8 {
		t.Fatalf("usage = %d, want 8", usage)
	}
}

func TestAnthropicComplete(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"content":[{"type":"text","text":"正文"}],"stop_reason":"end_turn","usage":{"input_tokens":3,"output_tokens":2}}`)
	}))
	defer server.Close()
	provider := models.NewProviderSetting(models.ProviderAnthropic)
	client := NewAnthropic(server.URL, "k", provider, nil)
	text, err := client.Complete(context.Background(), NewRequest("claude-test", []models.LLMMessage{models.UserMessage("hi")}))
	if err != nil {
		t.Fatal(err)
	}
	if text != "正文" {
		t.Fatalf("text = %q", text)
	}
}

func TestGeminiStream(t *testing.T) {
	server := sseServer(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/v1beta/models/gemini-test:streamGenerateContent") {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("x-goog-api-key") != "test-key" {
			t.Errorf("x-goog-api-key = %q", r.Header.Get("x-goog-api-key"))
		}
		writeSSE(w, `{"candidates":[{"content":{"parts":[{"text":"你"}]}}]}`)
		writeSSE(w, `{"candidates":[{"content":{"parts":[{"text":"好"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":2,"totalTokenCount":7}}`)
	})
	provider := models.NewProviderSetting(models.ProviderGemini)
	provider.BaseURL = server.URL
	provider.Model = "gemini-test"
	client := NewGemini(server.URL, "test-key", provider, nil)
	request := NewRequest("gemini-test", []models.LLMMessage{models.UserMessage("hi")})
	text, reasoning, usage := collect(t, client, request)
	if text != "你好" || reasoning != "" {
		t.Fatalf("text=%q reasoning=%q", text, reasoning)
	}
	if usage != 7 {
		t.Fatalf("usage = %d, want 7", usage)
	}
}

func TestTurnClientsReturnTextWithCalls(t *testing.T) {
	anthropicServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"content":[{"type":"text","text":"先查一下。"},{"type":"tool_use","id":"c1","name":"grep_manuscript","input":{"pattern":"栈桥"}}],"stop_reason":"tool_use"}`)
	}))
	defer anthropicServer.Close()
	anthropic := NewAnthropic(anthropicServer.URL, "k", models.NewProviderSetting(models.ProviderAnthropic), nil)
	turn, err := anthropic.CompleteTurn(context.Background(), NewRequest("claude-test", []models.LLMMessage{models.UserMessage("hi")}))
	if err != nil {
		t.Fatal(err)
	}
	if turn.Text != "先查一下。" || len(turn.Calls) != 1 || turn.Calls[0].FunctionName != "grep_manuscript" {
		t.Fatalf("turn = %+v", turn)
	}

	geminiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"candidates":[{"content":{"parts":[{"text":"先查一下。"},{"functionCall":{"name":"read_entity_page","args":{"entity_id":"c1"}}}]},"finishReason":"STOP"}]}`)
	}))
	defer geminiServer.Close()
	gemini := NewGemini(geminiServer.URL, "k", models.NewProviderSetting(models.ProviderGemini), nil)
	turn, err = gemini.CompleteTurn(context.Background(), NewRequest("gemini-test", []models.LLMMessage{models.UserMessage("hi")}))
	if err != nil {
		t.Fatal(err)
	}
	if turn.Text != "先查一下。" || len(turn.Calls) != 1 || turn.Calls[0].FunctionName != "read_entity_page" {
		t.Fatalf("turn = %+v", turn)
	}
}

func TestGeminiComplete(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"candidates":[{"content":{"parts":[{"text":"正文"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":3,"candidatesTokenCount":2,"totalTokenCount":5}}`)
	}))
	defer server.Close()
	provider := models.NewProviderSetting(models.ProviderGemini)
	client := NewGemini(server.URL, "k", provider, nil)
	text, err := client.Complete(context.Background(), NewRequest("gemini-test", []models.LLMMessage{models.UserMessage("hi")}))
	if err != nil {
		t.Fatal(err)
	}
	if text != "正文" {
		t.Fatalf("text = %q", text)
	}
}
