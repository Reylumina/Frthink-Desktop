package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

// confirmState holds the in-window confirmation dialog's message and action.
type confirmSpec struct {
	title       string
	message     string
	destructive bool
}

type confirmState struct {
	confirmOpen    *ui.Signal[bool]
	confirmSpecSig *ui.Signal[confirmSpec]
	// confirmTitle, confirmMessage and confirmDestructive mirror the active
	// spec for callers outside the dialog body.
	confirmTitle       string
	confirmMessage     string
	confirmDestructive bool
	confirmAccept      func()
}

func (a *App) confirmSpecSignal() *ui.Signal[confirmSpec] {
	if a.confirmSpecSig == nil {
		a.confirmSpecSig = ui.NewSignal(confirmSpec{})
	}
	return a.confirmSpecSig
}

// askConfirm opens an in-window confirmation instead of the platform message
// box, so destructive actions keep the app's type and spacing.
func (a *App) askConfirm(title, message string, destructive bool, accept func()) {
	a.confirmTitle = title
	a.confirmMessage = message
	a.confirmDestructive = destructive
	a.confirmAccept = accept
	a.confirmSpecSignal().Set(confirmSpec{
		title:       title,
		message:     message,
		destructive: destructive,
	})
	if a.confirmOpen.Peek() {
		return
	}
	writeSignal(a, a.confirmOpen, true)
}

func (a *App) confirmView() {
	c := ui.Current()
	spec := a.confirmSpecSignal()
	ui.Text(func() string { return spec.Get().title }).Style(style.FontSize(TypeHeadingSize), style.FontWeight(600))
	ui.Text(func() string { return spec.Get().message }).Style(
		style.FontSize(TypeSmallSize),
		style.LineHeight(TypeSmallLine),
		style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		style.MaxLines(4),
	)
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Justify(style.End)).Children(func() {
		kit.QuietButton("取消").Style(style.Height(ControlHeightLarge)).OnClick(func() {
			writeSignal(a, a.confirmOpen, false)
		})
		accept := func() {
			accept := a.confirmAccept
			writeSignal(a, a.confirmOpen, false)
			a.confirmAccept = nil
			if accept != nil {
				accept()
			}
			a.Invalidate()
		}
		ui.Show(func() bool { return spec.Get().destructive }, func() {
			kit.DangerButton("删除").OnClick(accept)
		}, func() {
			kit.PrimaryButton("确定").OnClick(accept)
		})
	})
}
