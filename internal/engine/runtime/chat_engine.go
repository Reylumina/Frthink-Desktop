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
		text, err := ai.CompleteChat(ctx, job.Params)
		if err != nil {
			if cb.OnError != nil {
				cb.OnError(err)
			}
			return
		}
		if text != "" && cb.OnDelta != nil {
			cb.OnDelta(text)
		}
		if cb.OnFinished != nil {
			cb.OnFinished(UsageDetail{}, "stop")
		}
		return
	}

	policy := job.RetryPolicy
	if policy.MaxAttempts <= 0 {
		policy.MaxAttempts = 1
	}
	if cb.OnRetry != nil {
		prev := policy.OnRetry
		maxAttempts := policy.MaxAttempts
		policy.OnRetry = func(attempt int, delay time.Duration, fault RequestFault) {
			if prev != nil {
				prev(attempt, delay, fault)
			}
			cb.OnRetry(attempt, maxAttempts, delay, fault)
		}
	}

	if err := ctx.Err(); err != nil {
		if cb.OnError != nil {
			cb.OnError(err)
		}
		return
	}

	events := ai.StreamChatRecover(ctx, job.Params, policy)
	for event := range events {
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
			if cb.OnFinished != nil {
				cb.OnFinished(event.Detail, event.Reason)
			}
			return
		case ChatEventError:
			if cb.OnError != nil {
				cb.OnError(event.Err)
			}
			return
		default:
		}
	}
	if err := ctx.Err(); err != nil {
		if cb.OnError != nil {
			cb.OnError(err)
		}
		return
	}
	if cb.OnFinished != nil {
		cb.OnFinished(UsageDetail{}, "stop")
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
