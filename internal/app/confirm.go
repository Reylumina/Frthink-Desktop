package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

// confirmState holds the in-window confirmation dialog's message and action.
type confirmState struct {
	confirmOpen        *ui.Signal[bool]
	confirmTitle       string
	confirmMessage     string
	confirmDestructive bool
	confirmAccept      func()
}

// askConfirm opens an in-window confirmation instead of the platform message
// box, so destructive actions keep the app's type and spacing.
func (a *App) askConfirm(title, message string, destructive bool, accept func()) {
	a.confirmTitle = title
	a.confirmMessage = message
	a.confirmDestructive = destructive
	a.confirmAccept = accept
	if a.confirmOpen.Peek() {
		a.invalidateDialogs()
		return
	}
	writeSignal(a, a.confirmOpen, true)
}

func (a *App) confirmView() {
	c := ui.Current()
	ui.Text(a.confirmTitle).Style(style.FontSize(TypeHeadingSize), style.FontWeight(600))
	ui.Text(a.confirmMessage).Style(
		style.FontSize(TypeSmallSize),
		style.LineHeight(TypeSmallLine),
		style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		style.MaxLines(4),
	)
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Justify(style.End)).Children(func() {
		kit.QuietButton("取消").Style(style.Height(ControlHeightLarge)).OnClick(func() {
			writeSignal(a, a.confirmOpen, false)
		})
		label := "确定"
		var button ui.Element
		if a.confirmDestructive {
			label = "删除"
			button = kit.DangerButton(label)
		} else {
			button = kit.PrimaryButton(label)
		}
		button.OnClick(func() {
			accept := a.confirmAccept
			writeSignal(a, a.confirmOpen, false)
			a.confirmAccept = nil
			if accept != nil {
				accept()
			}
			a.Invalidate()
		})
	})
}
