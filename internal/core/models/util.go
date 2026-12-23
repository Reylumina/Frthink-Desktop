// Package models holds the value types shared by the desktop port.
//
// Field names and JSON tags follow the Android v0.8.236 wire format and the
// desktop local storage format so project directories and JSON archives stay
// portable between the two apps.
package models

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Date is a JSON date in the shared wire format 2006-01-02T15:04:05Z, without
// fractional seconds. Keeping the exact shape keeps desktop local files and
// Android backups compatible; the reader still accepts a fractional timestamp
// written by an older build.
type Date struct {
	time.Time
}

// Now returns the current time as a Date.
func Now() Date { return Date{Time: time.Now()} }

// DateFromMillis converts epoch milliseconds to a Date.
func DateFromMillis(ms int64) Date {
	return Date{Time: time.UnixMilli(ms)}
}

// Millis returns the epoch milliseconds of the date.
func (d Date) Millis() int64 { return d.UnixMilli() }

// IsZero reports whether the date is unset.
func (d Date) IsZero() bool { return d.Time.IsZero() }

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
	for _, layout := range []string{
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02T15:04:05.999999999Z07:00",
		"2006-01-02T15:04:05Z",
	} {
		if t, err := time.Parse(layout, raw); err == nil {
			d.Time = t
			return nil
		}
	}
	return fmt.Errorf("invalid date %q", raw)
}

// NewID returns a random UUID v4 string.
func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	var out [36]byte
	hex.Encode(out[0:8], b[0:4])
	out[8] = '-'
	hex.Encode(out[9:13], b[4:6])
	out[13] = '-'
	hex.Encode(out[14:18], b[6:8])
	out[18] = '-'
	hex.Encode(out[19:23], b[8:10])
	out[23] = '-'
	hex.Encode(out[24:36], b[10:16])
	return string(out[:])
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
