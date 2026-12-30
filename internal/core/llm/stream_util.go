package llm

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

const (
	sseScannerInitialBuffer = 64 * 1024
	sseScannerMaxToken      = 4 * 1024 * 1024
)

// StreamFailureClass categorizes why a streaming response stopped.
type StreamFailureClass string

const (
	// StreamFailureTransient is an interruption another mirror or retry may fix.
	StreamFailureTransient StreamFailureClass = "transient"
	// StreamFailureTimeout is a deadline or transport timeout.
	StreamFailureTimeout StreamFailureClass = "timeout"
	// StreamFailureCanceled is a caller-initiated cancellation.
	StreamFailureCanceled StreamFailureClass = "canceled"
	// StreamFailureFatal is a request or provider error retrying will not fix.
	StreamFailureFatal StreamFailureClass = "fatal"
)

// StreamRetryPolicy is the shared retry decision for streaming requests.
// MaxAttempts counts the initial attempt; zero means the default of two.
type StreamRetryPolicy struct {
	MaxAttempts int
	// Backoff returns the delay before retrying after a failed 0-based attempt.
	// When nil, StreamBackoffDelay is used.
	Backoff func(attempt int) time.Duration
	// OnRetry is invoked right before opening the next attempt.
	OnRetry func(attempt int, delay time.Duration, fault RequestFault)
}

// DefaultStreamRetryPolicy allows one retry for transient and timeout errors.
var DefaultStreamRetryPolicy = StreamRetryPolicy{MaxAttempts: 2}

// RecoveryStreamRetryPolicy allows the initial attempt plus five backoff
// retries (1s, 2s, 4s, 8s, 15s) matching Android v0.8.405.
var RecoveryStreamRetryPolicy = StreamRetryPolicy{MaxAttempts: 6}

// ShouldRetry reports whether attempt (0-based) may be retried after err.
func (p StreamRetryPolicy) ShouldRetry(attempt int, err error) bool {
	if err == nil {
		return false
	}
	limit := p.MaxAttempts
	if limit <= 0 {
		limit = 2
	}
	if attempt+1 >= limit {
		return false
	}
	switch ClassifyStreamError(err) {
	case StreamFailureTransient, StreamFailureTimeout:
		return true
	default:
		return false
	}
}

// ClassifyStreamError maps a streaming or transport error onto the shared
// transient/timeout/canceled/fatal classes.
func ClassifyStreamError(err error) StreamFailureClass {
	if err == nil {
		return StreamFailureFatal
	}
	if errors.Is(err, context.Canceled) {
		return StreamFailureCanceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return StreamFailureTimeout
	}
	if apiErr, ok := errors.AsType[*Error](err); ok {
		switch apiErr.Kind {
		case ErrCancelled:
			return StreamFailureCanceled
		case ErrTimeout:
			return StreamFailureTimeout
		case ErrHTTP:
			if apiErr.Status == 408 || apiErr.Status == 425 || apiErr.Status == 429 || apiErr.Status >= 500 {
				return StreamFailureTransient
			}
			return StreamFailureFatal
		case ErrStream:
			return StreamFailureTransient
		default:
			return StreamFailureFatal
		}
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) {
		return StreamFailureTransient
	}
	if netErr, ok := errors.AsType[net.Error](err); ok {
		if netErr.Timeout() {
			return StreamFailureTimeout
		}
		return StreamFailureTransient
	}
	return StreamFailureFatal
}

func streamTerminationReason(err error) string {
	switch ClassifyStreamError(err) {
	case StreamFailureTransient:
		return "interrupted"
	case StreamFailureTimeout:
		return "timeout"
	case StreamFailureCanceled:
		return "canceled"
	default:
		return "fatal"
	}
}

// streamErrorEvent builds the terminal EventError for a failed stream while
// retaining whatever visible and thinking text was already accumulated.
func streamErrorEvent(err error, output, reasoning string) Event {
	return Event{
		Type:             EventError,
		Err:              err,
		Text:             output,
		PartialReasoning: reasoning,
		Reason:           streamTerminationReason(err),
		FailureClass:     ClassifyStreamError(err),
	}
}

// sendStreamError delivers a terminal error event. Unlike sendEvent it makes
// a best-effort non-blocking delivery after the request context expired, so a
// timeout can still carry its partial output instead of ending silently.
func sendStreamError(ctx context.Context, events chan<- Event, event Event) bool {
	select {
	case events <- event:
		return true
	default:
	}
	select {
	case events <- event:
		return true
	case <-ctx.Done():
		select {
		case events <- event:
			return true
		default:
			return false
		}
	}
}

// sendEvent delivers one stream event unless the request context is cancelled
// while the consumer is not receiving, which keeps provider goroutines from
// blocking forever on an abandoned channel.
func sendEvent(ctx context.Context, events chan<- Event, event Event) bool {
	select {
	case events <- event:
		return true
	case <-ctx.Done():
		return false
	}
}

// scanSSE reads a data-only SSE body, checks context cancellation between
// lines and stops when onPayload returns false.
func scanSSE(ctx context.Context, body io.Reader, onLine func(string), onPayload func(string) bool) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, sseScannerInitialBuffer), sseScannerMaxToken)
	for scanner.Scan() {
		if ctx.Err() != nil {
			return contextError(ctx)
		}
		line := scanner.Text()
		if onLine != nil {
			onLine(line)
		}
		trimmed := strings.TrimSpace(line)
		payload, ok := strings.CutPrefix(trimmed, "data:")
		if !ok {
			continue
		}
		payload = strings.TrimSpace(payload)
		if payload == "" {
			continue
		}
		if !onPayload(payload) {
			return nil
		}
	}
	if err := scanner.Err(); err != nil {
		if ctx.Err() != nil {
			return contextError(ctx)
		}
		return normalizeError(err)
	}
	return nil
}

func truncateUTF8(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	end := limit
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end]
}
