package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"frthink/internal/core/models"
)

func TestOpenAIStream(t *testing.T) {
	server := sseServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		writeSSE(w, `{"choices":[{"delta":{"reasoning_content":"想"}}]}`)
		writeSSE(w, `{"choices":[{"delta":{"content":"先<thi"}}]}`)
		writeSSE(w, `{"choices":[{"delta":{"content":"nk>内</thi"}}]}`)
		writeSSE(w, `{"choices":[{"delta":{"content":"nk>后说"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":3,"total_tokens":8}}`)
		writeSSE(w, `[DONE]`)
	})
	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.BaseURL = server.URL
	provider.Model = "test-model"
	client := NewOpenAI(server.URL, "test-key", provider, nil)
	request := NewRequest("test-model", []models.LLMMessage{models.UserMessage("hi")})
	text, reasoning, usage := collect(t, client, request)
	if text != "先后说" || reasoning != "想内" {
		t.Fatalf("text=%q reasoning=%q", text, reasoning)
	}
	if usage != 8 {
		t.Fatalf("usage = %d, want 8", usage)
	}
}

func TestOpenAIComplete(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var decoded map[string]any
		if err := json.Unmarshal(body, &decoded); err != nil {
			t.Errorf("body: %v", err)
		}
		if decoded["stream"] != false {
			t.Errorf("stream = %v", decoded["stream"])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"第一段\n\n第二段"},"finish_reason":"stop"}],"usage":{"prompt_tokens":4,"completion_tokens":2,"total_tokens":6}}`)
	}))
	defer server.Close()
	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.BaseURL = server.URL
	client := NewOpenAI(server.URL, "k", provider, nil)
	request := NewRequest("test-model", []models.LLMMessage{models.UserMessage("hi")})
	request.Stream = false
	text, err := client.Complete(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if text != "第一段\n\n第二段" {
		t.Fatalf("text = %q", text)
	}
}

func TestOpenAIToolCalls(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"","tool_calls":[{"id":"c1","function":{"name":"save","arguments":"{\"x\":1}"}}]},"finish_reason":"tool_calls"}]}`)
	}))
	defer server.Close()
	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.BaseURL = server.URL
	client := NewOpenAI(server.URL, "k", provider, nil)
	request := NewRequest("test-model", []models.LLMMessage{models.UserMessage("hi")})
	request.Stream = false
	calls, err := client.CompleteToolCall(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0].FunctionName != "save" || calls[0].Arguments != `{"x":1}` {
		t.Fatalf("calls = %+v", calls)
	}
}

// An endpoint that requires reasoning answers 400 when the request disables it;
// the client retries without the disable field instead of failing the reply.
func TestOpenAIStreamRetriesWhenReasoningIsMandatory(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "reasoning_effort") || strings.Contains(string(body), `"reasoning"`) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprint(w, `{"error":{"message":"Reasoning is mandatory for this endpoint and cannot be disabled.","code":400,"metadata":{"provider_name":null}}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		writeSSE(w, `{"choices":[{"delta":{"content":"照常写"},"finish_reason":"stop"}]}`)
		writeSSE(w, `[DONE]`)
	}))
	defer server.Close()
	provider := models.NewProviderSetting(models.ProviderOpenRouter)
	provider.BaseURL = server.URL
	client := NewOpenAI(server.URL, "k", provider, nil)
	text, _, _ := collect(t, client, NewRequest("test-model", []models.LLMMessage{models.UserMessage("hi")}))
	if text != "照常写" || attempts != 2 {
		t.Fatalf("text = %q, attempts = %d", text, attempts)
	}
}

// The same 400 on the non-streaming path retries without the disable field.
func TestOpenAICompleteRetriesWhenReasoningIsMandatory(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "reasoning_effort") || strings.Contains(string(body), `"reasoning"`) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprint(w, `{"error":{"message":"Reasoning is mandatory for this endpoint and cannot be disabled.","code":400,"metadata":{"provider_name":null}}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"照常写"},"finish_reason":"stop"}]}`)
	}))
	defer server.Close()
	provider := models.NewProviderSetting(models.ProviderOpenRouter)
	provider.BaseURL = server.URL
	client := NewOpenAI(server.URL, "k", provider, nil)
	request := NewRequest("test-model", []models.LLMMessage{models.UserMessage("hi")})
	request.Stream = false
	text, err := client.Complete(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if text != "照常写" || attempts != 2 {
		t.Fatalf("text = %q, attempts = %d", text, attempts)
	}
}

func TestOpenAIDeepSeekOmitsStreamOptions(t *testing.T) {
	server := sseServer(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "stream_options") {
			t.Errorf("DeepSeek stream must not send stream_options: %s", body)
		}
		writeSSE(w, `{"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}`)
		writeSSE(w, `[DONE]`)
	})
	provider := models.NewProviderSetting(models.ProviderDeepSeek)
	provider.BaseURL = server.URL
	provider.Model = "deepseek-test"
	client := NewOpenAI(server.URL, "k", provider, nil)
	request := NewRequest("deepseek-test", []models.LLMMessage{models.UserMessage("hi")})
	text, _, _ := collect(t, client, request)
	if text != "ok" {
		t.Fatalf("text = %q", text)
	}
}

func TestOpenAICompleteToolCallRetriesThinkingDisabledOnToolChoiceConflict(t *testing.T) {
	attempts := 0
	var secondBody map[string]any
	var secondKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		raw, _ := io.ReadAll(r.Body)
		if attempts == 1 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprint(w, `{"error":{"message":"Thinking mode does not support tool_choice"}}`)
			return
		}
		secondKey = r.Header.Get("Idempotency-Key")
		if err := json.Unmarshal(raw, &secondBody); err != nil {
			t.Errorf("decode retry body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"","tool_calls":[{"id":"c1","function":{"name":"create_character_card","arguments":"{\"name\":\"林渊\"}"}}]},"finish_reason":"tool_calls"}]}`)
	}))
	defer server.Close()

	provider := models.NewProviderSetting(models.ProviderDeepSeek)
	provider.BaseURL = server.URL
	client := NewOpenAI(server.URL, "k", provider, nil)
	request := NewRequest("deepseek-chat", []models.LLMMessage{models.UserMessage("hi")})
	request.AttemptID = "ingest-123"
	request.Tools = []models.LLMToolDefinition{{
		Name:           "create_character_card",
		Description:    "create card",
		ParametersJSON: `{"type":"object","properties":{"name":{"type":"string"}}}`,
	}}
	request.ToolChoiceName = "create_character_card"

	calls, err := client.CompleteToolCall(t.Context(), request)
	if err != nil {
		t.Fatalf("CompleteToolCall: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	if secondKey != "ingest-123-thinking-disabled" {
		t.Fatalf("Idempotency-Key = %q, want %q", secondKey, "ingest-123-thinking-disabled")
	}
	thinking, _ := secondBody["thinking"].(map[string]any)
	if thinking["type"] != "disabled" {
		t.Fatalf("retry thinking = %v, want {type:disabled}", secondBody["thinking"])
	}
	if _, ok := secondBody["tools"]; !ok {
		t.Fatalf("retry stripped tools: %v", secondBody)
	}
	if _, ok := secondBody["tool_choice"]; !ok {
		t.Fatalf("retry stripped tool_choice: %v", secondBody)
	}
	if len(calls) != 1 || calls[0].FunctionName != "create_character_card" {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestOpenAIReasoningModelsUseMaxCompletionTokens(t *testing.T) {
	request := NewRequest("o3-mini", []models.LLMMessage{models.UserMessage("hi")})
	request.MaxTokens = 1234
	body, err := request.JSONBody(false, models.ProviderOpenAICompatible, models.ThinkingOff, models.ReasoningNone)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["max_completion_tokens"] != float64(1234) {
		t.Fatalf("max_completion_tokens = %v", decoded["max_completion_tokens"])
	}
	if _, ok := decoded["max_tokens"]; ok {
		t.Fatalf("the reasoning model still received max_tokens: %s", body)
	}
}

func TestOpenAICompleteTurnKeepsCallsWithProse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"先查一下。","tool_calls":[{"id":"c1","function":{"name":"grep_manuscript","arguments":"{\"pattern\":\"栈桥\"}"}}]},"finish_reason":"tool_calls"}]}`)
	}))
	defer server.Close()
	client := NewOpenAI(server.URL, "k", models.NewProviderSetting(models.ProviderOpenAICompatible), nil)
	turn, err := client.CompleteTurn(t.Context(), NewRequest("test-model", []models.LLMMessage{models.UserMessage("hi")}))
	if err != nil {
		t.Fatal(err)
	}
	if turn.Text != "先查一下。" || len(turn.Calls) != 1 || turn.Calls[0].FunctionName != "grep_manuscript" {
		t.Fatalf("turn = %+v", turn)
	}
}

func TestOpenAICompleteRejectsATruncatedReply(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"写到一半"},"finish_reason":"length"}]}`)
	}))
	defer server.Close()
	client := NewOpenAI(server.URL, "k", models.NewProviderSetting(models.ProviderOpenAICompatible), nil)
	request := NewRequest("test-model", []models.LLMMessage{models.UserMessage("hi")})
	request.Stream = false
	request.FailOnLength = true
	_, err := client.Complete(t.Context(), request)
	if apiErr, ok := errors.AsType[*Error](err); !ok || apiErr.Kind != ErrTruncated {
		t.Fatalf("err = %v, want ErrTruncated", err)
	}
}

// A server that does not know the tool fields answers 400; the client retries
// once without them instead of failing the reply.
func TestOpenAICompleteRetriesWithoutTools(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), `"tools"`) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprint(w, `{"error":{"message":"unsupported parameter: tools"}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"没有工具也行"},"finish_reason":"stop"}]}`)
	}))
	defer server.Close()
	client := NewOpenAI(server.URL, "k", models.NewProviderSetting(models.ProviderOpenAICompatible), nil)
	request := NewRequest("test-model", []models.LLMMessage{models.UserMessage("hi")})
	request.Stream = false
	request.Tools = []models.LLMToolDefinition{{Name: "grep_manuscript", ParametersJSON: `{"type":"object"}`}}
	text, err := client.Complete(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if text != "没有工具也行" || attempts != 2 {
		t.Fatalf("text = %q, attempts = %d", text, attempts)
	}
}

func TestOpenAICompleteRejectsATruncatedReplyAndAnEmptyChoice(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[]}`)
	}))
	defer server.Close()
	client := NewOpenAI(server.URL, "k", models.NewProviderSetting(models.ProviderOpenAICompatible), nil)
	request := NewRequest("test-model", []models.LLMMessage{models.UserMessage("hi")})
	request.Stream = false
	_, err := client.Complete(t.Context(), request)
	if apiErr, ok := errors.AsType[*Error](err); !ok || apiErr.Kind != ErrEmptyResponse {
		t.Fatalf("err = %v, want ErrEmptyResponse", err)
	}
}

func TestOpenAIListModelsSortsAndDeduplicates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"data":[{"id":"b"},{"id":"a"},{"id":"b"},{"id":""}]}`)
	}))
	defer server.Close()
	client := NewOpenAI(server.URL, "k", models.NewProviderSetting(models.ProviderOpenAICompatible), nil)
	modelsList, err := client.ListModels(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(modelsList) != 2 || modelsList[0] != "a" || modelsList[1] != "b" {
		t.Fatalf("models = %v", modelsList)
	}
}

func TestNormalizeErrorKeepsCancellation(t *testing.T) {
	if got := normalizeError(context.Canceled); got.Kind != ErrCancelled {
		t.Fatalf("kind = %q, want %q", got.Kind, ErrCancelled)
	}
	classified := &Error{Kind: ErrHTTP, Status: 500}
	if got := normalizeError(classified); got != classified {
		t.Fatalf("an already classified error must pass through, got %+v", got)
	}
	if got := normalizeError(errors.New("dial tcp: refused")); got.Kind != ErrStream {
		t.Fatalf("kind = %q, want %q", got.Kind, ErrStream)
	}
}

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
	for ev := range client.Stream(t.Context(), req) {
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
