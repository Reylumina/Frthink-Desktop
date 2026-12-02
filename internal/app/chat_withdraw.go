package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// rollbackTo cuts the conversation back to the instruction that produced a reply: the
// instruction goes back into the composer and everything from it on is removed. iOS
// offers this as 回退到此 and answers with 「已回退指令，指令已放回输入框」.
func (a *App) rollbackTo(s *Session, messageID string) {
	if s == nil || s.Streaming {
		return
	}
	index := s.messageIndex(messageID)
	if index < 0 {
		return
	}
	cut := index
	draft := ""
	restored := false
	for earlier := index - 1; earlier >= 0; earlier-- {
		if s.Payload.Messages[earlier].Role == models.RoleUser {
			cut = earlier
			draft = s.Payload.Messages[earlier].Content()
			restored = true
			break
		}
	}
	messageID = s.Payload.Messages[cut].ID
	removed, at := s.WithdrawFrom(messageID)
	if len(removed) == 0 {
		return
	}
	a.withdrawn = &withdrawnTurns{
		projectID: s.Project.ID,
		index:     at,
		messages:  removed,
		draft:     s.Draft,
		text:      draft,
		graph:     s.snapshotGraphForUndo(),
	}
	if restored {
		s.Draft = draft
		s.Payload.ComposerDraft = draft
	}
	s.scheduleSave(a)
	if restored {
		a.Toast("已回退指令，指令已放回输入框")
		return
	}
	a.Toast("已删除此气泡及后续对话")
}

// withdrawUndoRow offers the withdrawn dialog back above the composer, the way iOS
// shows an undo prompt after 撤回. It draws nothing when there is nothing to restore.
func (a *App) withdrawUndoRow(c *ui.Context, s *Session) {
	pending := a.withdrawn
	if pending == nil || pending.projectID != s.Project.ID {
		return
	}
	p := deskPalette(c.Theme())
	ui.Row(c).FillWidth().Padding(Space2, Space3).Gap(Space2).AlignItems(ui.Center).
		Background(p.Field).Children(func() {
		ui.Text(c, "已撤回一段对话").FontSize(TypeCaptionSize).LineHeight(TypeCaptionLine).
			TextColor(p.InkMuted).Grow(1)
		if textAction(c, "撤销").Clicked() {
			a.undoWithdraw(s)
		}
	})
}

// withdrawnTurns is the stretch of dialog a withdrawal removed, kept so the author
// can take it back. iOS shows an undo prompt after 撤回; the desktop keeps the same
// offer as a row above the composer. The story graph travels with it, because
// withdrawing a turn also drops the beats it produced.
type withdrawnTurns struct {
	projectID string
	index     int
	messages  []models.ChatMessage
	draft     string
	text      string
	graph     *narrative.StoryGraph
}

// withdrawMessage removes a turn and every turn after it, refills the composer with
// the instruction that was withdrawn, and remembers what it removed.
func (a *App) withdrawMessage(s *Session, messageID string) {
	if s == nil || s.Streaming {
		return
	}
	index := s.messageIndex(messageID)
	if index < 0 {
		return
	}
	text := s.Payload.Messages[index].Content()
	previousDraft := s.Draft
	removed, at := s.WithdrawFrom(messageID)
	if len(removed) == 0 {
		return
	}
	s.Draft = text
	s.Payload.ComposerDraft = text
	a.withdrawn = &withdrawnTurns{
		projectID: s.Project.ID,
		index:     at,
		messages:  removed,
		draft:     previousDraft,
		text:      text,
		graph:     s.snapshotGraphForUndo(),
	}
	s.pruneNarrativeForMessages(a, removed)
	s.scheduleSave(a)
	a.Toast("已撤回指令")
}

// undoWithdraw puts the withdrawn stretch back, and restores the draft the composer
// held before, unless the author has already typed over the withdrawn text.
func (a *App) undoWithdraw(s *Session) {
	pending := a.withdrawn
	if s == nil || pending == nil || pending.projectID != s.Project.ID {
		return
	}
	s.RestoreMessages(pending.messages, pending.index)
	s.restoreGraphAfterUndo(a, pending.graph)
	if s.Draft == pending.text {
		s.Draft = pending.draft
		s.Payload.ComposerDraft = pending.draft
	}
	a.withdrawn = nil
	s.scheduleSave(a)
	a.Toast("已恢复对话")
}
