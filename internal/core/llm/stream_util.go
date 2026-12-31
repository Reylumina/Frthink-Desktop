package llm

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"frthink/internal/core/models"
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

// FinishKind classifies a normalized finish reason.
type FinishKind uint8

// The normalized finish kinds.
const (
	FinishKindOther FinishKind = iota
	FinishKindStop
	FinishKindLength
	FinishKindError
)

// FinishReason is a provider finish reason normalized once at the boundary.
// Unknown provider tokens keep their normalized text instead of collapsing
// into a generic bucket.
type FinishReason struct {
	kind   FinishKind
	reason string
}

func normalizeFinishReason(raw string) FinishReason {
	reason := strings.ToLower(strings.TrimSpace(raw))
	kind := FinishKindOther
	switch reason {
	case "max_tokens", "max_output_tokens", "max_completion_tokens",
		"length", "truncated", "response.incomplete", "incomplete":
		reason, kind = "length", FinishKindLength
	case "end_turn", "stop_sequence", "completed", "message_stop",
		"response.completed", "stop":
		reason, kind = "stop", FinishKindStop
	case "response.failed", "failed", "error":
		reason, kind = "error", FinishKindError
	}
	return FinishReason{kind: kind, reason: reason}
}

// String returns the outward finish reason; unknown values keep their text.
func (r FinishReason) String() string {
	return r.reason
}

// Kind returns the normalized finish classification.
func (r FinishReason) Kind() FinishKind {
	return r.kind
}

// Truncated reports whether the provider stopped at a length ceiling.
func (r FinishReason) Truncated() bool {
	return r.kind == FinishKindLength
}

func truncationError(req Request, reason FinishReason) error {
	if req.FailOnLength && reason.Truncated() {
		return &Error{Kind: ErrTruncated, Detail: "finish_reason=length"}
	}
	return nil
}

// terminalEvidence is the complete record of protocol-level stream endings.
// It is the single owner of terminal facts; no other field duplicates it.
type terminalEvidence uint8

const (
	terminalNone     terminalEvidence = 0
	terminalProtocol terminalEvidence = 1 << 0
	terminalDone     terminalEvidence = 1 << 1
	terminalBoth     terminalEvidence = terminalProtocol | terminalDone
)

type streamStage uint8

const (
	streamOpen streamStage = iota
	streamFinalized
)

// StreamSummary is the explicit semantic view of a stream.
type StreamSummary struct {
	VisibleChunks, ReasoningChunks, ToolCalls int
	ReceivedTerminal, ReceivedDone            bool
	FinishReason                              string
	Undecodable                               int
	HasContent                                bool
}

// StreamOutcome is the pure decision returned by finalize; Partial is derived
// only for failed outcomes that retained content.
type StreamOutcome struct {
	Pending                      []Event
	Event                        Event
	UsageTotal                   int
	UsageDetail                  UsageDetail
	Success, HasContent, Partial bool
}

type streamFinalization struct {
	PromptTokens, CompletionTokens    int
	TotalTokens                       int
	CacheReadTokens, CacheWriteTokens int
	Reported                          bool
	ToolCalls                         []models.LLMToolCall
	EmptyDetail                       string
}

// streamState is the only owner of semantic stream state.
type streamState struct {
	ctx                            context.Context
	events                         chan<- Event
	req                            Request
	onUsage                        func(int)
	splitter                       *ThinkSplitter
	stage                          streamStage
	evidence                       terminalEvidence
	finishReason                   FinishReason
	undecodable                    int
	failure                        error
	visible, reasoning             strings.Builder
	visibleChunks, reasoningChunks int
	toolCalls                      []models.LLMToolCall
}

func newStreamState(ctx context.Context, req Request, events chan<- Event, onUsage func(int), startsInsideThink bool) *streamState {
	return &streamState{ctx: ctx, events: events, req: req, onUsage: onUsage, splitter: NewThinkSplitter(startsInsideThink)}
}

func (s *streamState) pushContent(text string) {
	if !s.acceptContentTransition() {
		return
	}
	for _, event := range s.splitter.Push(text) {
		if s.recordContent(event) {
			sendEvent(s.ctx, s.events, event)
		}
	}
}

func (s *streamState) pushReasoning(text string) {
	if !s.acceptContentTransition() {
		return
	}
	event := Event{Type: EventReasoning, Text: text}
	if s.recordContent(event) {
		sendEvent(s.ctx, s.events, event)
	}
}

func (s *streamState) acceptContentTransition() bool {
	if s.stage == streamOpen && s.failure == nil && s.evidence == terminalNone {
		return true
	}
	s.violate("流进入终态或失败后仍收到内容事件")
	return false
}

func (s *streamState) recordContent(event Event) bool {
	switch {
	case event.Type == EventDelta && event.Text != "":
		s.visible.WriteString(event.Text)
		s.visibleChunks++
	case event.Type == EventReasoning && event.Text != "":
		s.reasoning.WriteString(event.Text)
		s.reasoningChunks++
	default:
		return false
	}
	return true
}

func (s *streamState) noteFinishReason(reason string) {
	if s.stage != streamOpen || s.failure != nil {
		s.violate("流关闭或失败后仍收到结束原因")
		return
	}
	if normalized := normalizeFinishReason(reason); normalized.reason != "" && s.finishReason.reason == "" {
		s.finishReason = normalized
	}
}

func (s *streamState) markTerminal(reason string) {
	if s.stage != streamOpen || s.failure != nil {
		s.violate("流关闭或失败后仍收到协议终态")
		return
	}
	s.noteFinishReason(reason)
	s.evidence |= terminalProtocol
}

func (s *streamState) markDone() {
	if s.stage != streamOpen || s.failure != nil {
		s.violate("流关闭或失败后仍收到 [DONE]")
		return
	}
	s.evidence |= terminalDone
}

func (s *streamState) noteUndecodable() {
	if s.stage != streamOpen || s.failure != nil {
		s.violate("流关闭或失败后仍收到无法解析的事件")
		return
	}
	s.undecodable++
}

func (s *streamState) fail(err error) {
	if err == nil {
		return
	}
	if s.stage != streamOpen {
		s.violate("流结束后仍记录失败")
	} else if s.failure == nil {
		s.failure = err
	}
}

func (s *streamState) violate(detail string) {
	if s.failure == nil {
		s.failure = &Error{Kind: ErrStream, Detail: detail}
	}
}

func (s *streamState) hasContent() bool {
	return s.visibleChunks > 0 || s.reasoningChunks > 0 || len(s.toolCalls) > 0
}

// Summary returns the explicit semantic state of the stream.
func (s *streamState) Summary() StreamSummary {
	return StreamSummary{
		VisibleChunks: s.visibleChunks, ReasoningChunks: s.reasoningChunks, ToolCalls: len(s.toolCalls),
		ReceivedTerminal: s.evidence&terminalProtocol != 0, ReceivedDone: s.evidence&terminalDone != 0,
		FinishReason: s.finishReason.String(), Undecodable: s.undecodable, HasContent: s.hasContent(),
	}
}

// finalize is the pure decision path: it folds buffered text and provider
// metadata into an outcome without sending events or invoking onUsage.
func (s *streamState) finalize(fin streamFinalization) StreamOutcome {
	if s.stage != streamOpen {
		s.violate("流已经结束，不能再次收尾")
		return s.failedOutcome(s.failure, nil, s.hasContent())
	}
	s.stage = streamFinalized
	var pending []Event
	for _, event := range s.splitter.Finish() {
		if s.recordContent(event) {
			pending = append(pending, event)
		}
	}
	s.toolCalls = append(s.toolCalls[:0], fin.ToolCalls...)
	if s.failure == nil && len(s.toolCalls) > 0 {
		pending = append(pending, Event{Type: EventToolCalls, Calls: s.toolCalls})
	}
	hasContent := s.hasContent()
	out := StreamOutcome{Pending: pending, HasContent: hasContent}
	if err := s.decision(fin.EmptyDetail); err != nil {
		return s.failedOutcome(err, pending, hasContent)
	}
	total, detail := s.resolveUsage(fin, hasContent)
	out.Event = Event{Type: EventFinished, Reason: s.finishReason.String(), Usage: total, Detail: detail}
	out.UsageTotal, out.UsageDetail, out.Success = total, detail, true
	return out
}

func (s *streamState) failedOutcome(err error, pending []Event, hasContent bool) StreamOutcome {
	return StreamOutcome{
		Pending: pending, Event: streamErrorEvent(err, s.visible.String(), s.reasoning.String()),
		HasContent: hasContent, Partial: hasContent,
	}
}

// emit is the single terminal emitter: it delivers pending content and tool
// events, invokes onUsage only for success, and sends one terminal event.
func (s *streamState) emit(out StreamOutcome) {
	for _, event := range out.Pending {
		sendEvent(s.ctx, s.events, event)
	}
	if !out.Success {
		sendStreamError(s.ctx, s.events, out.Event)
		return
	}
	if out.UsageTotal > 0 && s.onUsage != nil {
		s.onUsage(out.UsageTotal)
	}
	sendEvent(s.ctx, s.events, out.Event)
}

func (s *streamState) resolveUsage(fin streamFinalization, hasContent bool) (int, UsageDetail) {
	detail := UsageDetail{PromptTokens: fin.PromptTokens, CompletionTokens: fin.CompletionTokens,
		CacheReadTokens: fin.CacheReadTokens, CacheWriteTokens: fin.CacheWriteTokens,
		Reported: fin.Reported || fin.PromptTokens > 0 || fin.CompletionTokens > 0}
	return ResolveUsage(intPtrIfPositive(fin.PromptTokens), intPtrIfPositive(fin.CompletionTokens),
		intPtrIfPositive(fin.TotalTokens), s.req, s.visible.String(), s.reasoning.String(),
		s.toolCalls, hasContent), detail
}

func (s *streamState) decision(emptyDetail string) error {
	if s.failure != nil {
		return s.failure
	}
	if s.undecodable > 0 {
		return &Error{Kind: ErrStream, Detail: fmt.Sprintf("流中有 %d 个事件无法解析；本次回复可能不完整。", s.undecodable)}
	}
	if s.visibleChunks == 0 && len(s.toolCalls) == 0 {
		if s.reasoningChunks > 0 {
			return &Error{Kind: ErrEmptyResponse, Detail: fmt.Sprintf("仅返回思考内容（%d 字），正文为空。", utf8.RuneCountInString(s.reasoning.String()))}
		}
		return &Error{Kind: ErrEmptyResponse, Detail: cmp.Or(emptyDetail, "（连接建立但没有收到任何文本）")}
	}
	if s.evidence == terminalNone {
		return &Error{Kind: ErrStream, Detail: "流在未收到协议终态时提前结束，已接收的回复片段将保留。"}
	}
	return truncationError(s.req, s.finishReason)
}
