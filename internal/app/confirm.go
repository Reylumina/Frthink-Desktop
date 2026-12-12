package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

// askConfirm opens an in-window confirmation instead of the platform message
// box, so destructive actions keep the app's type and spacing.
func (a *App) askConfirm(title, message string, destructive bool, accept func()) {
	a.confirmTitle = title
	a.confirmMessage = message
	a.confirmDestructive = destructive
	a.confirmAccept = accept
	a.confirmOpen = true
	a.Invalidate()
}

func (a *App) confirmView(c *ui.Context) {
	p := deskPalette(c.Theme())
	kit.ModalShell(c, &a.confirmOpen, 420, func() {
		ui.Text(c, a.confirmTitle).FontSize(TypeHeadingSize).FontWeight(600)
		ui.Text(c, a.confirmMessage).FontSize(TypeSmallSize).LineHeight(TypeSmallLine).
			TextColor(p.InkMuted).MaxLines(4)
		ui.Row(c).FillWidth().Gap(Space2).Justify(ui.End).Children(func() {
			if kit.QuietButton(c, "取消").Height(ControlHeightLarge).Clicked() {
				a.confirmOpen = false
			}
			label := "确定"
			var button ui.Element
			if a.confirmDestructive {
				label = "删除"
				button = kit.DangerButton(c, label)
			} else {
				button = kit.PrimaryButton(c, label)
			}
			if button.Clicked() {
				accept := a.confirmAccept
				a.confirmOpen = false
				a.confirmAccept = nil
				if accept != nil {
					accept()
				}
			}
		})
	})
}
