package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"frthink/internal/core/models"
)

func TestBaselineDedupeSortedStrings(t *testing.T) {
	input := []string{"b", "", "a", "b", "  ", "a"}
	original := append([]string(nil), input...)
	got := dedupeSortedStrings(input)
	want := []string{"  ", "a", "b"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("dedupeSortedStrings() = %#v, want %#v", got, want)
	}
	if !reflect.DeepEqual(input, original) {
		t.Fatalf("dedupeSortedStrings mutated input: %#v", input)
	}
	empty := dedupeSortedStrings(nil)
	if empty == nil || len(empty) != 0 {
		t.Fatalf("dedupeSortedStrings(nil) = %#v, want non-nil empty", empty)
	}
}

func TestBaselineRecoverStream(t *testing.T) {
	t.Run("nil opener closes", checkRecoverStreamNilOpener)
	t.Run("retry before visible", checkRecoverStreamRetryBeforeVisible)
	t.Run("retry exhausted", checkRecoverStreamRetryExhausted)
	t.Run("visible then error", checkRecoverStreamVisibleThenError)
	t.Run("cancel during backoff", checkRecoverStreamCancelDuringBackoff)
}

func baselineEventStream(events ...Event) <-chan Event {
	ch := make(chan Event, len(events))
	for _, event := range events {
		ch <- event
	}
	close(ch)
	return ch
}

func collectBaselineEvents(ch <-chan Event) []Event {
	var out []Event
	for event := range ch {
		out = append(out, event)
	}
	return out
}

func checkRecoverStreamNilOpener(t *testing.T) {
	t.Helper()
	events := collectBaselineEvents(RecoverStream(t.Context(), StreamRetryPolicy{}, nil))
	if len(events) != 0 {
		t.Fatalf("events = %+v, want none", events)
	}
}

func checkRecoverStreamRetryBeforeVisible(t *testing.T) {
	t.Helper()
	attempts := 0
	retries := 0
	policy := StreamRetryPolicy{
		MaxAttempts: 2,
		Backoff:     func(int) time.Duration { return 0 },
		OnRetry: func(attempt int, delay time.Duration, fault RequestFault) {
			retries++
			if attempt != 0 || delay != 0 || fault.Category != FailureIncomplete {
				t.Errorf("OnRetry = %d/%v/%+v", attempt, delay, fault)
			}
		},
	}
	ch := RecoverStream(t.Context(), policy, func(attempt int) <-chan Event {
		attempts++
		if attempt == 0 {
			return baselineEventStream(Event{Type: EventError, Err: io.EOF})
		}
		return baselineEventStream(Event{Type: EventDelta, Text: "ok"}, Event{Type: EventFinished})
	})
	events := collectBaselineEvents(ch)
	if attempts != 2 || retries != 1 || len(events) != 2 ||
		events[0].Type != EventDelta || events[0].Text != "ok" || events[1].Type != EventFinished {
		t.Fatalf("attempts=%d retries=%d events=%+v", attempts, retries, events)
	}
}

func checkRecoverStreamRetryExhausted(t *testing.T) {
	t.Helper()
	attempts := 0
	policy := StreamRetryPolicy{MaxAttempts: 2, Backoff: func(int) time.Duration { return 0 }}
	ch := RecoverStream(t.Context(), policy, func(int) <-chan Event {
		attempts++
		return baselineEventStream(Event{Type: EventError, Err: io.EOF})
	})
	events := collectBaselineEvents(ch)
	if attempts != 2 || len(events) != 1 || events[0].Type != EventError || !errors.Is(events[0].Err, io.EOF) {
		t.Fatalf("attempts=%d events=%+v", attempts, events)
	}
}

func checkRecoverStreamVisibleThenError(t *testing.T) {
	t.Helper()
	attempts := 0
	ch := RecoverStream(t.Context(), StreamRetryPolicy{MaxAttempts: 3}, func(int) <-chan Event {
		attempts++
		return baselineEventStream(
			Event{Type: EventDelta, Text: "partial"},
			Event{Type: EventError, Err: io.ErrUnexpectedEOF},
		)
	})
	events := collectBaselineEvents(ch)
	if attempts != 1 || len(events) != 2 || events[0].Type != EventDelta ||
		events[1].Type != EventError || !errors.Is(events[1].Err, io.ErrUnexpectedEOF) {
		t.Fatalf("attempts=%d events=%+v", attempts, events)
	}
}

func checkRecoverStreamCancelDuringBackoff(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	attempts := 0
	policy := StreamRetryPolicy{
		MaxAttempts: 3,
		Backoff: func(int) time.Duration {
			cancel()
			return 0
		},
	}
	ch := RecoverStream(ctx, policy, func(int) <-chan Event {
		attempts++
		return baselineEventStream(Event{Type: EventError, Err: io.EOF})
	})
	events := collectBaselineEvents(ch)
	if attempts != 1 || len(events) != 0 {
		t.Fatalf("attempts=%d events=%+v", attempts, events)
	}
}

func TestBaselineOpenAIResponsesPerformComplete(t *testing.T) {
	t.Run("output and tool calls", checkResponsesOutputAndCalls)
	t.Run("decoding error", checkResponsesDecodingError)
	t.Run("provider error", checkResponsesProviderError)
	t.Run("retry rejected temperature", checkResponsesRetryTemperature)
}

func newBaselineResponsesClient(t *testing.T, handler http.HandlerFunc, onUsage func(int)) *OpenAIResponses {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := NewOpenAIResponses(server.URL, "test-key", models.ProviderSetting{}, onUsage)
	client.httpClient = server.Client()
	return client
}

func baselineResponsesRequest() Request {
	thinking := false
	return Request{
		Model:    "gpt-4o",
		Messages: []models.LLMMessage{{Role: "user", Content: "hello"}},
		Thinking: &thinking,
	}
}

func checkResponsesOutputAndCalls(t *testing.T) {
	t.Helper()
	var usage int
	client := newBaselineResponsesClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{
			"status":"completed",
			"output":[
				{"type":"message","content":[{"type":"output_text","text":"Answer"}]},
				{"type":"function_call","name":" tool ","arguments":"null"},
				{"type":"function_call","name":"","arguments":"{}"}
			],
			"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15}
		}`)
	}, func(total int) { usage = total })
	got, err := client.performComplete(t.Context(), baselineResponsesRequest())
	if err != nil {
		t.Fatalf("performComplete error = %v", err)
	}
	if got.text != "Answer" || len(got.toolCalls) != 1 ||
		got.toolCalls[0].FunctionName != "tool" || got.toolCalls[0].Arguments != "{}" ||
		got.toolCalls[0].ID == "" || usage != 15 {
		t.Fatalf("reply = %+v usage=%d", got, usage)
	}
}

func checkResponsesDecodingError(t *testing.T) {
	t.Helper()
	client := newBaselineResponsesClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{bad`)
	}, nil)
	_, err := client.performComplete(t.Context(), baselineResponsesRequest())
	apiErr, ok := errors.AsType[*Error](err)
	if !ok || apiErr.Kind != ErrDecoding {
		t.Fatalf("error = %v, want ErrDecoding", err)
	}
}

func checkResponsesProviderError(t *testing.T) {
	t.Helper()
	client := newBaselineResponsesClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"error":{"code":"rate_limit","message":"too many"}}`)
	}, nil)
	_, err := client.performComplete(t.Context(), baselineResponsesRequest())
	apiErr, ok := errors.AsType[*Error](err)
	if !ok || apiErr.Kind != ErrStream || apiErr.Detail != "too many" {
		t.Fatalf("error = %v, want ErrStream too many", err)
	}
}

func checkResponsesRetryTemperature(t *testing.T) {
	t.Helper()
	var calls atomic.Int32
	client := newBaselineResponsesClient(t, func(w http.ResponseWriter, req *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		if calls.Add(1) == 1 {
			if _, ok := body["temperature"]; !ok {
				t.Errorf("first request missing temperature: %v", body)
			}
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"temperature is not supported"}}`)
			return
		}
		if _, ok := body["temperature"]; ok {
			t.Errorf("retry still contains temperature: %v", body)
		}
		_, _ = io.WriteString(w, `{"status":"completed","output_text":"retried"}`)
	}, nil)
	got, err := client.performComplete(t.Context(), baselineResponsesRequest())
	if err != nil || got.text != "retried" || calls.Load() != 2 {
		t.Fatalf("reply=%+v err=%v calls=%d", got, err, calls.Load())
	}
}
