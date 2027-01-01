package app

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/engine/runtime"
	"frthink/internal/kit"
)

// Multi-select on the transcript: the author marks several turns and deletes
// them in one step. While the mode is on the composer gives its place to a
// selection bar and each turn shows a check box in place of its footer actions.
//
// The mode is a view state, not payload state: it is not saved, and it ends when
// the author finishes, sends, or deletes what was selected.

// beginChatSelection opens the mode with the turn whose menu was used already
// marked, so the first click after the menu does not land on an empty set.
func (c *writerController) beginChatSelection(s *Session, messageID string) {
	a := c.app
	set := c.chatSelectionSet(s)
	s.chatSelection = true
	if runtime.MessageIndex(&s.Payload, messageID) >= 0 {
		set.Add(messageID)
	}
	bumpRevSignal(a, &s.chatRev)
}

// exitChatSelection leaves the mode and drops the selection with it.
func clearChatSelection(s *Session) {
	if s == nil {
		return
	}
	s.chatSelection = false
	if s.chatSelected != nil {
		s.chatSelected.Clear()
	}
}

func (c *writerController) exitChatSelection(s *Session) {
	if s == nil {
		return
	}
	a := c.app
	set := s.chatSelected
	if !s.chatSelection && (set == nil || set.PeekLen() == 0) {
		return
	}
	clearChatSelection(s)
	bumpRevSignal(a, &s.chatRev)
}

// chatSelectionSet lazily creates the reactive set shared by the transcript
// check boxes and the selection bar.
func (c *writerController) chatSelectionSet(s *Session) *ui.Set[string] {
	if s.chatSelected == nil {
		s.chatSelected = ui.NewSet[string]()
	}
	return s.chatSelected
}

func (c *writerController) toggleChatMessage(s *Session, id string) {
	c.chatSelectionSet(s).Toggle(id)
}

// allChatMessagesSelected reports whether every message in the book is marked,
// which is what turns the 全选 label into 取消全选.
func (c *writerController) allChatMessagesSelected(s *Session) bool {
	if len(s.Payload.Messages) == 0 {
		return false
	}
	set := s.chatSelected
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

func (c *writerController) toggleAllChatMessages(s *Session) {
	set := c.chatSelectionSet(s)
	if c.allChatMessagesSelected(s) {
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
func (c *writerController) selectedChatMessages(s *Session) []string {
	set := s.chatSelected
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

// confirmDeleteSelected asks before removing the marked turns. The body says the
// manuscript is untouched: deleting a conversation turn must never read as deleting
// prose.
func (c *writerController) confirmDeleteSelected(s *Session) {
	a := c.app
	ids := c.selectedChatMessages(s)
	if len(ids) == 0 {
		return
	}
	message := "这些消息以及它们在对话里的位置都会消失，正文不受影响，且无法恢复。"
	if len(ids) == 1 {
		message = "这条消息以及它在对话里的位置都会消失，正文不受影响，且无法恢复。"
	}
	a.confirm.ask(fmt.Sprintf("删除 %d 条消息？", len(ids)), message, true, func() {
		for _, id := range ids {
			s.DeleteMessage(a, id)
		}
		c.exitChatSelection(s)
		a.Toast(fmt.Sprintf("已删除 %d 条消息", len(ids)))
	})
}

// chatSelectionBox is one turn's check box, drawn at the row's leading edge.
func (c *writerController) chatSelectionBox(s *Session, id string) {
	ctx := ui.Current()
	box := kit.Clickable().Label("选择这条消息").Style(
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
			if c.chatSelectionSet(s).Has(id) {
				return iconCheck
			}
			return iconCircle
		}).Style(
			style.Width(17),
			style.Height(17),
			kit.DeskStyle(ctx, func(p palette) style.Attr {
				color := p.InkTertiary
				if c.chatSelectionSet(s).Has(id) {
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
		c.toggleChatMessage(s, id)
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
		kit.DeskStyle(c, func(p palette) style.Attr {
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
func (c *writerController) chatSelectionBar(s *Session) {
	ctx := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.NoShrink(true),
		style.Justify(style.Center),
	).Children(func() {
		ui.Column().Style(
			style.Width(func() float32 { return c.chatMeasureFor() }),
			style.Padding(Space2, Space3, Space2, Space3),
		).Children(func() {
			bar := ui.Row().Style(
				style.Width(style.Fill),
				style.Height(ControlHeightLarge),
				style.Align(style.Center),
				style.Gap(Space2),
				style.Radius(RadiusSheet),
				style.Padding(Space1, Space3),
				kit.DeskCardStyle(ctx),
			)
			bar.Children(func() {
				selectAll := chatSelectionTextAction(func() string {
					if c.allChatMessagesSelected(s) {
						return "取消全选"
					}
					return "全选"
				})
				selectAll.OnClick(func() {
					c.toggleAllChatMessages(s)
				})
				ui.Text(func() string {
					return fmt.Sprintf("已选 %d 条", c.chatSelectionSet(s).Len())
				}).Style(
					style.FontSize(TypeSmallSize),
					style.FontFeatures("tnum"),
					style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
				)
				ui.Spacer().Style(style.Grow(1))
				c.chatSelectionDeleteButton(s)
				kit.TextAction("完成").OnClick(func() {
					c.exitChatSelection(s)
				})
			})
		})
	})
}

// chatSelectionDeleteButton is the bar's one destructive action. It stays flat
// while nothing is marked or a turn is streaming, so the bar cannot offer a
// deletion the session would refuse.
func (c *writerController) chatSelectionDeleteButton(s *Session) {
	ctx := ui.Current()
	disabled := func() bool {
		return c.chatSelectionSet(s).Len() == 0 || s.Streaming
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
	buttonStyle = append(buttonStyle, kit.DeskStyle(ctx, func(p palette) style.Attr {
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
		c.confirmDeleteSelected(s)
	})
}
