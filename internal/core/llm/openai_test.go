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
	text, err := client.Complete(context.Background(), request)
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
	calls, err := client.CompleteToolCall(context.Background(), request)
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
	text, err := client.Complete(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if text != "照常写" || attempts != 2 {
		t.Fatalf("text = %q, attempts = %d", text, attempts)
	}
}

func TestOpenAIDeepSeekRequestsStreamUsage(t *testing.T) {
	server := sseServer(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "stream_options") || !strings.Contains(string(body), "include_usage") {
			t.Errorf("DeepSeek stream did not request usage: %s", body)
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
	turn, err := client.CompleteTurn(context.Background(), NewRequest("test-model", []models.LLMMessage{models.UserMessage("hi")}))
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
	_, err := client.Complete(context.Background(), request)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Kind != ErrTruncated {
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
	text, err := client.Complete(context.Background(), request)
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
	_, err := client.Complete(context.Background(), request)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Kind != ErrEmptyResponse {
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
	modelsList, err := client.ListModels(context.Background())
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
