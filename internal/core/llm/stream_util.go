package llm

import (
	"bufio"
	"context"
	"io"
	"strings"
	"unicode/utf8"
)

const (
	sseScannerInitialBuffer = 64 * 1024
	sseScannerMaxToken      = 4 * 1024 * 1024
)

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
