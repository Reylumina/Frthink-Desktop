package app

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/engine/runtime"
	"frthink/internal/engine/workspace"
)

func TestSessionStreamRecoveryAndFaultLifecycle(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	a := New(workspace.New(st))
	defer a.Close()
	s := NewSession(models.Project{ID: "p1"}, models.ProjectPayload{
		Messages: []models.ChatMessage{
			{ID: "m1", Role: models.RoleAssistant, Variants: []string{""}},
		},
	}, "", nil)
	s.Streaming = true
	s.StreamingMessageID = "m1"
	s.StreamRetryNotice = "连接中断，正在恢复（1/5） · 等待 1s"

	// First visible delta clears recovery notice and stale fault state.
	s.StreamError = "stale error"
	s.StreamFaultCategory = "network"
	s.StreamFaultSummary = "stale"
	s.StreamFaultCauseChain = "stale -> eof"

	var batch streamDeltaBatch
	batch.add(streamDeltaContent, "hello")
	batch.apply(s, a, "m1")
	if s.StreamRetryNotice != "" {
		t.Fatalf("StreamRetryNotice after delta = %q, want empty", s.StreamRetryNotice)
	}
	if hasStreamFault(s) {
		t.Fatalf("expected fault fields cleared on first delta, got err=%q cat=%q", s.StreamError, s.StreamFaultCategory)
	}

	// failStream populates structured fault fields and clears recovery notice.
	s.StreamRetryNotice = "连接中断，正在恢复（2/5） · 等待 2s"
	root := errors.New("connection reset by peer")
	wrapped := fmt.Errorf("read stream: %w", root)
	s.failStream(a, "m1", wrapped)

	if s.StreamRetryNotice != "" {
		t.Fatalf("StreamRetryNotice after failStream = %q, want empty", s.StreamRetryNotice)
	}
	if s.StreamFaultCategory == "" {
		t.Fatalf("StreamFaultCategory should be populated on failStream")
	}
	if s.StreamFaultSummary == "" {
		t.Fatalf("StreamFaultSummary should be populated on failStream")
	}
	if s.StreamFaultCauseChain == "" {
		t.Fatalf("StreamFaultCauseChain should be populated on failStream")
	}
	if s.StreamError == "" {
		t.Fatalf("StreamError should be populated on failStream")
	}

	// clearStreamFault resets all fault fields cleanly.
	clearStreamFault(s)
	if hasStreamFault(s) {
		t.Fatalf("expected no fault after clearStreamFault")
	}

	// finishStream clears any lingering recovery notice.
	s.Streaming = true
	s.StreamingMessageID = "m1"
	s.StreamRetryNotice = "连接中断，正在恢复（3/5）"
	s.Payload.Messages = []models.ChatMessage{
		{ID: "m1", Role: models.RoleAssistant, Variants: []string{"done"}},
	}
	s.finishStream(a, "m1", "test-model")
	if s.StreamRetryNotice != "" {
		t.Fatalf("StreamRetryNotice after finishStream = %q, want empty", s.StreamRetryNotice)
	}

	if got := runtime.FormatRetryDelay(500 * time.Millisecond); got != "500ms" {
		t.Fatalf("FormatRetryDelay(500ms) = %q, want 500ms", got)
	}
	if got := runtime.FormatRetryDelay(1500 * time.Millisecond); got != "1.5s" {
		t.Fatalf("FormatRetryDelay(1.5s) = %q, want 1.5s", got)
	}
}
