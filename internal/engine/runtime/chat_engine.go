package runtime

import (
	"context"
	"strings"
	"time"

	"frthink/internal/core/models"
)

// TruncatedFinish reports the finish reasons that mean the provider stopped at
// the output limit rather than at a natural end.
func TruncatedFinish(reason string) bool {
	switch strings.ToLower(strings.TrimSpace(reason)) {
	case "length", "max_tokens", "max_output_tokens", "max_tokens_reached":
		return true
	}
	return false
}

// GenerationJob describes one headless chat generation request.
type GenerationJob struct {
	TaskRef      string
	Params       ChatParams
	OutputBudget int
	RetryPolicy  StreamPolicy
}

// GenerationCallbacks receives generation events synchronously on the runner
// goroutine. UI callers are responsible for coalescing and marshaling back to
// their UI thread.
type GenerationCallbacks struct {
	OnDelta     func(text string)
	OnReasoning func(text string)
	OnRetry     func(attempt int, maxAttempts int, delay time.Duration, fault RequestFault)
	OnFinished  func(detail UsageDetail, reason string)
	OnError     func(err error)
}

// RunGeneration executes either a non-streaming completion or a streaming chat
// turn with optional pre-delta retry for transient stream failures.
func RunGeneration(ctx context.Context, ai *ProviderRuntime, job GenerationJob, cb GenerationCallbacks) {
	if !job.Params.Stream {
		runBufferedGeneration(ctx, ai, job.Params, cb)
		return
	}
	runStreamingGeneration(ctx, ai, job, cb)
}

func runBufferedGeneration(
	ctx context.Context,
	ai *ProviderRuntime,
	params ChatParams,
	cb GenerationCallbacks,
) {
	text, err := ai.CompleteChat(ctx, params)
	if err != nil {
		notifyGenerationError(cb, err)
		return
	}
	if text != "" && cb.OnDelta != nil {
		cb.OnDelta(text)
	}
	notifyGenerationFinished(cb, UsageDetail{}, "stop")
}

func runStreamingGeneration(
	ctx context.Context,
	ai *ProviderRuntime,
	job GenerationJob,
	cb GenerationCallbacks,
) {
	policy := job.RetryPolicy
	if policy.MaxAttempts <= 0 {
		policy.MaxAttempts = 1
	}
	policy = attachGenerationRetry(policy, cb.OnRetry)
	if err := ctx.Err(); err != nil {
		notifyGenerationError(cb, err)
		return
	}
	events := ai.StreamChatRecover(ctx, job.Params, policy)
	for event := range events {
		if dispatchGenerationEvent(event, cb) {
			return
		}
	}
	if err := ctx.Err(); err != nil {
		notifyGenerationError(cb, err)
		return
	}
	notifyGenerationFinished(cb, UsageDetail{}, "stop")
}

type generationRetryHook struct {
	previous func(attempt int, delay time.Duration, fault RequestFault)
	report   func(attempt int, maxAttempts int, delay time.Duration, fault RequestFault)
	max      int
}

func (h generationRetryHook) notify(attempt int, delay time.Duration, fault RequestFault) {
	if h.previous != nil {
		h.previous(attempt, delay, fault)
	}
	h.report(attempt, h.max, delay, fault)
}

func attachGenerationRetry(
	policy StreamPolicy,
	onRetry func(attempt int, maxAttempts int, delay time.Duration, fault RequestFault),
) StreamPolicy {
	if onRetry == nil {
		return policy
	}
	hook := generationRetryHook{
		previous: policy.OnRetry,
		report:   onRetry,
		max:      policy.MaxAttempts,
	}
	policy.OnRetry = hook.notify
	return policy
}

func dispatchGenerationEvent(event ChatEvent, cb GenerationCallbacks) bool {
	switch event.Kind {
	case ChatEventDelta:
		if cb.OnDelta != nil {
			cb.OnDelta(event.Text)
		}
	case ChatEventReasoning:
		if cb.OnReasoning != nil {
			cb.OnReasoning(event.Text)
		}
	case ChatEventFinished:
		notifyGenerationFinished(cb, event.Detail, event.Reason)
		return true
	case ChatEventError:
		notifyGenerationError(cb, event.Err)
		return true
	default:
	}
	return false
}

func notifyGenerationError(cb GenerationCallbacks, err error) {
	if cb.OnError != nil {
		cb.OnError(err)
	}
}

func notifyGenerationFinished(cb GenerationCallbacks, detail UsageDetail, reason string) {
	if cb.OnFinished != nil {
		cb.OnFinished(detail, reason)
	}
}

// ChatDiagnosticStats holds timing, token, and chunk metrics for a chat
// diagnostic event.
type ChatDiagnosticStats struct {
	ElapsedMs       int64
	InputTokens     int
	OutputTokens    int
	VisibleChunks   int
	ReasoningChunks int
	RetryCount      int
	FinishReason    string
}

// BuildChatCompleteDiagnostic constructs the diagnostic event for a completed
// chat stream turn.
func BuildChatCompleteDiagnostic(taskRef string, outputBudget int, stats ChatDiagnosticStats) models.DiagnosticEvent {
	finish := stats.FinishReason
	if finish == "" {
		finish = "stop"
	}
	return models.DiagnosticEvent{
		TaskRef:         taskRef,
		TaskState:       "completed",
		Operation:       "chat_stream",
		Stage:           "complete",
		Result:          "ok",
		ElapsedMs:       stats.ElapsedMs,
		Streaming:       true,
		OutputBudget:    outputBudget,
		InputTokens:     stats.InputTokens,
		OutputTokens:    stats.OutputTokens,
		ResponseChunks:  stats.VisibleChunks + stats.ReasoningChunks,
		VisibleChunks:   stats.VisibleChunks,
		ReasoningChunks: stats.ReasoningChunks,
		RetryCount:      stats.RetryCount,
		Finish:          finish,
	}
}

// BuildChatErrorDiagnostic constructs the diagnostic event for a failed chat
// stream turn.
func BuildChatErrorDiagnostic(taskRef string, err error, stats ChatDiagnosticStats) models.DiagnosticEvent {
	fault := ClassifyFault(err)
	status := fault.HTTPStatus
	if status == 0 {
		status = HTTPStatus(err)
	}
	failure := ""
	if err != nil {
		failure = err.Error()
	}
	return models.DiagnosticEvent{
		TaskRef:         taskRef,
		TaskState:       "failed",
		Operation:       "chat_stream",
		Stage:           "error",
		Result:          "error",
		Failure:         failure,
		FailureCategory: fault.Category,
		TransportDetail: fault.TransportDetail,
		HTTPStatus:      status,
		ElapsedMs:       stats.ElapsedMs,
		Streaming:       true,
		ResponseChunks:  stats.VisibleChunks + stats.ReasoningChunks,
		VisibleChunks:   stats.VisibleChunks,
		ReasoningChunks: stats.ReasoningChunks,
		RetryCount:      stats.RetryCount,
	}
}
