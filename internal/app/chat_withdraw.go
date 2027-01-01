package app

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/revision"
	"frthink/internal/core/taskrun"
	"frthink/internal/engine/runtime"
	"frthink/internal/kit"
)

// rollbackTo cuts the conversation back to the instruction that produced a reply: the
// instruction goes back into the composer and everything from it on is removed. The
// writer offers this as 回退到此 and answers with 「已回退指令，指令已放回输入框」.
func (c *writerController) rollbackTo(s *Session, messageID string) {
	a := c.app
	if s == nil || s.Streaming {
		return
	}
	index := runtime.MessageIndex(&s.Payload, messageID)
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
	removed, at := runtime.WithdrawFrom(&s.Payload, messageID)
	if len(removed) == 0 {
		return
	}
	s.withdrawn = &withdrawnTurns{
		projectID: s.Project.ID,
		index:     at,
		messages:  removed,
		draft:     s.draftText(),
		text:      draft,
	}
	if restored {
		s.setDraft(draft)
		s.Payload.ComposerDraft = draft
	}
	s.scheduleSave(a)
	bumpRevSignal(a, &s.chatRev)
	if restored {
		a.Toast("已回退指令，指令已放回输入框")
		return
	}
	a.Toast("已删除此气泡及后续对话")
}

// withdrawUndoRow offers the withdrawn dialog back above the composer as a desktop
// undo prompt after 撤回. It draws nothing when there is nothing to restore.
func (c *writerController) withdrawUndoRow(s *Session) {
	ctx := ui.Current()
	pending := s.withdrawn
	if pending == nil || pending.projectID != s.Project.ID {
		return
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(Space2, Space3),
		style.Gap(Space2),
		style.Align(style.Center),
		style.Background(kit.DeskColor(ctx, func(p palette) style.Color { return p.Field })),
	).Children(func() {
		ui.Text("已撤回一段对话").Style(
			style.FontSize(TypeCaptionSize),
			style.LineHeight(TypeCaptionLine),
			style.Grow(1),
			style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
		)
		kit.TextAction("撤销").OnClick(func() {
			c.undoWithdraw(s)
		})
	})
}

// withdrawnTurns is the stretch of dialog a withdrawal removed, kept so the author
// can take it back. The desktop shows an undo prompt after 撤回 as a row above the
// composer. The story graph travels with it, because withdrawing a turn also drops
// the beats it produced.
type withdrawnTurns struct {
	projectID string
	index     int
	messages  []models.ChatMessage
	draft     string
	text      string
}

// withdrawMessage removes a turn and every turn after it, refills the composer with
// the instruction that was withdrawn, and remembers what it removed.
func (c *writerController) withdrawMessage(s *Session, messageID string) {
	a := c.app
	if s == nil || s.Streaming {
		return
	}
	index := runtime.MessageIndex(&s.Payload, messageID)
	if index < 0 {
		return
	}
	text := s.Payload.Messages[index].Content()
	previousDraft := s.draftText()
	removed, at := runtime.WithdrawFrom(&s.Payload, messageID)
	if len(removed) == 0 {
		return
	}
	s.setDraft(text)
	s.Payload.ComposerDraft = text
	s.withdrawn = &withdrawnTurns{
		projectID: s.Project.ID,
		index:     at,
		messages:  removed,
		draft:     previousDraft,
		text:      text,
	}
	s.scheduleSave(a)
	bumpRevSignal(a, &s.chatRev)
	a.Toast("已撤回指令")
}

// undoWithdraw puts the withdrawn stretch back, and restores the draft the composer
// held before, unless the author has already typed over the withdrawn text.
func (c *writerController) undoWithdraw(s *Session) {
	a := c.app
	if s == nil {
		return
	}
	pending := s.withdrawn
	if pending == nil || pending.projectID != s.Project.ID {
		return
	}
	runtime.RestoreMessages(&s.Payload, pending.messages, pending.index)
	if s.draftText() == pending.text {
		s.setDraft(pending.draft)
		s.Payload.ComposerDraft = pending.draft
	}
	s.withdrawn = nil
	s.scheduleSave(a)
	bumpRevSignal(a, &s.chatRev)
	a.Toast("已恢复对话")
}

func (c *writerController) failRevisionStart(message string) {
	c.rev.errorText = message
	bumpRevSignal(c.app, &c.writerControlsRev)
}

func (c *writerController) reportRevisionProgress(run uint64, progress runtime.BubbleRevisionProgress) {
	a := c.app
	st := c.rev
	a.Update(func() {
		if !st.task.Current(run) {
			return
		}
		st.done = progress.Done
		st.total = progress.Total
		st.label = progress.Label
		a.tasks.Progress(taskrun.KindBubbleRevision, run, progress.Done, progress.Total, progress.Label, "")
		bumpRevSignal(a, &c.writerControlsRev)
	})
}

func (c *writerController) finishRevision(outcome slotTaskResult[revision.Result]) {
	a := c.app
	st := c.rev
	if !outcome.Current {
		return
	}
	st.running = false
	if outcome.Canceled {
		a.tasks.Cancel(taskrun.KindBubbleRevision, outcome.Run)
		bumpRevSignal(a, &c.writerControlsRev)
		return
	}
	res := outcome.Value
	if outcome.Err != nil {
		st.errorText = res.Error
		if st.errorText == "" {
			st.errorText = outcome.Err.Error()
		}
		a.tasks.Fail(taskrun.KindBubbleRevision, outcome.Run, st.errorText)
		bumpRevSignal(a, &c.writerControlsRev)
		return
	}
	st.applyResult(res)
	a.tasks.Complete(taskrun.KindBubbleRevision, outcome.Run, fmt.Sprintf("发现 %d 处建议", len(res.Diff)))
	bumpRevSignal(a, &c.writerControlsRev)
}

func (st *revisionState) beginRun(content string, versionIndex int) {
	st.versionIndex = versionIndex
	st.contentHash = revision.ContentFingerprint(content)
	st.running = true
	st.errorText = ""
	st.result = nil
	st.selectedOps = nil
	st.done = 0
	st.total = 0
	st.label = "正在分句并准备只读参考…"
}

func (st *revisionState) applyResult(result revision.Result) {
	st.result = &result
	st.selectedOps = make(map[string]bool, len(result.Diff))
	for _, diff := range result.Diff {
		st.selectedOps[diff.SentenceID] = true
	}
}
