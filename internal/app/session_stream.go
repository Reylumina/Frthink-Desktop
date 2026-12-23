package app

import (
	"errors"
	"slices"
	"strings"
	"time"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

func (s *Session) appendContent(messageID, text string) {
	if text == "" {
		return
	}
	i := s.messageIndex(messageID)
	if i < 0 {
		return
	}
	message := &s.Payload.Messages[i]
	variant := message.SelectedVariant
	if variant < 0 || variant >= len(message.Variants) {
		variant = 0
	}
	if !s.Streaming {
		s.flushStreamBuffers()
		message.SetContent(message.Content() + text)
		return
	}
	if s.streamContentSet && (s.streamContentMsg != messageID || s.streamContentVar != variant) {
		s.flushStreamBuffers()
	}
	s.ensureStreamEstimate(message, messageID, variant)
	s.streamEstBodyTokens += llm.Estimate(text)
	s.streamContentMsg = messageID
	s.streamContentVar = variant
	s.streamContentSet = true
	s.streamContentBuf = append(s.streamContentBuf, text...)
}

func (s *Session) appendReasoning(messageID, text string) {
	if text == "" {
		return
	}
	i := s.messageIndex(messageID)
	if i < 0 {
		return
	}
	message := &s.Payload.Messages[i]
	variant := message.SelectedVariant
	if !s.Streaming {
		s.flushStreamBuffers()
		message.SetReasoning(message.Reasoning()+text, variant)
		return
	}
	if s.streamReasonSet && (s.streamReasonMsg != messageID || s.streamReasonVar != variant) {
		s.flushStreamBuffers()
	}
	s.ensureStreamEstimate(message, messageID, variant)
	s.streamEstReasonTokens += llm.Estimate(text)
	s.streamReasonMsg = messageID
	s.streamReasonVar = variant
	s.streamReasonSet = true
	s.streamReasonBuf = append(s.streamReasonBuf, text...)
}

// flushStreamBuffers folds the bytes buffered since the previous frame into
// the target chat variants once. Streaming deltas often arrive several per
// frame; concatenating on every delta made a long reply copy its whole prefix
// quadratically.
func (s *Session) flushStreamBuffers() {
	if s.streamContentSet {
		if i := s.messageIndex(s.streamContentMsg); i >= 0 && len(s.streamContentBuf) > 0 {
			message := &s.Payload.Messages[i]
			if s.streamContentVar >= 0 && s.streamContentVar < len(message.Variants) {
				message.Variants[s.streamContentVar] += string(s.streamContentBuf)
			}
		}
		s.streamContentBuf = s.streamContentBuf[:0]
		s.streamContentSet = false
		s.streamContentMsg = ""
	}
	if s.streamReasonSet {
		if i := s.messageIndex(s.streamReasonMsg); i >= 0 && len(s.streamReasonBuf) > 0 {
			message := &s.Payload.Messages[i]
			message.SetReasoning(message.Reasoning()+string(s.streamReasonBuf), s.streamReasonVar)
		}
		s.streamReasonBuf = s.streamReasonBuf[:0]
		s.streamReasonSet = false
		s.streamReasonMsg = ""
	}
}

func (s *Session) dropStreamBuffers() {
	s.flushStreamBuffers()
	s.streamContentBuf = nil
	s.streamReasonBuf = nil
	s.resetStreamTokenEstimate()
}

// resetStreamTokenEstimate clears the live estimate so the next streaming
// message starts from its own text.
func (s *Session) resetStreamTokenEstimate() {
	s.streamEstMsgID = ""
	s.streamEstVar = 0
	s.streamEstBodyTokens = 0
	s.streamEstReasonTokens = 0
}

// ensureStreamEstimate starts a fresh incremental estimate when the streaming
// target changes, seeding it once from any text the target already holds.
func (s *Session) ensureStreamEstimate(message *models.ChatMessage, messageID string, variant int) {
	if s.streamEstMsgID == messageID && s.streamEstVar == variant {
		return
	}
	s.streamEstMsgID = messageID
	s.streamEstVar = variant
	s.streamEstBodyTokens = 0
	s.streamEstReasonTokens = 0
	if content := message.Content(); content != "" {
		s.streamEstBodyTokens = llm.Estimate(content)
	}
	if reasoning := message.Reasoning(); reasoning != "" {
		s.streamEstReasonTokens = llm.Estimate(reasoning)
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
	if s.saving || s.savePending {
		return
	}
	s.lastCheckpoint = now
	s.flushStreamBuffers()
	s.SaveAsync(a)
}

func (s *Session) finishStream(a *App, messageID, model string) {
	s.flushStreamBuffers()
	// If Stop() already finalized this message as interrupted, ignore any
	// trailing completion callback so the interrupted marker is preserved.
	if !s.Streaming && s.isInterrupted(messageID) {
		s.dropStreamBuffers()
		return
	}
	// A stopped or non-streaming turn reaches here without an EventFinished.
	// Freezing whatever the live counters hold keeps the status panel honest
	// about the turn that just ended.
	if !s.generation.Started.IsZero() {
		s.finishGenerationStats(llm.UsageDetail{})
	}
	if s.StreamStopped {
		if s.AgentTask.Visible {
			s.AgentTask.Status = "interrupted"
			s.AgentTask.Phase = "已中断"
			s.AgentTask.CanPause = false
			s.recordAgentTaskEvent("interrupted", "已中断")
		}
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
	s.dropStreamBuffers()
	if s.AgentTask.Visible {
		s.AgentTask.Status = "completed"
		s.AgentTask.Phase = "已完成"
		s.AgentTask.CanPause = false
		s.recordAgentTaskEvent("completed", "已完成")
	}
	s.clearInterrupted(messageID)
	stats := s.lastGeneration
	// Only provider-reported counts feed the global cache rate. The local
	// estimator fills PromptTokens when a provider omits usage, and counting
	// that estimate as a cache miss would dilute the advertised hit rate.
	if stats.Reported && (stats.PromptTokens > 0 || stats.CacheReadTokens > 0) {
		hit := stats.CacheReadTokens
		if hit > stats.PromptTokens && stats.PromptTokens > 0 {
			hit = stats.PromptTokens
		}
		miss := max(stats.PromptTokens-hit, 0)
		a.settings.GlobalPromptCacheHitTokens += int64(hit)
		a.settings.GlobalPromptCacheMissTokens += int64(miss)
		a.settings.GlobalCacheMetricsRequests++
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
		ElapsedMs:       stats.Duration.Milliseconds(),
		Streaming:       true,
		OutputBudget:    a.settings.ReservedOutputTokens,
		InputTokens:     stats.PromptTokens,
		OutputTokens:    stats.CompletionTokens,
		ResponseChunks:  stats.VisibleChunks + stats.ReasoningChunks,
		VisibleChunks:   stats.VisibleChunks,
		ReasoningChunks: stats.ReasoningChunks,
		Finish:          "stop",
	})
}

func (s *Session) failStream(a *App, messageID string, err error) {
	s.flushStreamBuffers()
	if !s.generation.Started.IsZero() {
		s.finishGenerationStats(llm.UsageDetail{})
	}
	if s.StreamStopped {
		if s.AgentTask.Visible {
			s.AgentTask.Status = "interrupted"
			s.AgentTask.Phase = "已中断"
			s.AgentTask.CanPause = false
			s.recordAgentTaskEvent("interrupted", "已中断")
		}
		s.interruptStream(a, messageID)
		return
	}
	s.Streaming = false
	s.StreamingMessageID = ""
	s.StreamCancel = nil
	s.Payload.GeneratingMessageID = nil
	s.dropStreamBuffers()
	if s.AgentTask.Visible {
		s.AgentTask.Status = "failed"
		s.AgentTask.Phase = "已失败"
		s.AgentTask.CanPause = false
		s.recordAgentTaskEvent("failed", "已失败")
	}
	if err != nil && !llm.IsCancelled(err) {
		s.StreamError = err.Error()
		s.dropEmptyAssistantVariant(messageID)
	}
	s.scheduleSave(a)
	if err != nil && !llm.IsCancelled(err) {
		stats := s.lastGeneration
		httpStatus := 0
		if llmErr, ok := errors.AsType[*llm.Error](err); ok {
			httpStatus = llmErr.Status
		}
		a.recordDiagnostic(models.DiagnosticEvent{
			TaskRef:         messageID,
			Operation:       "chat_stream",
			Stage:           "error",
			Result:          "error",
			Failure:         err.Error(),
			HTTPStatus:      httpStatus,
			ElapsedMs:       stats.Duration.Milliseconds(),
			Streaming:       true,
			ResponseChunks:  stats.VisibleChunks + stats.ReasoningChunks,
			VisibleChunks:   stats.VisibleChunks,
			ReasoningChunks: stats.ReasoningChunks,
		})
	}
}

func (s *Session) messageIndex(id string) int {
	for i := range slices.Backward(s.Payload.Messages) {
		if s.Payload.Messages[i].ID == id {
			return i
		}
	}
	return -1
}

func (s *Session) isInterrupted(id string) bool {
	return slices.Contains(s.Payload.InterruptedMessageIDs, id)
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
	s.streamRun++
	if s.StreamCancel != nil {
		s.StreamCancel()
		s.StreamCancel = nil
	}
	stoppedID := s.StreamingMessageID
	if !s.generation.Started.IsZero() {
		s.finishGenerationStats(llm.UsageDetail{})
	}
	if s.AgentTask.Visible {
		s.AgentTask.Status = "interrupted"
		s.AgentTask.Phase = "已中断"
		s.AgentTask.CanPause = false
	}
	s.interruptStream(a, stoppedID)
}

// dropEmptyAssistantVariant removes an empty assistant message, or only its
// empty newly regenerated variant when earlier variants exist.
func (s *Session) dropEmptyAssistantVariant(messageID string) {
	i := s.messageIndex(messageID)
	if i < 0 {
		return
	}
	message := &s.Payload.Messages[i]
	if len(message.Variants) == 0 {
		s.Payload.Messages = slices.Delete(s.Payload.Messages, i, i+1)
		return
	}
	selected := min(max(message.SelectedVariant, 0), len(message.Variants)-1)
	message.SelectedVariant = selected
	if strings.TrimSpace(message.Variants[selected]) != "" {
		return
	}
	if len(message.Variants) > 1 {
		message.Variants = slices.Delete(message.Variants, selected, selected+1)
		if selected < len(message.VariantReasonings) {
			message.VariantReasonings = slices.Delete(message.VariantReasonings, selected, selected+1)
		}
		if selected >= len(message.Variants) {
			selected = len(message.Variants) - 1
		}
		message.SelectedVariant = selected
		return
	}
	s.Payload.Messages = slices.Delete(s.Payload.Messages, i, i+1)
}

// interruptStream ends a generation the author stopped. The partial reply stays in
// the message and carries the interrupted marker, which the transcript shows as
// 已中断 and the next regenerate clears. iOS does the same through
// markInterrupted; without it a stopped reply looked like a finished one. An empty
// reply is dropped rather than reported as an empty-response error, because the
// author asked to stop.
func (s *Session) interruptStream(a *App, messageID string) {
	s.flushStreamBuffers()
	s.Streaming = false
	s.StreamingMessageID = ""
	s.StreamCancel = nil
	s.StreamStopped = false
	s.Payload.GeneratingMessageID = nil
	s.dropStreamBuffers()
	index := s.messageIndex(messageID)
	switch {
	case index < 0:
	case strings.TrimSpace(s.Payload.Messages[index].Content()) == "":
		s.dropEmptyAssistantVariant(messageID)
	default:
		if !s.isInterrupted(messageID) {
			s.Payload.InterruptedMessageIDs = append(s.Payload.InterruptedMessageIDs, messageID)
		}
	}
	s.scheduleSave(a)
}
