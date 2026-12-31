package llm

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestStreamBackoffDelay(t *testing.T) {
	want := []time.Duration{
		1 * time.Second,
		2 * time.Second,
		4 * time.Second,
		8 * time.Second,
		15 * time.Second,
		15 * time.Second,
	}
	for i, exp := range want {
		if got := StreamBackoffDelay(i); got != exp {
			t.Fatalf("StreamBackoffDelay(%d) = %v, want %v", i, got, exp)
		}
	}
	if got := StreamBackoffDelay(-1); got != 1*time.Second {
		t.Fatalf("StreamBackoffDelay(-1) = %v, want 1s", got)
	}
}

func TestRecoverStreamRetriesTransientPreDelta(t *testing.T) {
	var attempts []int
	var retried []struct {
		attempt int
		delay   time.Duration
		fault   RequestFault
	}
	policy := StreamRetryPolicy{
		MaxAttempts: RecoveryStreamRetryPolicy.MaxAttempts,
		Backoff:     func(int) time.Duration { return 0 },
		OnRetry: func(attempt int, delay time.Duration, fault RequestFault) {
			retried = append(retried, struct {
				attempt int
				delay   time.Duration
				fault   RequestFault
			}{attempt: attempt, delay: delay, fault: fault})
		},
	}

	var events []Event
	stream := RecoverStream(t.Context(), policy, func(attempt int) <-chan Event {
		attempts = append(attempts, attempt)
		ch := make(chan Event, 2)
		if attempt < 2 {
			ch <- Event{Type: EventError, Err: &Error{Kind: ErrStream, Detail: "transient drop"}}
		} else {
			ch <- Event{Type: EventDelta, Text: "ok"}
			ch <- Event{Type: EventFinished}
		}
		close(ch)
		return ch
	})
	for ev := range stream {
		events = append(events, ev)
	}

	if len(attempts) != 3 {
		t.Fatalf("attempts = %v, want [0 1 2]", attempts)
	}
	if len(retried) != 2 {
		t.Fatalf("retried len = %d, want 2", len(retried))
	}
	if retried[0].fault.Category != FailureIncomplete || !retried[0].fault.Retryable {
		t.Fatalf("unexpected fault in OnRetry: %+v", retried[0].fault)
	}
	if len(events) != 2 || events[0].Type != EventDelta || events[0].Text != "ok" || events[1].Type != EventFinished {
		t.Fatalf("unexpected events: %+v", events)
	}
}

func TestRecoverStreamStopsOnFatalError(t *testing.T) {
	fatalCases := []struct {
		name string
		err  error
	}{
		{"http 401", &Error{Kind: ErrHTTP, Status: 401, Body: "unauthorized"}},
		{"context limit", &Error{Kind: ErrHTTP, Status: 413, Body: "too large"}},
	}

	for _, tc := range fatalCases {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			policy := StreamRetryPolicy{
				MaxAttempts: 6,
				Backoff:     func(int) time.Duration { return 0 },
			}
			var events []Event
			for ev := range RecoverStream(t.Context(), policy, func(int) <-chan Event {
				calls++
				ch := make(chan Event, 1)
				ch <- Event{Type: EventError, Err: tc.err}
				close(ch)
				return ch
			}) {
				events = append(events, ev)
			}
			if calls != 1 {
				t.Fatalf("calls = %d, want 1", calls)
			}
			if len(events) != 1 || events[0].Type != EventError || !errors.Is(events[0].Err, tc.err) {
				t.Fatalf("unexpected events: %+v", events)
			}
		})
	}
}

func TestRecoverStreamCancelsDuringBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		calls := 0
		onRetryCalled := false
		policy := StreamRetryPolicy{
			MaxAttempts: 6,
			Backoff:     func(int) time.Duration { return 5 * time.Second },
			OnRetry: func(int, time.Duration, RequestFault) {
				onRetryCalled = true
			},
		}

		done := make(chan struct{})
		var events []Event
		go func() {
			defer close(done)
			for ev := range RecoverStream(ctx, policy, func(int) <-chan Event {
				calls++
				ch := make(chan Event, 1)
				ch <- Event{Type: EventError, Err: &Error{Kind: ErrStream, Detail: "blip"}}
				close(ch)
				return ch
			}) {
				events = append(events, ev)
			}
		}()

		synctest.Wait()
		if !onRetryCalled {
			t.Fatal("OnRetry must be called before backoff wait begins")
		}
		cancel()
		synctest.Wait()

		<-done
		if calls != 1 {
			t.Fatalf("calls = %d, want 1", calls)
		}
		if len(events) != 0 {
			t.Fatalf("expected no events after cancel during backoff, got %+v", events)
		}
	})
}

func TestRecoverStreamCallsOnRetryBeforeBackoff(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	retryNotified := make(chan struct{})
	policy := StreamRetryPolicy{
		MaxAttempts: 6,
		Backoff:     func(int) time.Duration { return 10 * time.Second },
		OnRetry: func(attempt int, delay time.Duration, fault RequestFault) {
			if attempt == 0 && delay == 10*time.Second && fault.Category == FailureIncomplete {
				close(retryNotified)
			}
			cancel()
		},
	}

	stream := RecoverStream(ctx, policy, func(int) <-chan Event {
		ch := make(chan Event, 1)
		ch <- Event{Type: EventError, Err: &Error{Kind: ErrStream, Detail: "transient"}}
		close(ch)
		return ch
	})

	select {
	case <-retryNotified:
	case <-time.After(1 * time.Second):
		t.Fatal("OnRetry was not called before backoff sleep")
	}
	for range stream {
	}
}

func TestRecoverStreamDoesNotDuplicateAfterVisibleDelta(t *testing.T) {
	calls := 0
	policy := StreamRetryPolicy{
		MaxAttempts: 6,
		Backoff:     func(int) time.Duration { return 0 },
	}
	var events []Event
	for ev := range RecoverStream(t.Context(), policy, func(int) <-chan Event {
		calls++
		ch := make(chan Event, 2)
		ch <- Event{Type: EventDelta, Text: "partial"}
		ch <- Event{Type: EventError, Err: &Error{Kind: ErrStream, Detail: "drop mid-stream"}, Text: "partial"}
		close(ch)
		return ch
	}) {
		events = append(events, ev)
	}

	if calls != 1 {
		t.Fatalf("calls = %d, want 1 (must not retry after EventDelta)", calls)
	}
	if len(events) != 2 || events[0].Type != EventDelta || events[1].Type != EventError {
		t.Fatalf("unexpected events: %+v", events)
	}
}
