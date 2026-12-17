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

// ApplySurfaceBevel gives a raised card or well a 1 pt directional border whose top
// edge catches soft light and whose bottom edge settles into the substrate, using
// Oklab interpolation so dark surfaces avoid flat grey outlines.
func ApplySurfaceBevel(el ui.Element, p design.Palette, dark bool) ui.Element {
	top := p.Rim.Mix(p.Rule, 0.55)
	bottom := p.RuleStrong.Alpha(0.85)
	if dark {
		top = p.Ink.Alpha(0.11)
		bottom = p.Shell.Mix(p.Rule, 0.55)
	}
	return el.BorderWidth(1).BorderLinearGradient(ui.LinearGradient{
		Angle: 180,
		Oklab: true,
		Stops: []ui.GradientStop{
			{Color: top, At: 0},
			{Color: p.Rule, At: 0.45},
			{Color: bottom, At: 1},
		},
	})
}

// ApplyTopScrollFade softens the top edge of a scrollable list so lines fade
// beneath the toolbar instead of clipping hard against the hairline.
func ApplyTopScrollFade(el ui.Element, stop float32) ui.Element {
	mask := ui.RGB(0, 0, 0)
	return el.MaskLinearGradient(ui.LinearGradient{
		Angle: 180,
		Stops: []ui.GradientStop{
			{Color: ui.Transparent, At: 0},
			{Color: mask, At: stop},
			{Color: mask, At: 1},
		},
	})
}

// CardMaterial returns the shared raised card column: p.Sheet, RadiusSheet,
// 1 pt directional bevel border, and light-mode-only ambient elevation.
func CardMaterial(c *ui.Context) ui.Element {
	t := c.Theme()
	p := design.For(t)
	card := ApplySurfaceBevel(ui.Column(c).Background(p.Sheet).Radius(design.RadiusSheet), p, t.Dark)
	if !t.Dark {
		_, _, shadow := design.Elevation(p, 1)
		card.Shadow(0, 2, 12, 0, shadow.Alpha(0.55))
	}
	return card
}

// Dialog shows body in a centered dialog over a dimmed window while *open.
// MyGo builds a new overlay subtree in one frame, so an entrance declared on
// an element inside the panel never runs; the fade sits on the backdrop, the
// one element the overlay layer keeps as its own child.
func Dialog(c *ui.Context, open *bool, body func()) {
	t := c.Theme()
	w, h := c.Size()
	ui.DialogBase(c, open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.4)).
			Transition(ui.ElementTransition{Animation: &SpringSheet, Enter: &ui.Motion{Opacity: 0}})
		panel.Padding(t.Space(5)).Gap(t.Space(3)).Radius(t.Space(2.5)).
			Background(t.Background).MaxWidth(w-t.Space(10)).MaxHeight(h-t.Space(10)).
			Shadow(0, 10, 30, 0, ui.RGBA(0, 0, 0, 0.3))
		body()
	})
}

// ModalShell is Dialog with one fixed width and the standard gap, for the
// dialogs whose body does not size itself.
func ModalShell(c *ui.Context, open *bool, width float32, body func()) {
	Dialog(c, open, func() {
		ui.Column(c).Width(width).Gap(design.Space4).Children(body)
	})
}
