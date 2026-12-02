package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// A turn's footer and menu controls live here: they are shared by both roles and
// carry no layout of their own beyond one 24 pt line.

// messageIconButton is one icon in a turn's footer: a quiet 24 pt target that
// only takes the row's ink when the pointer reaches it.
func (a *App) messageIconButton(c *ui.Context, ic *ui.SVG, label string, onClick func()) {
	p := deskPalette(c.Theme())
	button := clickableBase(c).Label(label).Size(24, 24).Center().Radius(RadiusTight).
		Background(ui.Transparent).Border(0, ui.Transparent).Transition(motionHover)
	color := p.InkTertiary
	if button.Hovered() {
		button.Background(p.Hover)
		color = p.Ink
	}
	button.Children(func() {
		ui.Icon(c, ic).Size(14, 14).TextColor(color)
	})
	if button.Clicked() {
		onClick()
	}
}

// userActionsMenu is the message menu under a user turn: the ⋯ that carries the
// actions an author reaches for occasionally, drawn like the icons beside it.
func (a *App) userActionsMenu(c *ui.Context, s *Session, message *models.ChatMessage) {
	a.messageMenuButton(c, "消息操作", func(m *ui.Menu) {
		if m.Item("撤回").Chosen() {
			a.withdrawMessage(s, message.ID)
		}
		label := "折叠为摘要…"
		if message.ContextModeValue() == models.MessageContextSummaryOnly {
			label = "编辑摘要…"
		}
		if m.Item(label).Chosen() {
			a.beginPrune(s, message.ID)
		}
		if message.ContextModeValue() == models.MessageContextNormal {
			if m.Item("不发给模型").Chosen() {
				s.setMessageContextMode(a, message.ID, models.MessageContextExcluded)
				a.Toast("已设为此条不发给模型")
			}
		} else if m.Item("恢复发送原文").Chosen() {
			s.setMessageContextMode(a, message.ID, models.MessageContextNormal)
			a.Toast("已恢复发送原文")
		}
		m.Separator()
		if m.Item("多选消息").Chosen() {
			a.beginChatSelection(s, message.ID)
		}
		if m.Item("删除消息").Danger().Chosen() {
			s.DeleteMessage(a, message.ID)
			a.Toast("已删除消息")
		}
	})
}

// messageMenuButton is one 24 pt three-dot button that opens a menu. The dots
// are drawn, not typed: a text ellipsis sits on a different baseline from the
// icons beside it and wraps its own chevron into the row.
func (a *App) messageMenuButton(c *ui.Context, label string, build func(m *ui.Menu)) {
	p := deskPalette(c.Theme())
	button := clickableBase(c).Label(label).Size(24, 24).Center().Radius(RadiusTight).
		Background(ui.Transparent).Border(0, ui.Transparent).Transition(motionHover)
	color := p.InkTertiary
	if button.Hovered() {
		button.Background(p.Hover)
		color = p.Ink
	}
	button.Children(func() {
		ui.Icon(c, iconMore).Size(14, 14).TextColor(color)
	})
	button.Menu(build)
}
