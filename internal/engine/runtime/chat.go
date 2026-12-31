package runtime

import (
	"context"
	"errors"
	"time"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

// ChatEventKind identifies the kind of event emitted by StreamChat.
type ChatEventKind int

// The kinds of event emitted by StreamChat.
const (
	ChatEventDelta ChatEventKind = iota
	ChatEventReasoning
	ChatEventToolCalls
	ChatEventFinished
	ChatEventError
)

// ChatEvent is a single event emitted during a streaming chat turn.
type ChatEvent struct {
	Kind             ChatEventKind
	Text             string
	Calls            []models.LLMToolCall
	Reason           string
	Err              error
	Usage            int
	PartialReasoning string
	Transient        bool
	Detail           UsageDetail
}

// ChatParams describes one chat completion, streaming reply, or tool-calling turn.
type ChatParams struct {
	Provider          models.ProviderSetting
	APIKey            string
	Model             string
	Messages          []models.LLMMessage
	Stream            bool
	Temperature       float64
	MaxTokens         int
	Thinking          *bool
	SendStreamOptions bool
	AttemptID         string
	FailOnLength      bool
	Tools             []models.LLMToolDefinition
	ToolChoiceName    string
	ParallelToolCalls *bool
}

// TurnResult holds one non-streaming assistant turn that may include both text
// and tool calls.
type TurnResult struct {
	Text      string
	Reasoning string
	Calls     []models.LLMToolCall
}

// RequestFault wraps llm.RequestFault so app code can classify failures
// without importing internal/core/llm directly.
type RequestFault struct {
	Category        string
	Summary         string
	Detail          string
	TransportDetail string
	HTTPStatus      int
	Retryable       bool
}

func wrapRequestFault(f llm.RequestFault) RequestFault {
	return RequestFault{
		Category:        string(f.Category),
		Summary:         f.Summary,
		Detail:          f.Detail,
		TransportDetail: f.TransportDetail,
		HTTPStatus:      f.HTTPStatus,
		Retryable:       f.Retryable,
	}
}

// ClassifyFault maps err onto the v0.8.405 failure taxonomy.
func ClassifyFault(err error) RequestFault {
	return wrapRequestFault(llm.ClassifyFault(err))
}

// FormatCauseChain joins unique unwrapped error messages with " → ".
func FormatCauseChain(err error) string {
	return llm.FormatCauseChain(err)
}

// FormatRetryDelay renders a retry backoff duration for UI recovery notices.
func FormatRetryDelay(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	if d < time.Second {
		return d.Round(10 * time.Millisecond).String()
	}
	return d.Round(100 * time.Millisecond).String()
}

// StreamPolicy configures retry behavior for streaming chat requests.
type StreamPolicy struct {
	MaxAttempts int
	Backoff     func(attempt int) time.Duration
	OnRetry     func(attempt int, delay time.Duration, fault RequestFault)
}

// DefaultStreamRetryPolicy returns the standard backoff recovery policy.
func DefaultStreamRetryPolicy() StreamPolicy {
	return StreamPolicy{MaxAttempts: len(llm.StreamBackoffDelays) + 1}
}

// ShouldRetry reports whether attempt should be retried after err.
func (p StreamPolicy) ShouldRetry(attempt int, err error) bool {
	policy := llm.StreamRetryPolicy{MaxAttempts: p.MaxAttempts}
	return policy.ShouldRetry(attempt, err)
}

func (p StreamPolicy) toLLM() llm.StreamRetryPolicy {
	lp := llm.StreamRetryPolicy{
		MaxAttempts: p.MaxAttempts,
		Backoff:     p.Backoff,
	}
	if p.OnRetry != nil {
		lp.OnRetry = func(attempt int, delay time.Duration, fault llm.RequestFault) {
			p.OnRetry(attempt, delay, wrapRequestFault(fault))
		}
	}
	return lp
}

// ClassifyError returns a coarse failure class string for err.
func (p StreamPolicy) ClassifyError(err error) string {
	if err == nil {
		return ""
	}
	return string(llm.ClassifyStreamError(err))
}

// IsCancelled reports whether err represents a user cancellation.
func IsCancelled(err error) bool {
	return llm.IsCancelled(err)
}

// EmptyResponseError returns the classified empty-response error.
func EmptyResponseError() error {
	return &llm.Error{Kind: llm.ErrEmptyResponse}
}

// HTTPStatus returns the HTTP status code attached to err, or 0 if unavailable.
func HTTPStatus(err error) int {
	if llmErr, ok := errors.AsType[*llm.Error](err); ok {
		return llmErr.Status
	}
	return 0
}

func buildLLMRequest(params ChatParams) llm.Request {
	req := llm.NewRequest(params.Model, params.Messages)
	req.Stream = params.Stream
	req.Temperature = params.Temperature
	if params.MaxTokens > 0 {
		req.MaxTokens = params.MaxTokens
	}
	req.Thinking = params.Thinking
	req.SendStreamOptions = params.SendStreamOptions
	req.AttemptID = params.AttemptID
	req.FailOnLength = params.FailOnLength
	req.Tools = params.Tools
	req.ToolChoiceName = params.ToolChoiceName
	req.ParallelToolCalls = params.ParallelToolCalls
	return req
}

func mapChatEvent(ev llm.Event) ChatEvent {
	var kind ChatEventKind
	switch ev.Type {
	case llm.EventDelta:
		kind = ChatEventDelta
	case llm.EventReasoning:
		kind = ChatEventReasoning
	case llm.EventToolCalls:
		kind = ChatEventToolCalls
	case llm.EventFinished:
		kind = ChatEventFinished
	case llm.EventError:
		kind = ChatEventError
	}
	return ChatEvent{
		Kind:             kind,
		Text:             ev.Text,
		Calls:            ev.Calls,
		Reason:           ev.Reason,
		Err:              ev.Err,
		Usage:            ev.Usage,
		PartialReasoning: ev.PartialReasoning,
		Transient:        ev.FailureClass == llm.StreamFailureTransient,
		Detail:           UsageDetailFromLLM(ev.Detail),
	}
}

// StreamChat opens a streaming request against params.Provider and converts
// protocol events into runtime ChatEvents.
func (r *ProviderRuntime) StreamChat(ctx context.Context, params ChatParams) <-chan ChatEvent {
	params.Stream = true
	client := r.NewClient(params.Provider, params.APIKey)
	src := client.Stream(ctx, buildLLMRequest(params))
	out := make(chan ChatEvent)
	go func() {
		defer close(out)
		for ev := range src {
			out <- mapChatEvent(ev)
		}
	}()
	return out
}

// StreamChatRecover opens a streaming request with backoff recovery before any
// visible delta or tool call is emitted, converting protocol events into
// runtime ChatEvents.
func (r *ProviderRuntime) StreamChatRecover(ctx context.Context, params ChatParams, policy StreamPolicy) <-chan ChatEvent {
	params.Stream = true
	client := r.NewClient(params.Provider, params.APIKey)
	req := buildLLMRequest(params)
	src := llm.RecoverStream(ctx, policy.toLLM(), func(_ int) <-chan llm.Event {
		return client.Stream(ctx, req)
	})
	out := make(chan ChatEvent)
	go func() {
		defer close(out)
		for ev := range src {
			out <- mapChatEvent(ev)
		}
	}()
	return out
}

// CompleteChat executes a single non-streaming completion request.
func (r *ProviderRuntime) CompleteChat(ctx context.Context, params ChatParams) (string, error) {
	params.Stream = false
	client := r.NewClient(params.Provider, params.APIKey)
	return client.Complete(ctx, buildLLMRequest(params))
}

// CompleteTurn executes a non-streaming assistant turn that may contain both
// prose and tool calls. supported is false when the provider does not
// implement tool-turn responses.
func (r *ProviderRuntime) CompleteTurn(ctx context.Context, params ChatParams) (TurnResult, bool, error) {
	params.Stream = false
	tc, ok := r.NewClient(params.Provider, params.APIKey).(llm.TurnClient)
	if !ok {
		return TurnResult{}, false, nil
	}
	res, err := tc.CompleteTurn(ctx, buildLLMRequest(params))
	if err != nil {
		return TurnResult{}, true, err
	}
	return TurnResult{
		Text:      res.Text,
		Reasoning: res.Reasoning,
		Calls:     res.Calls,
	}, true, nil
}
