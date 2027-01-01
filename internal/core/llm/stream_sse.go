package llm

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

const (
	sseReaderBufferBytes    = 64 * 1024
	defaultSSEMaxEventSize  = 4 << 20
	defaultSSEMaxStreamSize = 64 << 20
	sseLineFramingSlack     = len("data:") + 1 + len("\r\n")
)

var (
	errInvalidSSEUTF8   = errors.New("invalid UTF-8 in SSE line")
	errTruncatedSSELine = errors.New("truncated SSE line ending")
)

// SSEEvent is one data-only Server-Sent Event dispatched by an empty line or
// by EOF. Done is true only when Data is exactly "[DONE]".
type SSEEvent struct {
	Data string
	Done bool
}

type sseDecoderState uint8

const (
	sseDecoderOpen sseDecoderState = iota
	sseDecoderDrained
	sseDecoderDone
)

// SSEDecoder incrementally decodes a text/event-stream body. It owns all
// framing state: only data: fields are collected, multiple data lines join
// with a newline, blank lines dispatch, and EOF flushes the final event.
type SSEDecoder struct {
	reader        *bufio.Reader
	maxEventBytes int
	maxTotalBytes int

	totalBytes int
	eventData  []byte
	hasData    bool
	state      sseDecoderState
}

// NewSSEDecoder creates a decoder with production size limits.
func NewSSEDecoder(reader io.Reader) *SSEDecoder {
	return NewSSEDecoderWithLimits(reader, defaultSSEMaxEventSize, defaultSSEMaxStreamSize)
}

// NewSSEDecoderWithLimits creates a decoder with explicit event and total
// stream byte ceilings. Non-positive limits fall back to production defaults.
func NewSSEDecoderWithLimits(reader io.Reader, maxEventBytes, maxTotalBytes int) *SSEDecoder {
	if maxEventBytes <= 0 {
		maxEventBytes = defaultSSEMaxEventSize
	}
	if maxTotalBytes <= 0 {
		maxTotalBytes = defaultSSEMaxStreamSize
	}
	return &SSEDecoder{
		reader:        bufio.NewReaderSize(reader, sseReaderBufferBytes),
		maxEventBytes: maxEventBytes,
		maxTotalBytes: maxTotalBytes,
		eventData:     make([]byte, 0, min(maxEventBytes, sseReaderBufferBytes)),
	}
}

// Decode calls yield for each dispatched event until yield returns false,
// "[DONE]" is dispatched, or the stream ends. io.EOF at the end of a healthy
// stream is returned as nil.
func (d *SSEDecoder) Decode(ctx context.Context, yield func(SSEEvent) bool) error {
	for {
		event, err := d.Next(ctx)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if !yield(event) || event.Done {
			return nil
		}
	}
}

// Next returns the next dispatched event. A clean end of stream returns
// io.EOF after any residual event has been flushed.
func (d *SSEDecoder) Next(ctx context.Context) (SSEEvent, error) {
	if err := sseContextErr(ctx); err != nil {
		return SSEEvent{}, err
	}
	if d.state != sseDecoderOpen {
		return SSEEvent{}, io.EOF
	}
	for {
		event, done, err := d.next(ctx)
		if done || err != nil {
			return event, err
		}
	}
}

func (d *SSEDecoder) next(ctx context.Context) (SSEEvent, bool, error) {
	line, atEOF, err := d.readLine()
	if err != nil {
		if ctx.Err() != nil {
			return SSEEvent{}, true, contextError(ctx)
		}
		return SSEEvent{}, true, err
	}
	if line == nil && atEOF {
		event, err := d.flushEOF()
		return event, true, err
	}
	event, ready, err := d.acceptLine(line)
	if err != nil {
		return SSEEvent{}, true, err
	}
	if ready {
		return event, true, nil
	}
	if atEOF {
		event, err := d.flushEOF()
		return event, true, err
	}
	if err := sseContextErr(ctx); err != nil {
		return SSEEvent{}, true, err
	}
	return SSEEvent{}, false, nil
}

// readLine reads one LF or CRLF terminated line without buffering past the
// configured limits. atEOF is true when the returned bytes have no newline.
func (d *SSEDecoder) readLine() ([]byte, bool, error) {
	var line []byte
	lineLimit := max(d.maxEventBytes+sseLineFramingSlack, sseReaderBufferBytes)
	for {
		fragment, err := d.reader.ReadSlice('\n')
		if len(fragment) > 0 {
			d.totalBytes += len(fragment)
			if d.totalBytes > d.maxTotalBytes {
				return nil, false, sseLimitError("SSE 流总缓冲", d.maxTotalBytes)
			}
			if len(line)+len(fragment) > lineLimit {
				return nil, false, sseLimitError("SSE 单行", lineLimit)
			}
			line = append(line, fragment...)
		}
		switch {
		case err == nil:
			line = bytes.TrimSuffix(line, []byte("\n"))
			line = bytes.TrimSuffix(line, []byte("\r"))
			return line, false, nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			return finishEOFLine(line)
		default:
			return nil, false, normalizeError(err)
		}
	}
}

func finishEOFLine(line []byte) ([]byte, bool, error) {
	if len(line) == 0 {
		return nil, true, nil
	}
	if line[len(line)-1] == '\r' {
		return nil, false, &Error{
			Kind:   ErrDecoding,
			Detail: "SSE 行尾 CRLF 被截断",
			Err:    errTruncatedSSELine,
		}
	}
	return line, true, nil
}

func (d *SSEDecoder) acceptLine(line []byte) (SSEEvent, bool, error) {
	if !utf8.Valid(line) {
		return SSEEvent{}, false, &Error{
			Kind:   ErrDecoding,
			Detail: "SSE 行包含无效 UTF-8",
			Err:    errInvalidSSEUTF8,
		}
	}
	if len(line) == 0 {
		if !d.hasData {
			return SSEEvent{}, false, nil
		}
		return d.dispatch(), true, nil
	}
	payload, ok := bytes.CutPrefix(line, []byte("data:"))
	if !ok {
		return SSEEvent{}, false, nil
	}
	if len(payload) > 0 && payload[0] == ' ' {
		payload = payload[1:]
	}
	if err := d.appendData(payload); err != nil {
		return SSEEvent{}, false, err
	}
	return SSEEvent{}, false, nil
}

func (d *SSEDecoder) appendData(payload []byte) error {
	extra := len(payload)
	if d.hasData {
		extra++
	}
	if len(d.eventData)+extra > d.maxEventBytes {
		return sseLimitError("SSE 单事件", d.maxEventBytes)
	}
	if d.hasData {
		d.eventData = append(d.eventData, '\n')
	}
	d.eventData = append(d.eventData, payload...)
	d.hasData = true
	return nil
}

func (d *SSEDecoder) flushEOF() (SSEEvent, error) {
	if !d.hasData {
		d.state = sseDecoderDrained
		return SSEEvent{}, io.EOF
	}
	return d.dispatch(), nil
}

func (d *SSEDecoder) dispatch() SSEEvent {
	data := string(d.eventData)
	done := data == "[DONE]"
	if done {
		d.state = sseDecoderDone
	}
	d.eventData = d.eventData[:0]
	d.hasData = false
	return SSEEvent{Data: data, Done: done}
}

func sseContextErr(ctx context.Context) error {
	if ctx.Err() != nil {
		return contextError(ctx)
	}
	return nil
}

func sseLimitError(scope string, limit int) *Error {
	return &Error{
		Kind:   ErrStream,
		Detail: fmt.Sprintf("%s超过 %d 字节上限", scope, limit),
	}
}
