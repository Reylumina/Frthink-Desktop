package llm

import (
	"context"
	"time"
)

// StreamBackoffDelays is the Android v0.8.405 stream retry backoff ladder.
var StreamBackoffDelays = []time.Duration{
	1 * time.Second,
	2 * time.Second,
	4 * time.Second,
	8 * time.Second,
	15 * time.Second,
}

// StreamBackoffDelay returns the retry delay for a 0-based attempt index,
// clamping to the bounds of StreamBackoffDelays.
func StreamBackoffDelay(attempt int) time.Duration {
	if attempt <= 0 {
		return StreamBackoffDelays[0]
	}
	if attempt >= len(StreamBackoffDelays) {
		return StreamBackoffDelays[len(StreamBackoffDelays)-1]
	}
	return StreamBackoffDelays[attempt]
}

func (p StreamRetryPolicy) backoffDelay(attempt int) time.Duration {
	if p.Backoff != nil {
		return p.Backoff(attempt)
	}
	return StreamBackoffDelay(attempt)
}

// RecoverStream consumes events from open(attempt) and retries with backoff
// when an attempt fails before any visible EventDelta or EventToolCalls is
// emitted. Once visible output has been forwarded, failures are delivered
// directly so the caller can decide how to handle partial text without silent
// duplication.
func RecoverStream(ctx context.Context, policy StreamRetryPolicy, open func(attempt int) <-chan Event) <-chan Event {
	out := make(chan Event)
	go runRecoverStream(ctx, policy, open, out)
	return out
}

func runRecoverStream(ctx context.Context, policy StreamRetryPolicy, open func(attempt int) <-chan Event, out chan<- Event) {
	defer close(out)
	if open == nil {
		return
	}
	emittedVisible := false
	for attempt := 0; ; attempt++ {
		src := open(attempt)
		if src == nil {
			return
		}
		retryEvent, retry, done := forwardAttempt(ctx, src, out, &emittedVisible)
		if done || !retry || !policy.ShouldRetry(attempt, retryEvent.Err) || ctx.Err() != nil {
			if retry {
				sendStreamError(ctx, out, retryEvent)
			}
			return
		}
		delay := policy.backoffDelay(attempt)
		if policy.OnRetry != nil {
			policy.OnRetry(attempt, delay, ClassifyFault(retryEvent.Err))
		}
		if !waitBackoff(ctx, delay) {
			return
		}
	}
}

func forwardAttempt(ctx context.Context, src <-chan Event, out chan<- Event, emittedVisible *bool) (Event, bool, bool) {
	for ev := range src {
		switch ev.Type {
		case EventDelta, EventToolCalls:
			*emittedVisible = true
			if !sendEvent(ctx, out, ev) {
				return Event{}, false, true
			}
		case EventError:
			if *emittedVisible {
				sendStreamError(ctx, out, ev)
				return Event{}, false, true
			}
			return ev, true, false
		case EventFinished:
			sendEvent(ctx, out, ev)
			return Event{}, false, true
		default:
			if !sendEvent(ctx, out, ev) {
				return Event{}, false, true
			}
		}
	}
	return Event{}, false, true
}

func waitBackoff(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
