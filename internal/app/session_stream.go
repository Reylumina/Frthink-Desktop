package app

import (
	"errors"
	"strings"
	"time"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

func (s *Session) appendContent(messageID, text string) {
	if text == "" {
		return
	}
	if i := s.messageIndex(messageID); i >= 0 {
		message := &s.Payload.Messages[i]
		message.SetContent(message.Content() + text)
	}
}

func (s *Session) appendReasoning(messageID, text string) {
	if text == "" {
		return
	}
	if i := s.messageIndex(messageID); i >= 0 {
		message := &s.Payload.Messages[i]
		message.SetReasoning(message.Reasoning()+text, message.SelectedVariant)
	}
}

// generationCheckpointInterval is how often a running generation is written to
// disk. The autosave cannot cover it: it is scheduled by edits to the manuscript,
// and a reply being streamed edits nothing, so a crash mid-reply would lose the
// whole answer. iOS checkpoints every three seconds for the same reason.
const generationCheckpointInterval = 3 * time.Second

// checkpointDuringGeneration saves the partial reply at most once per interval.
// The write itself goes through SaveAsync, which coalesces, so a checkpoint that
// lands while the previous write is still running does not queue a second one.
func (s *Session) checkpointDuringGeneration(a *App) {
	if !s.Streaming {
		return
	}
	now := time.Now()
	if !s.lastCheckpoint.IsZero() && now.Sub(s.lastCheckpoint) < generationCheckpointInterval {
		return
	}
	s.lastCheckpoint = now
	s.SaveAsync(a)
}

func (s *Session) finishStream(a *App, messageID, model string) {
	// A stopped or non-streaming turn reaches here without an EventFinished.
	// Freezing whatever the live counters hold keeps the status panel honest
	// about the turn that just ended.
	if !s.generation.Started.IsZero() {
		s.finishGenerationStats(llm.UsageDetail{})
	}
	if s.StreamStopped {
		s.interruptStream(a, messageID)
		return
	}
	if i := s.messageIndex(messageID); i >= 0 {
		if strings.TrimSpace(s.Payload.Messages[i].Content()) == "" {
			s.failStream(a, messageID, &llm.Error{Kind: llm.ErrEmptyResponse})
			return
		}
		s.Payload.Messages[i].Model = &model
	}
	s.Streaming = false
	s.StreamingMessageID = ""
	s.StreamCancel = nil
	s.Payload.GeneratingMessageID = nil
	s.clearInterrupted(messageID)
	if s.generation.PromptTokens > 0 || s.generation.CacheReadTokens > 0 {
		hit := s.generation.CacheReadTokens
		if hit > s.generation.PromptTokens && s.generation.PromptTokens > 0 {
			hit = s.generation.PromptTokens
		}
		miss := s.generation.PromptTokens - hit
		if miss < 0 {
			miss = 0
		}
		a.settings.GlobalPromptCacheHitTokens += int64(hit)
		a.settings.GlobalPromptCacheMissTokens += int64(miss)
		a.scheduleSettingsSave()
	}
	s.scheduleSave(a)
	a.refreshTokenUsage()
	a.maybeAutoSummarize(s)
	a.recordDiagnostic(models.DiagnosticEvent{
		TaskRef:         messageID,
		Operation:       "chat_stream",
		Stage:           "complete",
		Result:          "ok",
		ElapsedMs:       time.Since(s.generation.Started).Milliseconds(),
		Streaming:       true,
		OutputBudget:    a.settings.ReservedOutputTokens,
		InputTokens:     s.generation.PromptTokens,
		OutputTokens:    s.generation.CompletionTokens,
		ResponseChunks:  s.generation.VisibleChunks + s.generation.ReasoningChunks,
		VisibleChunks:   s.generation.VisibleChunks,
		ReasoningChunks: s.generation.ReasoningChunks,
		Finish:          "stop",
	})
}

func (s *Session) failStream(a *App, messageID string, err error) {
	if !s.generation.Started.IsZero() {
		s.finishGenerationStats(llm.UsageDetail{})
	}
	if s.StreamStopped {
		s.interruptStream(a, messageID)
		return
	}
	s.Streaming = false
	s.StreamingMessageID = ""
	s.StreamCancel = nil
	s.Payload.GeneratingMessageID = nil
	if err != nil && !llm.IsCancelled(err) {
		s.StreamError = err.Error()
		if i := s.messageIndex(messageID); i >= 0 && strings.TrimSpace(s.Payload.Messages[i].Content()) == "" {
			message := &s.Payload.Messages[i]
			if len(message.Variants) > 1 {
				selected := message.SelectedVariant
				message.Variants = append(message.Variants[:selected], message.Variants[selected+1:]...)
				if selected < len(message.VariantReasonings) {
					message.VariantReasonings = append(message.VariantReasonings[:selected], message.VariantReasonings[selected+1:]...)
				}
				if selected >= len(message.Variants) {
					selected = len(message.Variants) - 1
				}
				message.SelectedVariant = selected
			} else {
				s.Payload.Messages = append(s.Payload.Messages[:i], s.Payload.Messages[i+1:]...)
			}
		}
	}
	s.scheduleSave(a)
	if err != nil && !llm.IsCancelled(err) {
		httpStatus := 0
		var llmErr *llm.Error
		if errors.As(err, &llmErr) {
			httpStatus = llmErr.Status
		}
		a.recordDiagnostic(models.DiagnosticEvent{
			TaskRef:         messageID,
			Operation:       "chat_stream",
			Stage:           "error",
			Result:          "error",
			Failure:         err.Error(),
			HTTPStatus:      httpStatus,
			ElapsedMs:       time.Since(s.generation.Started).Milliseconds(),
			Streaming:       true,
			ResponseChunks:  s.generation.VisibleChunks + s.generation.ReasoningChunks,
			VisibleChunks:   s.generation.VisibleChunks,
			ReasoningChunks: s.generation.ReasoningChunks,
		})
	}
}

func (s *Session) messageIndex(id string) int {
	for i := range s.Payload.Messages {
		if s.Payload.Messages[i].ID == id {
			return i
		}
	}
	return -1
}

func (s *Session) isInterrupted(id string) bool {
	for _, existing := range s.Payload.InterruptedMessageIDs {
		if existing == id {
			return true
		}
	}
	return false
}

func (s *Session) clearInterrupted(id string) {
	if len(s.Payload.InterruptedMessageIDs) == 0 {
		return
	}
	out := s.Payload.InterruptedMessageIDs[:0]
	for _, existing := range s.Payload.InterruptedMessageIDs {
		if existing != id {
			out = append(out, existing)
		}
	}
	s.Payload.InterruptedMessageIDs = out
}

// Stop cancels an in-flight generation, keeps the partial text and saves
// the interrupted marker so a restart does not mistake it for live work.
func (s *Session) Stop(a *App) {
	if !s.Streaming {
		return
	}
	s.StreamStopped = true
	if s.StreamCancel != nil {
		s.StreamCancel()
		s.StreamCancel = nil
	}
	s.Streaming = false
	s.StreamingMessageID = ""
	s.Payload.GeneratingMessageID = nil
	s.scheduleSave(a)
}

// interruptStream ends a generation the author stopped. The partial reply stays in
// the message and carries the interrupted marker, which the transcript shows as
// 已中断 and the next regenerate clears. iOS does the same through
// markInterrupted; without it a stopped reply looked like a finished one. An empty
// reply is dropped rather than reported as an empty-response error, because the
// author asked to stop.
func (s *Session) interruptStream(a *App, messageID string) {
	s.Streaming = false
	s.StreamingMessageID = ""
	s.StreamCancel = nil
	s.StreamStopped = false
	s.Payload.GeneratingMessageID = nil
	index := s.messageIndex(messageID)
	switch {
	case index < 0:
	case strings.TrimSpace(s.Payload.Messages[index].Content()) == "":
		s.Payload.Messages = append(s.Payload.Messages[:index], s.Payload.Messages[index+1:]...)
	default:
		if !s.isInterrupted(messageID) {
			s.Payload.InterruptedMessageIDs = append(s.Payload.InterruptedMessageIDs, messageID)
		}
	}
	s.scheduleSave(a)
}
