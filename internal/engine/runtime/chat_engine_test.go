package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"frthink/internal/core/models"
)

func TestChatMessageOperations(t *testing.T) {
	payload := &models.ProjectPayload{}

	assistantID, historyLen := PrepareSend(payload, "你好")
	if historyLen != 1 || len(payload.Messages) != 2 {
		t.Fatalf("PrepareSend got historyLen=%d, len=%d", historyLen, len(payload.Messages))
	}
	payload.Messages[1].SetContent("第一版")

	idx, ok := PrepareRegenerate(payload, assistantID)
	if !ok || idx != 1 || len(payload.Messages[1].Variants) != 2 {
		t.Fatalf("PrepareRegenerate got idx=%d ok=%v variants=%d", idx, ok, len(payload.Messages[1].Variants))
	}
	payload.Messages[1].Variants[1] = "第二版"

	if !SelectVariant(payload, assistantID, -1) || payload.Messages[1].SelectedVariant != 0 {
		t.Fatalf("SelectVariant failed: selected=%d", payload.Messages[1].SelectedVariant)
	}
	if !SelectVariant(payload, assistantID, 1) || payload.Messages[1].SelectedVariant != 1 {
		t.Fatalf("SelectVariant wrap failed: selected=%d", payload.Messages[1].SelectedVariant)
	}

	MarkMessageInterrupted(payload, assistantID)
	MarkMessageInterrupted(payload, assistantID)
	if !IsMessageInterrupted(payload, assistantID) || len(payload.InterruptedMessageIDs) != 1 {
		t.Fatalf("MarkMessageInterrupted got %#v", payload.InterruptedMessageIDs)
	}
	ClearMessageInterrupted(payload, assistantID)
	if IsMessageInterrupted(payload, assistantID) {
		t.Fatalf("expected interrupted marker cleared")
	}

	if !KeepOnlySelectedVariant(payload, assistantID) {
		t.Fatal("KeepOnlySelectedVariant returned false")
	}
	if got := payload.Messages[1].Content(); got != "第二版" || len(payload.Messages[1].Variants) != 1 {
		t.Fatalf("KeepOnlySelectedVariant got variants=%#v", payload.Messages[1].Variants)
	}

	removed, at := WithdrawFrom(payload, assistantID)
	if len(removed) != 1 || at != 1 || len(payload.Messages) != 1 {
		t.Fatalf("WithdrawFrom got removed=%d at=%d remaining=%d", len(removed), at, len(payload.Messages))
	}
	RestoreMessages(payload, removed, at)
	if len(payload.Messages) != 2 || payload.Messages[1].ID != assistantID {
		t.Fatalf("RestoreMessages failed: %#v", payload.Messages)
	}

	deletedMsg, changed := DeleteSelectedVariant(payload, assistantID)
	if !deletedMsg || !changed || len(payload.Messages) != 1 {
		t.Fatalf("DeleteSelectedVariant last variant got deleted=%v changed=%v len=%d", deletedMsg, changed, len(payload.Messages))
	}
	if len(payload.DeletedChatMessageIDs) != 1 || payload.DeletedChatMessageIDs[0] != assistantID {
		t.Fatalf("DeletedChatMessageIDs = %#v", payload.DeletedChatMessageIDs)
	}

	if !ClearConversation(payload) || len(payload.Messages) != 0 {
		t.Fatalf("ClearConversation failed: len=%d", len(payload.Messages))
	}
	if ClearConversation(payload) {
		t.Fatal("ClearConversation on empty payload should return false")
	}
}

func TestDropEmptyAssistantVariantAndReceipts(t *testing.T) {
	payload := &models.ProjectPayload{
		Messages: []models.ChatMessage{{
			ID:                "a1",
			Role:              models.RoleAssistant,
			Variants:          []string{"保留", "   "},
			VariantReasonings: []string{"思", "空"},
			SelectedVariant:   9,
		}},
	}
	if !DropEmptyAssistantVariant(payload, "a1") {
		t.Fatal("expected empty variant to be dropped")
	}
	if len(payload.Messages) != 1 || payload.Messages[0].Content() != "保留" || payload.Messages[0].SelectedVariant != 0 {
		t.Fatalf("unexpected message after drop: %#v", payload.Messages[0])
	}

	boundary := 10
	payload.SceneBoundaryOffset = &boundary
	receipt := RecordBodyAppendReceipt(payload, 2, "abc")
	if *payload.SceneBoundaryOffset != 13 || len(payload.BodyAppendReceipts) != 1 {
		t.Fatalf("RecordBodyAppendReceipt got boundary=%d receipts=%d", *payload.SceneBoundaryOffset, len(payload.BodyAppendReceipts))
	}
	UndoBodyAppendReceipt(payload, &receipt)
	if *payload.SceneBoundaryOffset != 10 || len(payload.BodyAppendReceipts) != 0 || payload.LastBodyAppendRedo == nil {
		t.Fatalf("UndoBodyAppendReceipt failed: boundary=%d receipts=%d", *payload.SceneBoundaryOffset, len(payload.BodyAppendReceipts))
	}
	RedoBodyAppendReceipt(payload, &receipt)
	if *payload.SceneBoundaryOffset != 13 || len(payload.BodyAppendReceipts) != 1 || payload.LastBodyAppendUndo == nil {
		t.Fatalf("RedoBodyAppendReceipt failed: boundary=%d receipts=%d", *payload.SceneBoundaryOffset, len(payload.BodyAppendReceipts))
	}
}

func TestTruncatedFinish(t *testing.T) {
	for _, reason := range []string{"length", "MAX_TOKENS", " max_output_tokens ", "max_tokens_reached"} {
		if !TruncatedFinish(reason) {
			t.Fatalf("expected TruncatedFinish(%q) = true", reason)
		}
	}
	for _, reason := range []string{"", "stop", "end_turn"} {
		if TruncatedFinish(reason) {
			t.Fatalf("expected TruncatedFinish(%q) = false", reason)
		}
	}
}

func testProviderForServer(url string) models.ProviderSetting {
	p := models.NewProviderSetting(models.ProviderOpenAICompatible)
	p.BaseURL = url
	p.Model = "gpt-test"
	p.Stream = true
	return p
}

func TestRunGenerationStreamingWithRetry(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n == 1 {
			http.Error(w, "temporary failure", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		chunks := []string{
			`data: {"choices":[{"delta":{"reasoning_content":"想一下"}}]}`,
			`data: {"choices":[{"delta":{"content":"你好"}}]}`,
			`data: {"choices":[{"delta":{"content":"世界"},"finish_reason":"length"}]}`,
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

	ai := NewProviderRuntime(nil)
	var text, reasoning strings.Builder
	var finishReason string
	var gotErr error

	RunGeneration(t.Context(), ai, GenerationJob{
		TaskRef:      "m1",
		OutputBudget: 128,
		RetryPolicy:  StreamPolicy{MaxAttempts: 2},
		Params: ChatParams{
			Provider: testProviderForServer(srv.URL),
			APIKey:   "test-key",
			Model:    "gpt-test",
			Messages: []models.LLMMessage{models.UserMessage("hi")},
			Stream:   true,
		},
	}, GenerationCallbacks{
		OnDelta:     func(s string) { text.WriteString(s) },
		OnReasoning: func(s string) { reasoning.WriteString(s) },
		OnFinished:  func(_ UsageDetail, reason string) { finishReason = reason },
		OnError:     func(err error) { gotErr = err },
	})

	if gotErr != nil {
		t.Fatalf("unexpected error: %v", gotErr)
	}
	if attempts.Load() != 2 {
		t.Fatalf("attempts = %d, want 2", attempts.Load())
	}
	if reasoning.String() != "想一下" || text.String() != "你好世界" {
		t.Fatalf("got reasoning=%q text=%q", reasoning.String(), text.String())
	}
	if !TruncatedFinish(finishReason) {
		t.Fatalf("finishReason = %q, want truncated", finishReason)
	}
}

func TestRunGenerationNonStreamingAndCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"role": "assistant", "content": "完成回复"}},
			},
		})
	}))
	defer srv.Close()

	ai := NewProviderRuntime(nil)
	var text string
	var finished bool
	RunGeneration(t.Context(), ai, GenerationJob{
		Params: ChatParams{
			Provider: testProviderForServer(srv.URL),
			APIKey:   "test-key",
			Model:    "gpt-test",
			Messages: []models.LLMMessage{models.UserMessage("hi")},
			Stream:   false,
		},
	}, GenerationCallbacks{
		OnDelta:    func(s string) { text += s },
		OnFinished: func(UsageDetail, string) { finished = true },
	})
	if !finished || text != "完成回复" {
		t.Fatalf("got finished=%v text=%q", finished, text)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var cancelErr error
	RunGeneration(ctx, ai, GenerationJob{
		Params: ChatParams{
			Provider: testProviderForServer(srv.URL),
			APIKey:   "test-key",
			Model:    "gpt-test",
			Messages: []models.LLMMessage{models.UserMessage("hi")},
			Stream:   true,
		},
	}, GenerationCallbacks{
		OnError: func(err error) { cancelErr = err },
	})
	if cancelErr == nil {
		t.Fatal("expected error for canceled context")
	}

	diagOK := BuildChatCompleteDiagnostic("m1", 256, ChatDiagnosticStats{
		ElapsedMs: 120, InputTokens: 50, OutputTokens: 30, VisibleChunks: 4, ReasoningChunks: 2,
	})
	if diagOK.Result != "ok" || diagOK.ResponseChunks != 6 || diagOK.OutputBudget != 256 {
		t.Fatalf("unexpected complete diagnostic: %#v", diagOK)
	}
	diagErr := BuildChatErrorDiagnostic("m1", errors.New("boom"), ChatDiagnosticStats{VisibleChunks: 1})
	if diagErr.Result != "error" || diagErr.Failure != "boom" || diagErr.ResponseChunks != 1 {
		t.Fatalf("unexpected error diagnostic: %#v", diagErr)
	}
}

func TestBuildChatDiagnosticsAndFaults(t *testing.T) {
	diagOK := BuildChatCompleteDiagnostic("m1", 256, ChatDiagnosticStats{
		ElapsedMs:       120,
		InputTokens:     50,
		OutputTokens:    30,
		VisibleChunks:   4,
		ReasoningChunks: 2,
		RetryCount:      2,
		FinishReason:    "length",
	})
	if diagOK.TaskState != "completed" || diagOK.Finish != "length" || diagOK.RetryCount != 2 {
		t.Fatalf("unexpected complete diagnostic: %#v", diagOK)
	}

	diagErr := BuildChatErrorDiagnostic("m1", errors.New("connection reset by peer"), ChatDiagnosticStats{
		VisibleChunks: 1,
		RetryCount:    3,
	})
	if diagErr.TaskState != "failed" || diagErr.RetryCount != 3 || diagErr.FailureCategory == "" || diagErr.TransportDetail == "" {
		t.Fatalf("unexpected error diagnostic: %#v", diagErr)
	}

	if got := FormatCauseChain(errors.New("boom")); got != "boom" {
		t.Fatalf("FormatCauseChain = %q, want %q", got, "boom")
	}
}

func TestRunGenerationOnRetryWithZeroBackoff(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			http.Error(w, "temporary", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"recovered\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
	}))
	defer srv.Close()

	ai := NewProviderRuntime(nil)
	var retries int
	var gotText string
	var gotErr error
	RunGeneration(t.Context(), ai, GenerationJob{
		TaskRef: "m1",
		RetryPolicy: StreamPolicy{
			MaxAttempts: 3,
			Backoff:     func(int) time.Duration { return 0 },
		},
		Params: ChatParams{
			Provider: testProviderForServer(srv.URL),
			APIKey:   "test-key",
			Model:    "gpt-test",
			Messages: []models.LLMMessage{models.UserMessage("hi")},
			Stream:   true,
		},
	}, GenerationCallbacks{
		OnDelta: func(s string) { gotText += s },
		OnRetry: func(attempt int, maxAttempts int, _ time.Duration, _ RequestFault) {
			retries++
		},
		OnError: func(err error) { gotErr = err },
	})
	if gotErr != nil {
		t.Fatalf("unexpected error: %v", gotErr)
	}
	if retries != 1 || gotText != "recovered" {
		t.Fatalf("retries=%d gotText=%q", retries, gotText)
	}
}

func TestRunGenerationNoRetryAfterVisibleDelta(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\ndata: {\"error\":{\"message\":\"mid-stream drop\"}}\n\n"))
	}))
	defer srv.Close()

	ai := NewProviderRuntime(nil)
	var retries int
	var gotText string
	var gotErr error
	RunGeneration(t.Context(), ai, GenerationJob{
		TaskRef: "m1",
		RetryPolicy: StreamPolicy{
			MaxAttempts: 3,
			Backoff:     func(int) time.Duration { return 0 },
		},
		Params: ChatParams{
			Provider: testProviderForServer(srv.URL),
			APIKey:   "test-key",
			Model:    "gpt-test",
			Messages: []models.LLMMessage{models.UserMessage("hi")},
			Stream:   true,
		},
	}, GenerationCallbacks{
		OnDelta: func(s string) { gotText += s },
		OnRetry: func(int, int, time.Duration, RequestFault) { retries++ },
		OnError: func(err error) { gotErr = err },
	})
	if gotErr == nil {
		t.Fatal("expected mid-stream error")
	}
	if gotText != "partial" || retries != 0 || attempts.Load() != 1 {
		t.Fatalf("gotText=%q retries=%d attempts=%d", gotText, retries, attempts.Load())
	}
}
