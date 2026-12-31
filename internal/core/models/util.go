// Package models holds the value types shared by the desktop port.
//
// Field names and JSON tags follow the Android v0.8.405 wire format and the
// desktop local storage format so project directories and JSON archives stay
// portable between the two apps.
package models

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"uuid"
)

// Date is a JSON date in the shared wire format 2006-01-02T15:04:05Z, without
// fractional seconds. Keeping the exact shape keeps desktop local files and
// Android backups compatible; the reader still accepts a fractional timestamp
// written by an older build.
type Date struct {
	time.Time
}

// Now returns the current time as a Date.
func Now() Date {
	return Date{Time: time.Now()}
}

// DateFromMillis converts epoch milliseconds to a Date.
func DateFromMillis(ms int64) Date {
	return Date{Time: time.UnixMilli(ms)}
}

// Millis returns the epoch milliseconds of the date.
func (d Date) Millis() int64 {
	return d.UnixMilli()
}

// IsZero reports whether the date is unset.
func (d Date) IsZero() bool {
	return d.Time.IsZero()
}

// MarshalJSON writes an ISO 8601 timestamp without fractional seconds.
func (d Date) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.Time.UTC().Format("2006-01-02T15:04:05Z"))
}

// UnmarshalJSON accepts RFC 3339 with or without fractional seconds, and JSON null.
func (d *Date) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		d.Time = time.Time{}
		return nil
	}
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return fmt.Errorf("invalid date %q", raw)
	}
	d.Time = parsed
	return nil
}

// NewID returns a random UUID v4 string.
func NewID() string {
	return uuid.NewV4().String()
}

// SingleLine collapses newlines into the Chinese semicolon, as P11 requires
// for character fields that must stay on one line.
func SingleLine(text string) string {
	if !strings.ContainsAny(text, "\r\n") {
		return text
	}
	parts := strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' })
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return strings.Join(out, "；")
}
