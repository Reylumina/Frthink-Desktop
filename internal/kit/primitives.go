package kit

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// HairlineRule draws a 1 pt horizontal divider using the active theme's Rule color.
func HairlineRule(c *ui.Context) {
	p := design.For(c.Theme())
	ui.Box(c).FillWidth().Height(1).Background(p.Rule.Alpha(0.75))
}

// VerticalRule draws a 1 pt vertical divider using the active theme's Rule color.
func VerticalRule(c *ui.Context) {
	p := design.For(c.Theme())
	ui.Box(c).Width(1).FillHeight().Background(p.Rule.Alpha(0.75))
}

// KbdChip renders a tactile keycap for shortcut hints.
func KbdChip(c *ui.Context, key string) {
	p := design.For(c.Theme())
	ui.Box(c).Padding(2, 6).Radius(design.RadiusMark).
		Background(p.Field).Border(1, p.Rule.Alpha(0.85)).
		InsetShadow(0, 1, 0, 0, p.Rim).Children(func() {
		ui.Text(c, key).FontSize(design.TypeCaptionSize).FontWeight(500).
			FontFeatures("tnum").TextColor(p.InkMuted)
	})
}

// StatusPill renders a non-interactive 24 DIP capsule badge with tabular numerals.
func StatusPill(c *ui.Context, label string, color ui.Color) {
	t := c.Theme()
	ui.Box(c).Height(24).Padding(0, design.Space2).Radius(design.RadiusPill).
		Background(t.Surface).Border(1, t.Border).Shrink(0).
		Transition(MotionSurface).Center().Children(func() {
		ui.Text(c, label).FontSize(design.TypeCaptionSize).TextColor(color).
			FontFeatures("tnum").MaxLines(1)
	})
}

// CardMaterial returns the shared raised card column: p.Sheet, RadiusSheet,
// 1 pt hairline border, top specular rim, and light-mode-only elevation.
func CardMaterial(c *ui.Context) ui.Element {
	t := c.Theme()
	p := design.For(t)
	card := ui.Column(c).Background(p.Sheet).Radius(design.RadiusSheet).
		Border(1, p.Rule.Alpha(0.75)).
		InsetShadow(0, 1, 0, 0, p.Rim)
	if !t.Dark {
		_, _, shadow := design.Elevation(p, 1)
		card.Shadow(0, 2, 12, 0, shadow.Alpha(0.55))
	}
	return card
}

// ModalShell wraps modal content with a consistent spring sheet entrance.
func ModalShell(c *ui.Context, width float32, body func()) {
	ui.Column(c).Width(width).Gap(design.Space4).Transition(ui.ElementTransition{
		Animation: &SpringSheet,
		Colors:    true,
		Position:  true,
		Enter:     &ui.Motion{Y: 8, Opacity: 0},
	}).Children(body)
}
