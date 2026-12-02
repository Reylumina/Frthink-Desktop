package app

import "frthink/internal/core/models"

// DeleteMessage removes one chat turn and records its id so a later import
// cannot bring it back.
func (s *Session) DeleteMessage(a *App, messageID string) {
	if s.Streaming && s.StreamingMessageID == messageID {
		s.Stop(a)
	}
	index := s.messageIndex(messageID)
	if index < 0 {
		return
	}
	s.Payload.Messages = append(s.Payload.Messages[:index], s.Payload.Messages[index+1:]...)
	if !containsString(s.Payload.DeletedChatMessageIDs, messageID) {
		s.Payload.DeletedChatMessageIDs = append(s.Payload.DeletedChatMessageIDs, messageID)
	}
	s.scheduleSave(a)
}

// SelectVariant moves one message between its regenerated variants.
func (s *Session) SelectVariant(a *App, messageID string, delta int) {
	index := s.messageIndex(messageID)
	if index < 0 {
		return
	}
	message := &s.Payload.Messages[index]
	if len(message.Variants) < 2 {
		return
	}
	message.SelectedVariant = (message.SelectedVariant + delta + len(message.Variants)) % len(message.Variants)
	s.scheduleSave(a)
}

// WithdrawFrom removes a message and every message after it, the way iOS
// withdraw(from:) does, and returns what it removed with the index it started at, so
// the caller can put it back.
func (s *Session) WithdrawFrom(messageID string) ([]models.ChatMessage, int) {
	index := s.messageIndex(messageID)
	if index < 0 {
		return nil, 0
	}
	removed := append([]models.ChatMessage(nil), s.Payload.Messages[index:]...)
	s.Payload.Messages = append([]models.ChatMessage(nil), s.Payload.Messages[:index]...)
	return removed, index
}

// RestoreMessages puts a withdrawn stretch back where it was. It cannot append at the
// end: a message added after the withdrawal would otherwise end up in front of it.
func (s *Session) RestoreMessages(messages []models.ChatMessage, index int) {
	if len(messages) == 0 {
		return
	}
	if index < 0 || index > len(s.Payload.Messages) {
		index = len(s.Payload.Messages)
	}
	restored := make([]models.ChatMessage, 0, len(s.Payload.Messages)+len(messages))
	restored = append(restored, s.Payload.Messages[:index]...)
	restored = append(restored, messages...)
	restored = append(restored, s.Payload.Messages[index:]...)
	s.Payload.Messages = restored
}

// KeepOnlySelectedVariant keeps the reply the author is looking at and drops the
// regenerations, which iOS offers as 清理历史版本.
func (s *Session) KeepOnlySelectedVariant(messageID string) {
	index := s.messageIndex(messageID)
	if index < 0 {
		return
	}
	message := &s.Payload.Messages[index]
	if len(message.Variants) < 2 {
		return
	}
	selected := message.SelectedVariant
	if selected < 0 || selected >= len(message.Variants) {
		selected = 0
	}
	kept := message.Variants[selected]
	message.Variants = []string{kept}
	if len(message.VariantReasonings) > selected {
		reasoning := message.VariantReasonings[selected]
		if reasoning == "" {
			message.VariantReasonings = nil
		} else {
			message.VariantReasonings = []string{reasoning}
		}
	}
	message.SelectedVariant = 0
}

// setMessageContextMode sets how one turn takes part in the next request. iOS offers it
// straight from the message menu as 不发给模型 and 恢复发送原文.
func (s *Session) setMessageContextMode(a *App, messageID string, mode models.MessageContextMode) {
	index := s.messageIndex(messageID)
	if index < 0 {
		return
	}
	message := &s.Payload.Messages[index]
	message.ContextMode = mode
	if mode == models.MessageContextNormal {
		message.PrunedSummary = ""
	}
	s.scheduleSave(a)
}

// DeleteSelectedVariant removes the reply on screen and keeps the other regenerations.
// iOS drops the whole bubble only when it is the last variant left, which is what the
// writer's 删除当前版本 asks for.
func (s *Session) DeleteSelectedVariant(a *App, messageID string) {
	index := s.messageIndex(messageID)
	if index < 0 {
		return
	}
	message := s.Payload.Messages[index]
	if len(message.Variants) <= 1 {
		s.DeleteMessage(a, messageID)
		return
	}
	removed := message.SelectedVariant
	if removed < 0 || removed >= len(message.Variants) {
		removed = 0
	}
	message.Variants = append(message.Variants[:removed], message.Variants[removed+1:]...)
	if removed < len(message.VariantReasonings) {
		reasonings := make([]string, 0, len(message.VariantReasonings)-1)
		reasonings = append(reasonings, message.VariantReasonings[:removed]...)
		message.VariantReasonings = append(reasonings, message.VariantReasonings[removed+1:]...)
	}
	if message.SelectedVariant >= len(message.Variants) {
		message.SelectedVariant = len(message.Variants) - 1
	}
	s.Payload.Messages[index] = message
	s.scheduleSave(a)
}

// ClearConversation drops every turn, the way iOS clearConversation does. The
// manuscript and the narrative state are left alone.
func (s *Session) ClearConversation(a *App) {
	if len(s.Payload.Messages) == 0 {
		return
	}
	s.Payload.Messages = []models.ChatMessage{}
	s.scheduleSave(a)
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
