package app

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
	set := a.chatSelectionSet()
	a.chatSelection = true
	if s.messageIndex(messageID) >= 0 {
		set.Add(messageID)
	}
	a.Invalidate()
}

// exitChatSelection leaves the mode and drops the selection with it.
func (a *App) exitChatSelection() {
	set := a.chatSelected
	if !a.chatSelection && (set == nil || set.PeekLen() == 0) {
		return
	}
	a.chatSelection = false
	if set != nil {
		set.Clear()
	}
	a.Invalidate()
}

// chatSelectionSet lazily creates the reactive set shared by the transcript
// check boxes and the selection bar.
func (a *App) chatSelectionSet() *ui.Set[string] {
	if a.chatSelected == nil {
		a.chatSelected = ui.NewSet[string]()
	}
	return a.chatSelected
}

func (a *App) toggleChatMessage(id string) {
	a.chatSelectionSet().Toggle(id)
}

// allChatMessagesSelected reports whether every message in the book is marked,
// which is what turns the 全选 label into 取消全选.
func (a *App) allChatMessagesSelected(s *Session) bool {
	if len(s.Payload.Messages) == 0 {
		return false
	}
	set := a.chatSelected
	if set == nil {
		return false
	}
	for _, message := range s.Payload.Messages {
		if !set.Has(message.ID) {
			return false
		}
	}
	return true
}

func (a *App) toggleAllChatMessages(s *Session) {
	set := a.chatSelectionSet()
	if a.allChatMessagesSelected(s) {
		set.Clear()
		return
	}
	keys := make([]string, 0, len(s.Payload.Messages))
	for _, message := range s.Payload.Messages {
		keys = append(keys, message.ID)
	}
	set.Replace(keys...)
}

// selectedChatMessages lists the marked ids in conversation order, so deletion
// removes them from the top down and the indices the list is walking stay valid.
func (a *App) selectedChatMessages(s *Session) []string {
	set := a.chatSelected
	ids := make([]string, 0)
	if set == nil {
		return ids
	}
	ids = make([]string, 0, set.PeekLen())
	for _, message := range s.Payload.Messages {
		if set.PeekHas(message.ID) {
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
func (a *App) chatSelectionBox(id string) {
	c := ui.Current()
	box := clickableBase().Label("选择这条消息").Style(
		style.Width(24),
		style.Height(24),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Radius(RadiusTight),
		style.Background(style.Transparent),
		style.BorderWidth(0),
		style.BorderColor(style.Transparent),
		motionHover,
	)
	box.Children(func() {
		ui.Icon(func() *ui.SVG {
			if a.chatSelectionSet().Has(id) {
				return iconCheck
			}
			return iconCircle
		}).Style(
			style.Width(17),
			style.Height(17),
			deskStyle(c, func(p palette) style.Attr {
				color := p.InkTertiary
				if a.chatSelectionSet().Has(id) {
					color = p.Accent
				}
				return style.Of(
					style.TextColor(color),
					style.GroupHover(style.TextColor(p.Ink)),
				)
			}),
		)
	})
	box.OnClick(func() {
		a.toggleChatMessage(id)
	})
}

// chatSelectionTextAction mirrors kit.TextAction with a reactive label, so the
// select-all toggle updates in place instead of remounting its button.
func chatSelectionTextAction[V ui.StringValue](label V) ui.Element {
	c := ui.Current()
	return ui.Button(label).Style(
		style.Cursor(style.CursorPointer),
		style.Height(ControlHeightSmall),
		style.Padding(0, Space2),
		style.Radius(RadiusTight),
		style.Background(style.Transparent),
		style.BorderWidth(0),
		style.BorderColor(style.Transparent),
		style.FontSize(TypeCaptionSize),
		style.FontWeight(500),
		style.Justify(style.Start),
		motionPress,
		deskStyle(c, func(p palette) style.Attr {
			return style.Of(
				style.TextColor(p.InkMuted),
				style.Hover(
					style.Background(p.Hover),
					style.TextColor(p.Ink),
				),
				style.Pressed(
					style.Background(p.Pressed),
					style.Scale(0.97),
				),
			)
		}),
	)
}

// chatSelectionBar replaces the composer while the mode is on. It keeps the
// composer's width and its raised sheet so the bar does not move the page.
func (a *App) chatSelectionBar(s *Session) {
	c := ui.Current()
	ui.Row().Style(
		style.Width(a.writerPaneWidth()),
		style.NoShrink(true),
		style.Justify(style.Center),
	).Children(func() {
		ui.Column().Style(
			style.Width(a.chatMeasureFor()),
			style.Padding(Space2, Space3, Space2, Space3),
		).Children(func() {
			bar := ui.Row().Style(
				style.Width(style.Fill),
				style.Height(ControlHeightLarge),
				style.Align(style.Center),
				style.Gap(Space2),
				style.Radius(RadiusSheet),
				style.Padding(Space1, Space3),
				deskCardStyle(c),
			)
			bar.Children(func() {
				selectAll := chatSelectionTextAction(func() string {
					if a.allChatMessagesSelected(s) {
						return "取消全选"
					}
					return "全选"
				})
				selectAll.OnClick(func() {
					a.toggleAllChatMessages(s)
				})
				ui.Text(func() string {
					return fmt.Sprintf("已选 %d 条", a.chatSelectionSet().Len())
				}).Style(
					style.FontSize(TypeSmallSize),
					style.FontFeatures("tnum"),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				)
				ui.Spacer().Style(style.Grow(1))
				a.chatSelectionDeleteButton(s)
				textAction("完成").OnClick(func() {
					a.exitChatSelection()
				})
			})
		})
	})
}

// chatSelectionDeleteButton is the bar's one destructive action. It stays flat
// while nothing is marked or a turn is streaming, so the bar cannot offer a
// deletion the session would refuse.
func (a *App) chatSelectionDeleteButton(s *Session) {
	c := ui.Current()
	disabled := func() bool {
		return a.chatSelectionSet().Len() == 0 || s.Streaming
	}
	buttonStyle := []style.Attr{
		style.Cursor(style.CursorPointer),
		style.Height(ControlHeightSmall),
		style.Padding(0, Space3),
		style.Radius(RadiusTight),
		style.FontSize(TypeCaptionSize),
		style.FontWeight(600),
		motionPress,
	}
	buttonStyle = append(buttonStyle, deskStyle(c, func(p palette) style.Attr {
		if disabled() {
			return style.Of(
				style.Background(p.Hover),
				style.TextColor(p.InkTertiary),
			)
		}
		return style.Of(
			style.Background(p.Danger),
			style.TextColor(p.OnAccent),
			style.Hover(style.Background(p.Danger.Alpha(0.88))),
		)
	}))
	button := ui.Button("删除").Style(buttonStyle...)
	button.OnClick(func() {
		if disabled() {
			return
		}
		a.confirmDeleteSelectedMessages(s)
	})
}
