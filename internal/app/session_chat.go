package app

import (
	"strings"
	"time"
	"unicode/utf8"

	"frthink/internal/core/models"
	"frthink/internal/engine/runtime"
)

// DeleteMessage removes one chat turn and records its id so a later import
// cannot bring it back.
func (s *Session) DeleteMessage(a *App, messageID string) {
	if s.Streaming && s.StreamingMessageID == messageID {
		s.Stop(a)
	}
	if !runtime.DeleteMessage(&s.Payload, messageID) {
		return
	}
	delete(s.tokenCache, messageID)
	delete(a.writer.chatReplyOpen, messageID)
	delete(a.writer.chatThinkingOpen, messageID)
	a.writer.withdrawn = nil
	s.scheduleSave(a)
	bumpRevSignal(a, &a.writer.writerChatRev)
}

// SelectVariant moves one message between its regenerated variants.
func (s *Session) SelectVariant(a *App, messageID string, delta int) {
	if !runtime.SelectVariant(&s.Payload, messageID, delta) {
		return
	}
	s.scheduleSave(a)
	bumpRevSignal(a, &a.writer.writerChatRev)
}

// WithdrawFrom removes a message and every message after it and returns what it
// removed with the index it started at, so the caller can put it back.
func (s *Session) WithdrawFrom(messageID string) ([]models.ChatMessage, int) {
	return runtime.WithdrawFrom(&s.Payload, messageID)
}

// RestoreMessages puts a withdrawn stretch back where it was.
func (s *Session) RestoreMessages(messages []models.ChatMessage, index int) {
	runtime.RestoreMessages(&s.Payload, messages, index)
}

// KeepOnlySelectedVariant keeps the reply the author is looking at and drops the
// regenerations.
func (s *Session) KeepOnlySelectedVariant(messageID string) {
	runtime.KeepOnlySelectedVariant(&s.Payload, messageID)
}

// DeleteSelectedVariant removes the reply on screen and keeps the other
// regenerations, deleting the whole message when it is the last variant left.
func (s *Session) DeleteSelectedVariant(a *App, messageID string) {
	index := runtime.MessageIndex(&s.Payload, messageID)
	if index < 0 {
		return
	}
	if len(s.Payload.Messages[index].Variants) <= 1 {
		s.DeleteMessage(a, messageID)
		return
	}
	if _, changed := runtime.DeleteSelectedVariant(&s.Payload, messageID); !changed {
		return
	}
	a.writer.withdrawn = nil
	s.scheduleSave(a)
	bumpRevSignal(a, &a.writer.writerChatRev)
}

// ClearConversation drops every turn. The manuscript and the narrative state
// are left alone.
func (s *Session) ClearConversation(a *App) {
	if s.Streaming {
		s.Stop(a)
	}
	a.writer.withdrawn = nil
	s.tokenCache = nil
	a.writer.chatReplyOpen = nil
	a.writer.chatThinkingOpen = nil
	if runtime.ClearConversation(&s.Payload) {
		s.scheduleSave(a)
	}
	bumpRevSignal(a, &a.writer.writerChatRev)
}

// appendUnique appends each item not already present in base.
func appendUnique[T comparable](base []T, extra ...T) []T {
	return runtime.AppendUnique(base, extra...)
}

// Insert puts an assistant reply into the manuscript at the caret and records a
// receipt so the insertion can be undone.
func (s *Session) Insert(a *App, message models.ChatMessage) {
	text := message.Content()
	if strings.TrimSpace(text) == "" {
		return
	}
	a.settingsCtrl.requestAgentApproval(agentApprovalBody, "写作 Agent 请求将本轮回复插入正文光标处，是否批准？", func() {
		s.applyInsert(a, text)
	})
}

func (s *Session) applyInsert(a *App, text string) {
	text = models.NormalizeBody(text).Text
	body := s.Body.String()
	cursor := s.Body.Cursor()
	location := s.manuscriptOffset() + utf16PrefixLength(body, cursor)
	s.Body.Insert("插入正文", cursor, text)
	runtime.RecordBodyAppendReceipt(&s.Payload, location, text)
	s.scheduleSave(a)
	a.Toast("已插入正文")
}

// AppendToManuscript puts a reply after the last character of the manuscript.
func (s *Session) AppendToManuscript(a *App, message models.ChatMessage) {
	text := message.Content()
	if strings.TrimSpace(text) == "" {
		return
	}
	a.settingsCtrl.requestAgentApproval(agentApprovalBody, "写作 Agent 请求将本轮回复追加到正文末尾，是否批准？", func() {
		s.applyAppendToManuscript(a, text)
	})
}

func (s *Session) applyAppendToManuscript(a *App, text string) {
	body := s.Body.String()
	text = models.NormalizeBody(text).Text
	if body != "" && !strings.HasSuffix(body, "\n") {
		text = "\n" + text
	}
	end := s.Body.Len()
	location := s.manuscriptOffset() + models.UTF16Length(body)
	s.Body.Insert("追加正文", end, text)
	runtime.RecordBodyAppendReceipt(&s.Payload, location, text)
	s.scheduleSave(a)
	a.Toast("已追加到正文")
}

// UndoInsert removes the last insertion when the text still matches.
func (s *Session) UndoInsert(a *App) {
	receipt := s.Payload.LastBodyAppendUndo
	if receipt == nil {
		return
	}
	body := s.Body.String()
	localLocation := receipt.Location - s.manuscriptOffset()
	if localLocation < 0 || localLocation > models.UTF16Length(body) {
		a.Toast("这次插入位于当前编辑窗口之前，无法撤销")
		return
	}
	start := runeOffsetForUTF16(body, localLocation)
	end := start + utf8.RuneCountInString(receipt.Text)
	if start < 0 || end > s.Body.Len() || s.Body.Snapshot().Slice(start, end).String() != receipt.Text {
		a.Toast("正文已变化，无法撤销这次插入")
		return
	}
	s.Body.Delete("撤销插入", start, end)
	runtime.UndoBodyAppendReceipt(&s.Payload, receipt)
	s.scheduleSave(a)
	a.Toast("已撤销插入")
}

// RedoInsert restores the insertion removed by the last UndoInsert.
func (s *Session) RedoInsert(a *App) {
	receipt := s.Payload.LastBodyAppendRedo
	if receipt == nil {
		return
	}
	body := s.Body.String()
	localLocation := receipt.Location - s.manuscriptOffset()
	if localLocation < 0 || localLocation > models.UTF16Length(body) {
		a.Toast("这次插入位于当前编辑窗口之前，无法重做")
		return
	}
	start := runeOffsetForUTF16(body, localLocation)
	if start < 0 || start > s.Body.Len() {
		a.Toast("无法定位这次插入")
		return
	}
	receiptRunes := utf8.RuneCountInString(receipt.Text)
	if start+receiptRunes <= s.Body.Len() &&
		s.Body.Snapshot().Slice(start, start+receiptRunes).String() == receipt.Text {
		a.Toast("正文里已经有这段插入")
		return
	}
	s.Body.ReplaceRange("重做插入", start, start, receipt.Text, true)
	runtime.RedoBodyAppendReceipt(&s.Payload, receipt)
	s.scheduleSave(a)
	a.Toast("已重做插入")
}

func (s *Session) appendContent(messageID, text string) {
	if text == "" {
		return
	}
	i := runtime.MessageIndex(&s.Payload, messageID)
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
	s.streamEstBodyTokens += runtime.EstimateText(text)
	s.streamContentMsg = messageID
	s.streamContentVar = variant
	s.streamContentSet = true
	s.streamContentBuf = append(s.streamContentBuf, text...)
}

func (s *Session) appendReasoning(messageID, text string) {
	if text == "" {
		return
	}
	i := runtime.MessageIndex(&s.Payload, messageID)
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
	s.streamEstReasonTokens += runtime.EstimateText(text)
	s.streamReasonMsg = messageID
	s.streamReasonVar = variant
	s.streamReasonSet = true
	s.streamReasonBuf = append(s.streamReasonBuf, text...)
}

func (s *Session) flushStreamBuffers() {
	if s.streamContentSet {
		if i := runtime.MessageIndex(&s.Payload, s.streamContentMsg); i >= 0 && len(s.streamContentBuf) > 0 {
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
		if i := runtime.MessageIndex(&s.Payload, s.streamReasonMsg); i >= 0 && len(s.streamReasonBuf) > 0 {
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
	s.streamEstMsgID = ""
	s.streamEstVar = 0
	s.streamEstBodyTokens = 0
	s.streamEstReasonTokens = 0
}

func (s *Session) ensureStreamEstimate(message *models.ChatMessage, messageID string, variant int) {
	if s.streamEstMsgID == messageID && s.streamEstVar == variant {
		return
	}
	s.streamEstMsgID = messageID
	s.streamEstVar = variant
	s.streamEstBodyTokens = 0
	s.streamEstReasonTokens = 0
	if content := message.Content(); content != "" {
		s.streamEstBodyTokens = runtime.EstimateText(content)
	}
	if reasoning := message.Reasoning(); reasoning != "" {
		s.streamEstReasonTokens = runtime.EstimateText(reasoning)
	}
}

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
	if !s.Streaming && s.isInterrupted(messageID) {
		s.dropStreamBuffers()
		return
	}
	if !s.generation.Started.IsZero() {
		s.finishGenerationStats(runtime.UsageDetail{})
	}
	if s.StreamStopped {
		s.markAgentTask("interrupted", "已中断")
		s.interruptStream(a, messageID)
		return
	}
	if i := runtime.MessageIndex(&s.Payload, messageID); i >= 0 {
		if strings.TrimSpace(s.Payload.Messages[i].Content()) == "" {
			s.failStream(a, messageID, runtime.EmptyResponseError())
			return
		}
		s.Payload.Messages[i].Model = &model
	}
	s.Streaming = false
	s.StreamingMessageID = ""
	s.StreamCancel = nil
	s.StreamRetryNotice = ""
	clearStreamFault(s)
	s.Payload.GeneratingMessageID = nil
	s.dropStreamBuffers()
	s.markAgentTask("completed", "已完成")
	s.clearInterrupted(messageID)
	stats := s.lastGeneration
	if stats.Reported && (stats.PromptTokens > 0 || stats.CacheReadTokens > 0) {
		hit := stats.CacheReadTokens
		if hit > stats.PromptTokens && stats.PromptTokens > 0 {
			hit = stats.PromptTokens
		}
		a.settings.GlobalPromptCacheHitTokens += int64(hit)
		a.settings.GlobalPromptCacheMissTokens += int64(max(stats.PromptTokens-hit, 0))
		a.settings.GlobalCacheMetricsRequests++
		a.scheduleSettingsSave()
	}
	s.scheduleSave(a)
	a.providerCtrl.refreshTokenUsage()
	a.rules.maybeAutoSummarize(s)
	a.recordDiagnostic(runtime.BuildChatCompleteDiagnostic(messageID, a.settings.ReservedOutputTokens, runtime.ChatDiagnosticStats{
		ElapsedMs:       stats.Duration.Milliseconds(),
		InputTokens:     stats.PromptTokens,
		OutputTokens:    stats.CompletionTokens,
		VisibleChunks:   stats.VisibleChunks,
		ReasoningChunks: stats.ReasoningChunks,
		RetryCount:      stats.RetryCount,
		FinishReason:    stats.FinishReason,
	}))
}

func (s *Session) failStream(a *App, messageID string, err error) {
	s.flushStreamBuffers()
	if !s.generation.Started.IsZero() {
		s.finishGenerationStats(runtime.UsageDetail{})
	}
	if s.StreamStopped {
		s.markAgentTask("interrupted", "已中断")
		s.interruptStream(a, messageID)
		return
	}
	s.Streaming = false
	s.StreamingMessageID = ""
	s.StreamCancel = nil
	s.StreamRetryNotice = ""
	s.Payload.GeneratingMessageID = nil
	s.dropStreamBuffers()
	s.markAgentTask("failed", "已失败")
	if err != nil && !runtime.IsCancelled(err) {
		fault := runtime.ClassifyFault(err)
		s.StreamFaultCategory = fault.Category
		s.StreamFaultSummary = fault.Summary
		s.StreamFaultCauseChain = runtime.FormatCauseChain(err)
		msg := err.Error()
		if fault.Summary != "" && !strings.Contains(msg, fault.Summary) {
			s.StreamError = fault.Summary + "：" + msg
		} else {
			s.StreamError = msg
		}
		s.dropEmptyAssistantVariant(messageID)
	}
	s.scheduleSave(a)
	if err != nil && !runtime.IsCancelled(err) {
		stats := s.lastGeneration
		a.recordDiagnostic(runtime.BuildChatErrorDiagnostic(messageID, err, runtime.ChatDiagnosticStats{
			ElapsedMs:       stats.Duration.Milliseconds(),
			VisibleChunks:   stats.VisibleChunks,
			ReasoningChunks: stats.ReasoningChunks,
			RetryCount:      stats.RetryCount,
		}))
	}
}

func hasStreamFault(s *Session) bool {
	return s.StreamError != "" ||
		s.StreamFaultCategory != "" ||
		s.StreamFaultSummary != "" ||
		s.StreamFaultCauseChain != ""
}

func clearStreamFault(s *Session) {
	s.StreamError = ""
	s.StreamFaultCategory = ""
	s.StreamFaultSummary = ""
	s.StreamFaultCauseChain = ""
}

func (s *Session) markAgentTask(status, phase string) {
	if !s.AgentTask.Visible {
		return
	}
	s.AgentTask.Status = status
	s.AgentTask.Phase = phase
	s.AgentTask.CanPause = false
	s.recordAgentTaskEvent(status, phase)
}

func (s *Session) messageIndex(id string) int   { return runtime.MessageIndex(&s.Payload, id) }
func (s *Session) isInterrupted(id string) bool { return runtime.IsMessageInterrupted(&s.Payload, id) }

func (s *Session) clearInterrupted(id string) { runtime.ClearMessageInterrupted(&s.Payload, id) }

func (s *Session) dropEmptyAssistantVariant(id string) {
	runtime.DropEmptyAssistantVariant(&s.Payload, id)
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
		s.finishGenerationStats(runtime.UsageDetail{})
	}
	if s.AgentTask.Visible {
		s.AgentTask.Status = "interrupted"
		s.AgentTask.Phase = "已中断"
		s.AgentTask.CanPause = false
	}
	s.interruptStream(a, stoppedID)
}

// interruptStream ends a generation the author stopped, preserving partial text
// with an interrupted marker or dropping an empty bubble.
func (s *Session) interruptStream(a *App, messageID string) {
	s.flushStreamBuffers()
	s.Streaming = false
	s.StreamingMessageID = ""
	s.StreamCancel = nil
	s.StreamRetryNotice = ""
	s.StreamStopped = false
	s.Payload.GeneratingMessageID = nil
	s.dropStreamBuffers()
	index := runtime.MessageIndex(&s.Payload, messageID)
	switch {
	case index < 0:
	case strings.TrimSpace(s.Payload.Messages[index].Content()) == "":
		runtime.DropEmptyAssistantVariant(&s.Payload, messageID)
	default:
		runtime.MarkMessageInterrupted(&s.Payload, messageID)
	}
	s.scheduleSave(a)
}
