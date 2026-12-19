package kit

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// HairlineRule draws a 1 pt horizontal divider using a quiet hairline tone.
func HairlineRule(c *ui.Context) {
	p := design.For(c.Theme())
	ui.Box(c).FillWidth().Height(1).Background(p.RuleSubtle)
}

// VerticalRule draws a 1 pt vertical divider using a quiet hairline tone.
func VerticalRule(c *ui.Context) {
	p := design.For(c.Theme())
	ui.Box(c).Width(1).FillHeight().Background(p.RuleSubtle)
}

// KbdChip renders a tactile keycap for shortcut hints.
func KbdChip(c *ui.Context, key string) {
	t := c.Theme()
	p := design.For(t)
	ApplySurfaceBevel(ui.Box(c).Padding(2, 6).Radius(design.RadiusMark).
		Background(p.Field).Children(func() {
		ui.Text(c, key).FontSize(design.TypeCaptionSize).FontWeight(500).
			FontFeatures("tnum").TextColor(p.InkMuted)
	}), p)
}

// StatusPill renders a non-interactive 24 DIP capsule badge with tabular numerals.
func StatusPill(c *ui.Context, label string, color ui.Color) {
	p := design.For(c.Theme())
	ui.Box(c).Height(24).Padding(0, design.Space2).Radius(design.RadiusPill).
		Background(p.Field).Border(1, p.Rule).Shrink(0).
		Transition(MotionSurface).Center().Children(func() {
		ui.Text(c, label).FontSize(design.TypeCaptionSize).TextColor(color).
			FontFeatures("tnum").MaxLines(1)
	})
}

// EmptyState renders the shared quiet empty state: a recessed circular icon
// well, a concise title, an optional hint and an optional primary capsule
// action. The surface itself is left to the caller so it can sit in a card or
// directly on a page.
func EmptyState(c *ui.Context, glyph *ui.SVG, title, hint, actionLabel string, onAction func()) {
	p := design.For(c.Theme())
	ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(design.Space5, design.Space4).
		Gap(design.Space2).Children(func() {
		if glyph != nil {
			ui.Box(c).Size(36, 36).Radius(design.RadiusPill).Center().
				Background(p.Field).Border(1, p.Rule).Children(func() {
				ui.Icon(c, glyph).Size(16, 16).TextColor(p.InkMuted)
			})
		}
		ui.Text(c, title).FillWidth().FontSize(design.TypeUISize).FontWeight(600).
			TextColor(p.Ink).TextAlign(ui.Center).MaxLines(2)
		if hint != "" {
			ui.Text(c, hint).FillWidth().FontSize(design.TypeCaptionSize).TextColor(p.InkMuted).
				LineHeight(design.TypeCaptionLine).TextAlign(ui.Center).MaxLines(3)
		}
		if actionLabel != "" && onAction != nil {
			ui.Row(c).Padding(design.Space1, 0, 0, 0).Children(func() {
				if PrimaryButtonHeight(c, actionLabel, design.ControlHeight).Clicked() {
					onAction()
				}
			})
		}
	})
}

// SkeletonBar paints one subtle recessed loading strip. Callers size it with
// Width, FillWidth or MaxWidth to sketch the content that is still loading.
func SkeletonBar(c *ui.Context) ui.Element {
	p := design.For(c.Theme())
	return ui.Box(c).Height(10).Radius(design.RadiusPill).
		Background(p.Field).Border(1, p.RuleSubtle)
}

// ErrorCallout renders an inline error on a soft danger-bordered surface with
// a concise message, optional detail and an optional retry action.
func ErrorCallout(c *ui.Context, message, detail, retryLabel string, onRetry func()) {
	p := design.For(c.Theme())
	ui.Column(c).FillWidth().Padding(design.Space2, design.Space3).Gap(design.Space1).
		Radius(design.RadiusControl).Background(p.DangerSurface).
		Border(1, p.DangerBorder).Children(func() {
		ui.Text(c, message).FontSize(design.TypeSmallSize).FontWeight(500).
			TextColor(p.Danger).MaxLines(2)
		if detail != "" {
			ui.Text(c, detail).FontSize(design.TypeCaptionSize).TextColor(p.InkMuted).
				LineHeight(design.TypeCaptionLine).MaxLines(2)
		}
		if retryLabel != "" && onRetry != nil {
			ui.Row(c).Padding(design.Space1, 0, 0, 0).Children(func() {
				if QuietButton(c, retryLabel).Clicked() {
					onRetry()
				}
			})
		}
	})
}

// ApplySurfaceBevel gives a raised surface a quiet, uniform 1 pt hairline rim
// from the palette's Rule token so edges stay complete without feeling like a
// wireframe and keep each family's tint.
func ApplySurfaceBevel(el ui.Element, p design.Palette) ui.Element {
	return el.Border(1, p.Rule)
}

// ElevateCard adds the light-mode card shadow: a tight contact shadow plus a
// soft ambient shadow. Dark cards stay flat and separate by tonal steps so they
// never grow a murky drop shadow.
func ElevateCard(el ui.Element, p design.Palette, dark bool) ui.Element {
	if dark {
		return el
	}
	return el.Shadow(0, 1, 2, 0, p.ShadowFaint).Shadow(0, 6, 18, -2, p.ShadowRaised)
}

// ElevateOverlay adds the shared elevation step for popovers, toasts and
// dialogs. level follows design.Elevation (1 raised, 2 overlay, 3 dialog).
func ElevateOverlay(el ui.Element, p design.Palette, level int) ui.Element {
	dy, blur, color := design.Elevation(p, level)
	return el.Shadow(0, dy, blur, 0, color)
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

// CardMaterial returns the shared raised card column: flat p.Sheet, RadiusSheet,
// a quiet hairline rim, and precision matte layering (dual micro-shadow on light
// surfaces; pure tonal separation + hairline on dark surfaces).
func CardMaterial(c *ui.Context) ui.Element {
	t := c.Theme()
	p := design.For(t)
	card := ApplySurfaceBevel(
		ui.Column(c).Background(p.Sheet).Radius(design.RadiusSheet),
		p,
	)
	return ElevateCard(card, p, t.Dark)
}

// Dialog shows body in a centered dialog over a dimmed window while *open.
// MyGo builds a new overlay subtree in one frame, so an entrance declared on
// an element inside the panel never runs; the fade sits on the backdrop, the
// one element the overlay layer keeps as its own child.
func Dialog(c *ui.Context, open *bool, body func()) {
	t := c.Theme()
	p := design.For(t)
	w, h := c.Size()
	dy, blur, shadow := design.Elevation(p, 3)
	ui.DialogBase(c, open, func(back, panel ui.Element) {
		back.Background(p.Scrim).
			Transition(ui.ElementTransition{Animation: &SpringSheet, Enter: &ui.Motion{Opacity: 0}})
		ApplySurfaceBevel(
			panel.Padding(design.Space5).Gap(design.Space3).Radius(design.RadiusSheet).
				Background(p.Sheet).
				MaxWidth(w-design.Space10).MaxHeight(h-design.Space10).
				Shadow(0, dy, blur, 0, shadow),
			p,
		)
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
