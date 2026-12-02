package app

import "github.com/egoist/mygo/ui"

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
	t := c.Theme()
	p := deskPalette(t)
	panel := ui.Column(c).Width(420).Gap(Space4).Transition(ui.ElementTransition{
		Animation: &springSheet, Colors: true, Position: true,
		Enter: &ui.Motion{Y: 8, Opacity: 0},
	})
	panel.Children(func() {
		ui.Text(c, a.confirmTitle).FontSize(TypeHeadingSize).FontWeight(600)
		ui.Text(c, a.confirmMessage).FontSize(TypeSmallSize).LineHeight(TypeSmallLine).
			TextColor(p.InkMuted).MaxLines(4)
		ui.Row(c).FillWidth().Gap(Space2).Justify(ui.End).Children(func() {
			cancel := ui.Button(c, "取消").Height(ControlHeightLarge).Padding(0, Space3).Radius(RadiusControl).
				Background(ui.Transparent).Border(0, ui.Transparent).
				TextColor(p.InkMuted).FontSize(TypeSmallSize).Transition(motionPress)
			if cancel.Hovered() {
				cancel.TextColor(p.Ink)
			}
			if cancel.Clicked() {
				a.confirmOpen = false
			}
			label := "确定"
			if a.confirmDestructive {
				label = "删除"
			}
			button := ui.Button(c, label).Height(ControlHeightLarge).Padding(0, Space4).Radius(RadiusControl).
				FontSize(TypeUISize).FontWeight(600).Transition(motionPress)
			if a.confirmDestructive {
				button.Background(p.Danger).TextColor(p.OnAccent)
				if button.Hovered() {
					button.Background(p.Danger.Alpha(0.88))
				}
			} else {
				button.Background(p.Accent).TextColor(p.OnAccent)
				if button.Hovered() {
					button.Background(p.AccentHover)
				}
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
