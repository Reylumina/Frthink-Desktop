package app

import "github.com/egoist/mygo/ui"

// scrollFade softens the two edges of a scroll container. MyGo's
// MaskLinearGradient masks the container and everything it draws, so the first
// and last lines fade into the page instead of ending at a hard rectangle. The
// stops are fractions of the container's height; at a 700 DIP pane a 0.025
// band is about 18 DIP, enough to read as a fade without dimming a line that
// sits at rest. The mask is paint-only, so the pointer still reaches the rows.
func scrollFade(e ui.Element) ui.Element {
	black := ui.RGB(0, 0, 0)
	return e.MaskLinearGradient(ui.LinearGradient{
		Angle: 180,
		Stops: []ui.GradientStop{
			{Color: ui.Transparent, At: 0},
			{Color: black, At: 0.025},
			{Color: black, At: 0.975},
			{Color: ui.Transparent, At: 1},
		},
	})
}
