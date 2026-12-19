package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

// Multi-select on the transcript: the author marks several turns and deletes
// them in one step, which iOS offers through WriterSelectionBar. While the mode
// is on the composer gives its place to a selection bar and each turn shows a
// check box in place of its footer actions.
//
// The mode is a view state, not payload state: it is not saved, and it ends when
// the author finishes, sends, or deletes what was selected.

// beginChatSelection opens the mode with the turn whose menu was used already
// marked, so the first click after the menu does not land on an empty set.
func (a *App) beginChatSelection(s *Session, messageID string) {
	if a.chatSelected == nil {
		a.chatSelected = map[string]bool{}
	}
	a.chatSelection = true
	if s.messageIndex(messageID) >= 0 {
		a.chatSelected[messageID] = true
	}
	a.Invalidate()
}

// exitChatSelection leaves the mode and drops the selection with it.
func (a *App) exitChatSelection() {
	if !a.chatSelection && len(a.chatSelected) == 0 {
		return
	}
	a.chatSelection = false
	a.chatSelected = nil
	a.Invalidate()
}

func (a *App) toggleChatMessage(id string) {
	if a.chatSelected == nil {
		a.chatSelected = map[string]bool{}
	}
	if a.chatSelected[id] {
		delete(a.chatSelected, id)
	} else {
		a.chatSelected[id] = true
	}
	a.Invalidate()
}

// allChatMessagesSelected reports whether every message in the book is marked,
// which is what turns the 全选 label into 取消全选.
func (a *App) allChatMessagesSelected(s *Session) bool {
	if len(s.Payload.Messages) == 0 {
		return false
	}
	for _, message := range s.Payload.Messages {
		if !a.chatSelected[message.ID] {
			return false
		}
	}
	return true
}

func (a *App) toggleAllChatMessages(s *Session) {
	if a.allChatMessagesSelected(s) {
		a.chatSelected = nil
	} else {
		a.chatSelected = make(map[string]bool, len(s.Payload.Messages))
		for _, message := range s.Payload.Messages {
			a.chatSelected[message.ID] = true
		}
	}
	a.Invalidate()
}

// selectedChatMessages lists the marked ids in conversation order, so deletion
// removes them from the top down and the indices the list is walking stay valid.
func (a *App) selectedChatMessages(s *Session) []string {
	ids := make([]string, 0, len(a.chatSelected))
	for _, message := range s.Payload.Messages {
		if a.chatSelected[message.ID] {
			ids = append(ids, message.ID)
		}
	}
	return ids
}

// confirmDeleteSelectedMessages asks before removing the marked turns. The body
// says the manuscript is untouched, the way the iOS confirmation does: deleting
// a conversation turn must never read as deleting prose.
func (a *App) confirmDeleteSelectedMessages(s *Session) {
	ids := a.selectedChatMessages(s)
	if len(ids) == 0 {
		return
	}
	message := "这些消息以及它们在对话里的位置都会消失，正文不受影响，且无法恢复。"
	if len(ids) == 1 {
		message = "这条消息以及它在对话里的位置都会消失，正文不受影响，且无法恢复。"
	}
	a.askConfirm(fmt.Sprintf("删除 %d 条消息？", len(ids)), message, true, func() {
		for _, id := range ids {
			s.DeleteMessage(a, id)
		}
		a.exitChatSelection()
		a.Toast(fmt.Sprintf("已删除 %d 条消息", len(ids)))
	})
}

// chatSelectionBox is one turn's check box, drawn at the row's leading edge.
func (a *App) chatSelectionBox(c *ui.Context, id string) {
	p := deskPalette(c.Theme())
	selected := a.chatSelected[id]
	box := clickableBase(c).Label("选择这条消息").Size(24, 24).Center().
		Radius(RadiusTight).Background(ui.Transparent).Border(0, ui.Transparent).
		Transition(motionHover)
	color := p.InkTertiary
	if selected {
		color = p.Accent
	} else if box.Hovered() {
		color = p.Ink
	}
	box.Children(func() {
		glyph := iconCircle
		if selected {
			glyph = iconCheck
		}
		ui.Icon(c, glyph).Size(17, 17).TextColor(color)
	})
	if box.Clicked() {
		a.toggleChatMessage(id)
	}
}

// chatSelectionBar replaces the composer while the mode is on. It keeps the
// composer's width and its raised sheet so the bar does not move the page.
func (a *App) chatSelectionBar(c *ui.Context, s *Session) {
	p := deskPalette(c.Theme())
	ui.Row(c).FillWidth().Shrink(0).Width(a.writerPaneWidth(c)).Justify(ui.Center).Children(func() {
		ui.Column(c).Width(a.chatMeasureFor(c)).Padding(Space2, Space3, Space2, Space3).Children(func() {
			bar := ui.Row(c).FillWidth().Height(ControlHeightLarge).AlignItems(ui.Center).Gap(Space2).
				Background(p.Sheet).Radius(RadiusSheet).
				Padding(Space1, Space3)
			bar = kit.ElevateCard(bar, p, c.Theme().Dark)
			bar.Border(1, p.Rule)
			bar.Children(func() {
				label := "全选"
				if a.allChatMessagesSelected(s) {
					label = "取消全选"
				}
				if textAction(c, label).Clicked() {
					a.toggleAllChatMessages(s)
				}
				ui.Text(c, fmt.Sprintf("已选 %d 条", len(a.chatSelected))).
					FontSize(TypeSmallSize).TextColor(p.InkMuted).FontFeatures("tnum")
				ui.Spacer(c).Grow(1)
				a.chatSelectionDeleteButton(c, s, p)
				if textAction(c, "完成").Clicked() {
					a.exitChatSelection()
				}
			})
		})
	})
}

// chatSelectionDeleteButton is the bar's one destructive action. It stays flat
// while nothing is marked or a turn is streaming, so the bar cannot offer a
// deletion the session would refuse.
func (a *App) chatSelectionDeleteButton(c *ui.Context, s *Session, p palette) {
	button := ui.Button(c, "删除").Cursor(ui.CursorPointer).Height(ControlHeightSmall).Padding(0, Space3).
		Radius(RadiusTight).FontSize(TypeCaptionSize).FontWeight(600).Transition(motionPress)
	if len(a.chatSelected) == 0 || s.Streaming {
		button.Background(p.Hover).TextColor(p.InkTertiary)
		return
	}
	button.Background(p.Danger).TextColor(p.OnAccent)
	if button.Hovered() {
		button.Background(p.Danger.Alpha(0.88))
	}
	if button.Clicked() {
		a.confirmDeleteSelectedMessages(s)
	}
}
