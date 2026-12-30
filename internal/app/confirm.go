package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

// confirmSpec holds the in-window confirmation dialog's message and severity.
type confirmSpec struct {
	title       string
	message     string
	destructive bool
}

// confirmController holds the in-window confirmation dialog's message and action.
type confirmController struct {
	app     *App
	open    *ui.Signal[bool]
	specSig ui.Signal[confirmSpec]
	accept  func()
}

func newConfirmController(a *App) *confirmController {
	return &confirmController{
		app:  a,
		open: ui.NewSignal(false),
	}
}

func (c *confirmController) specSignal() *ui.Signal[confirmSpec] { return &c.specSig }

func (c *confirmController) clear() {
	writeSignal(c.app, c.open, false)
	c.accept = nil
}

// ask opens an in-window confirmation instead of the platform message box, so
// destructive actions keep the app's type and spacing.
func (c *confirmController) ask(title, message string, destructive bool, accept func()) {
	c.accept = accept
	c.specSignal().Set(confirmSpec{
		title:       title,
		message:     message,
		destructive: destructive,
	})
	if c.open.Peek() {
		return
	}
	writeSignal(c.app, c.open, true)
}

func (c *confirmController) view() {
	ctx := ui.Current()
	spec := c.specSignal()
	ui.Text(func() string { return spec.Get().title }).Style(style.FontSize(TypeHeadingSize), style.FontWeight(600))
	ui.Text(func() string { return spec.Get().message }).Style(
		style.FontSize(TypeSmallSize),
		style.LineHeight(TypeSmallLine),
		style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
		style.MaxLines(4),
	)
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Justify(style.End)).Children(func() {
		kit.QuietButton("取消").Style(style.Height(ControlHeightLarge)).OnClick(func() {
			writeSignal(c.app, c.open, false)
		})
		accept := func() {
			run := c.accept
			writeSignal(c.app, c.open, false)
			c.accept = nil
			if run != nil {
				run()
			}
			c.app.Invalidate()
		}
		ui.Show(func() bool { return spec.Get().destructive }, func() {
			kit.DangerButton("删除").OnClick(accept)
		}, func() {
			kit.PrimaryButton("确定").OnClick(accept)
		})
	})
}

func (c *confirmController) confirmDelete(message string, accept func()) {
	c.ask("确认删除", message, true, accept)
}
