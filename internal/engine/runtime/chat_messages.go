package runtime

import (
	"slices"
	"strings"

	"frthink/internal/core/models"
)

// MessageIndex returns the index of the last message with id, or -1 if absent.
func MessageIndex(payload *models.ProjectPayload, id string) int {
	if payload == nil {
		return -1
	}
	for i := range slices.Backward(payload.Messages) {
		if payload.Messages[i].ID == id {
			return i
		}
	}
	return -1
}

// IsMessageInterrupted reports whether id carries the interrupted marker.
func IsMessageInterrupted(payload *models.ProjectPayload, id string) bool {
	if payload == nil {
		return false
	}
	return slices.Contains(payload.InterruptedMessageIDs, id)
}

// ClearMessageInterrupted removes id from InterruptedMessageIDs when present.
func ClearMessageInterrupted(payload *models.ProjectPayload, id string) {
	if payload == nil || len(payload.InterruptedMessageIDs) == 0 {
		return
	}
	out := payload.InterruptedMessageIDs[:0]
	for _, existing := range payload.InterruptedMessageIDs {
		if existing != id {
			out = append(out, existing)
		}
	}
	payload.InterruptedMessageIDs = out
}

// MarkMessageInterrupted records id as interrupted when not already marked.
func MarkMessageInterrupted(payload *models.ProjectPayload, id string) {
	if payload == nil || IsMessageInterrupted(payload, id) {
		return
	}
	payload.InterruptedMessageIDs = append(payload.InterruptedMessageIDs, id)
}

// PrepareSend appends a user turn and an empty assistant placeholder turn,
// returning the assistant message ID and the history slice length preceding it.
func PrepareSend(payload *models.ProjectPayload, text string) (assistantID string, historyLen int) {
	userMessage := models.NewChatMessage(models.RoleUser, text)
	assistant := models.NewChatMessage(models.RoleAssistant, "")
	payload.Messages = append(payload.Messages, userMessage, assistant)
	return assistant.ID, len(payload.Messages) - 1
}

// PrepareRegenerate adds an empty variant to an existing assistant message and
// clears its interrupted marker. It returns the message index and true when
// regeneration can proceed.
func PrepareRegenerate(payload *models.ProjectPayload, messageID string) (int, bool) {
	index := MessageIndex(payload, messageID)
	if index <= 0 || payload.Messages[index].Role != models.RoleAssistant {
		return -1, false
	}
	payload.Messages[index].AddVariant("")
	ClearMessageInterrupted(payload, messageID)
	return index, true
}

// DeleteMessage removes one chat turn and records its id so a later import
// cannot bring it back. It reports whether the message was found and removed.
func DeleteMessage(payload *models.ProjectPayload, messageID string) bool {
	index := MessageIndex(payload, messageID)
	if index < 0 {
		return false
	}
	payload.Messages = append(payload.Messages[:index], payload.Messages[index+1:]...)
	if !slices.Contains(payload.DeletedChatMessageIDs, messageID) {
		payload.DeletedChatMessageIDs = append(payload.DeletedChatMessageIDs, messageID)
	}
	return true
}

// SelectVariant moves one message between its regenerated variants.
// It reports whether the selected variant changed.
func SelectVariant(payload *models.ProjectPayload, messageID string, delta int) bool {
	index := MessageIndex(payload, messageID)
	if index < 0 {
		return false
	}
	message := &payload.Messages[index]
	if len(message.Variants) < 2 {
		return false
	}
	message.SelectedVariant = (message.SelectedVariant + delta + len(message.Variants)) % len(message.Variants)
	return true
}

// WithdrawFrom removes a message and every message after it and returns what it
// removed with the index it started at, so the caller can put it back.
func WithdrawFrom(payload *models.ProjectPayload, messageID string) ([]models.ChatMessage, int) {
	index := MessageIndex(payload, messageID)
	if index < 0 {
		return nil, 0
	}
	removed := slices.Clone(payload.Messages[index:])
	payload.Messages = slices.Clone(payload.Messages[:index])
	return removed, index
}

// RestoreMessages puts a withdrawn stretch back where it was. It cannot append
// at the end: a message added after the withdrawal would otherwise end up in
// front of it.
func RestoreMessages(payload *models.ProjectPayload, messages []models.ChatMessage, index int) {
	if payload == nil || len(messages) == 0 {
		return
	}
	if index < 0 || index > len(payload.Messages) {
		index = len(payload.Messages)
	}
	restored := make([]models.ChatMessage, 0, len(payload.Messages)+len(messages))
	restored = append(restored, payload.Messages[:index]...)
	restored = append(restored, messages...)
	restored = append(restored, payload.Messages[index:]...)
	payload.Messages = restored
}

// KeepOnlySelectedVariant keeps the currently selected variant and drops all
// other regenerations for messageID.
func KeepOnlySelectedVariant(payload *models.ProjectPayload, messageID string) bool {
	index := MessageIndex(payload, messageID)
	if index < 0 {
		return false
	}
	message := &payload.Messages[index]
	if len(message.Variants) < 2 {
		return false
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
	return true
}

// DeleteSelectedVariant removes the selected variant and keeps the other
// regenerations. When it is the last variant left, it delegates to DeleteMessage
// and returns deletedMessage=true.
func DeleteSelectedVariant(payload *models.ProjectPayload, messageID string) (deletedMessage bool, changed bool) {
	index := MessageIndex(payload, messageID)
	if index < 0 {
		return false, false
	}
	message := payload.Messages[index]
	if len(message.Variants) <= 1 {
		return DeleteMessage(payload, messageID), true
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
	payload.Messages[index] = message
	return false, true
}

// ClearConversation drops every turn while leaving manuscript and narrative
// state untouched. It reports whether any messages were removed.
func ClearConversation(payload *models.ProjectPayload) bool {
	if payload == nil || len(payload.Messages) == 0 {
		return false
	}
	payload.Messages = []models.ChatMessage{}
	return true
}

// DropEmptyAssistantVariant removes an empty assistant message, or only its
// empty newly regenerated variant when earlier variants exist.
func DropEmptyAssistantVariant(payload *models.ProjectPayload, messageID string) bool {
	i := MessageIndex(payload, messageID)
	if i < 0 {
		return false
	}
	message := &payload.Messages[i]
	if len(message.Variants) == 0 {
		payload.Messages = slices.Delete(payload.Messages, i, i+1)
		return true
	}
	selected := min(max(message.SelectedVariant, 0), len(message.Variants)-1)
	message.SelectedVariant = selected
	if strings.TrimSpace(message.Variants[selected]) != "" {
		return false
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
		return true
	}
	payload.Messages = slices.Delete(payload.Messages, i, i+1)
	return true
}

// RecordBodyAppendReceipt shifts SceneBoundaryOffset when an insertion lands
// before it and records a receipt for undo.
func RecordBodyAppendReceipt(payload *models.ProjectPayload, location int, text string) models.BodyAppendReceipt {
	if payload.SceneBoundaryOffset != nil && location < *payload.SceneBoundaryOffset {
		*payload.SceneBoundaryOffset += models.UTF16Length(text)
	}
	receipt := models.BodyAppendReceipt{
		ID:        models.NewID(),
		Location:  location,
		Text:      text,
		CreatedAt: models.Now(),
	}
	payload.BodyAppendReceipts = append(payload.BodyAppendReceipts, receipt)
	payload.LastBodyAppendUndo = &receipt
	payload.LastBodyAppendRedo = nil
	return receipt
}

// UndoBodyAppendReceipt updates SceneBoundaryOffset and receipt history after
// removing a previously inserted span from the manuscript body.
func UndoBodyAppendReceipt(payload *models.ProjectPayload, receipt *models.BodyAppendReceipt) {
	if payload == nil || receipt == nil {
		return
	}
	if payload.SceneBoundaryOffset != nil && receipt.Location < *payload.SceneBoundaryOffset {
		next := max(*payload.SceneBoundaryOffset-models.UTF16Length(receipt.Text), 0)
		payload.SceneBoundaryOffset = &next
	}
	payload.LastBodyAppendUndo = nil
	payload.LastBodyAppendRedo = receipt
	for i, v := range slices.Backward(payload.BodyAppendReceipts) {
		if v.ID == receipt.ID {
			payload.BodyAppendReceipts = append(payload.BodyAppendReceipts[:i], payload.BodyAppendReceipts[i+1:]...)
			break
		}
	}
}

// RedoBodyAppendReceipt updates SceneBoundaryOffset and receipt history after
// restoring a previously undone insertion in the manuscript body.
func RedoBodyAppendReceipt(payload *models.ProjectPayload, receipt *models.BodyAppendReceipt) {
	if payload == nil || receipt == nil {
		return
	}
	if payload.SceneBoundaryOffset != nil && receipt.Location < *payload.SceneBoundaryOffset {
		*payload.SceneBoundaryOffset += models.UTF16Length(receipt.Text)
	}
	if !slices.ContainsFunc(payload.BodyAppendReceipts, func(item models.BodyAppendReceipt) bool {
		return item.ID == receipt.ID
	}) {
		payload.BodyAppendReceipts = append(payload.BodyAppendReceipts, *receipt)
	}
	payload.LastBodyAppendUndo = receipt
	payload.LastBodyAppendRedo = nil
}

// AppendUnique appends each item not already present in base.
func AppendUnique[T comparable](base []T, extra ...T) []T {
	for _, item := range extra {
		if !slices.Contains(base, item) {
			base = append(base, item)
		}
	}
	return base
}
