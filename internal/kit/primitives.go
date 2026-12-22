package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// HairlineRule draws a 1 pt horizontal divider using a quiet hairline tone.
func HairlineRule() {
	c := ui.Current()
	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(1),
		paletteStyle(c, ruleSubtleFill),
	)
}

// VerticalRule draws a 1 pt vertical divider using a quiet hairline tone.
func VerticalRule() {
	c := ui.Current()
	ui.Box().Style(
		s.Width(1),
		s.Height(s.Fill),
		paletteStyle(c, ruleSubtleFill),
	)
}

func ruleSubtleFill(p design.Palette) s.Attr {
	return s.Background(p.RuleSubtle)
}

// KbdChip renders a tactile keycap for shortcut hints.
func KbdChip(key string) {
	c := ui.Current()
	ui.Box().Style(
		s.Padding(2, 6),
		s.Radius(design.RadiusMark),
		paletteStyle(c, func(p design.Palette) s.Attr {
			return s.Of(
				s.Background(p.Field),
				bevelAttrs(p),
			)
		}),
	).Children(func() {
		ui.Text(key).Style(
			s.FontSize(design.TypeCaptionSize),
			s.FontWeight(500),
			s.FontFeatures("tnum"),
			paletteStyle(c, func(p design.Palette) s.Attr {
				return s.TextColor(p.InkMuted)
			}),
		)
	})
}

// StatusPill renders a non-interactive 24 DIP capsule badge with tabular numerals.
func StatusPill[V s.ColorValue](label string, color V) {
	c := ui.Current()
	ui.Box().Style(
		s.Height(24),
		s.Padding(0, design.Space2),
		s.Radius(design.RadiusPill),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Justify(s.Center),
		MotionSurface,
		paletteStyle(c, func(p design.Palette) s.Attr {
			return s.Of(
				s.Background(p.Field),
				bevelAttrs(p),
			)
		}),
	).Children(func() {
		ui.Text(label).Style(
			s.FontSize(design.TypeCaptionSize),
			s.TextColor(color),
			s.FontFeatures("tnum"),
			s.MaxLines(1),
		)
	})
}

// EmptyState renders the shared quiet empty state: a recessed circular icon
// well, a concise title, an optional hint and an optional primary capsule
// action. The surface itself is left to the caller so it can sit in a card or
// directly on a page.
func EmptyState(glyph *ui.SVG, title, hint, actionLabel string, onAction func()) {
	c := ui.Current()
	ui.Column().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Padding(design.Space5, design.Space4),
		s.Gap(design.Space2),
	).Children(func() {
		if glyph != nil {
			ui.Box().Style(
				s.Width(36),
				s.Height(36),
				s.Radius(design.RadiusPill),
				s.Align(s.Center),
				s.Justify(s.Center),
				paletteStyle(c, func(p design.Palette) s.Attr {
					return s.Of(
						s.Background(p.Field),
						bevelAttrs(p),
					)
				}),
			).Children(func() {
				ui.Icon(glyph).Style(
					s.Width(16),
					s.Height(16),
					paletteStyle(c, func(p design.Palette) s.Attr {
						return s.TextColor(p.InkMuted)
					}),
				)
			})
		}
		ui.Text(title).Style(
			s.Width(s.Fill),
			s.FontSize(design.TypeUISize),
			s.FontWeight(600),
			s.TextAlign(s.Center),
			s.MaxLines(2),
			paletteStyle(c, func(p design.Palette) s.Attr {
				return s.TextColor(p.Ink)
			}),
		)
		if hint != "" {
			ui.Text(hint).Style(
				s.Width(s.Fill),
				s.FontSize(design.TypeCaptionSize),
				s.LineHeight(design.TypeCaptionLine),
				s.TextAlign(s.Center),
				s.MaxLines(3),
				paletteStyle(c, func(p design.Palette) s.Attr {
					return s.TextColor(p.InkMuted)
				}),
			)
		}
		if actionLabel != "" && onAction != nil {
			ui.Row().Style(s.Padding(design.Space1, 0, 0, 0)).Children(func() {
				PrimaryButtonHeight(actionLabel, design.ControlHeight).OnClick(func() {
					onAction()
				})
			})
		}
	})
}

// SkeletonBar paints one subtle recessed loading strip. Callers size it with
// Width, FillWidth or MaxWidth to sketch the content that is still loading.
func SkeletonBar() ui.Element {
	c := ui.Current()
	return ui.Box().Style(
		s.Height(10),
		s.Radius(design.RadiusPill),
		paletteStyle(c, func(p design.Palette) s.Attr {
			return s.Of(
				s.Background(p.Field),
				s.BorderWidth(1),
				s.BorderColor(p.RuleSubtle),
			)
		}),
	)
}

// ErrorCallout renders an inline error on a soft danger-bordered surface with
// a concise message, optional detail and an optional retry action.
func ErrorCallout(message, detail, retryLabel string, onRetry func()) {
	c := ui.Current()
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(design.Space2, design.Space3),
		s.Gap(design.Space1),
		s.Radius(design.RadiusControl),
		paletteStyle(c, func(p design.Palette) s.Attr {
			return s.Of(
				s.Background(p.DangerSurface),
				s.BorderWidth(1),
				s.BorderColor(p.DangerBorder),
			)
		}),
	).Children(func() {
		ui.Text(message).Style(
			s.FontSize(design.TypeSmallSize),
			s.FontWeight(500),
			s.MaxLines(2),
			paletteStyle(c, func(p design.Palette) s.Attr {
				return s.TextColor(p.Danger)
			}),
		)
		if detail != "" {
			ui.Text(detail).Style(
				s.FontSize(design.TypeCaptionSize),
				s.LineHeight(design.TypeCaptionLine),
				s.MaxLines(2),
				paletteStyle(c, func(p design.Palette) s.Attr {
					return s.TextColor(p.InkMuted)
				}),
			)
		}
		if retryLabel != "" && onRetry != nil {
			ui.Row().Style(s.Padding(design.Space1, 0, 0, 0)).Children(func() {
				QuietButton(retryLabel).OnClick(func() {
					onRetry()
				})
			})
		}
	})
}

// ApplySurfaceBevel gives a raised surface a quiet, uniform 1 pt hairline rim
// from the palette's Rule token so edges stay complete without feeling like a
// wireframe and keep each family's tint.
func ApplySurfaceBevel(el ui.Element, p design.Palette) ui.Element {
	return el.Style(bevelAttrs(p))
}

// ElevateCard adds the light-mode card shadow: a tight contact shadow plus a
// soft ambient shadow. Dark cards stay flat and separate by tonal steps so they
// never grow a murky drop shadow.
func ElevateCard(el ui.Element, p design.Palette, dark bool) ui.Element {
	if dark {
		return el
	}
	return el.Style(cardShadow(p))
}

// ElevateOverlay adds the shared elevation step for popovers, toasts and
// dialogs. level follows design.Elevation (1 raised, 2 overlay, 3 dialog).
func ElevateOverlay(el ui.Element, p design.Palette, level int) ui.Element {
	return el.Style(overlayShadow(p, level))
}

// ApplyTopScrollFade softens the top edge of a scrollable list so lines fade
// beneath the toolbar instead of clipping hard against the hairline.
func ApplyTopScrollFade(el ui.Element, stop float32) ui.Element {
	mask := s.RGB(0, 0, 0)
	return el.Mask(ui.Mask{Image: ui.LinearGradient{
		Angle: 180,
		Stops: []ui.GradientStop{
			{Color: s.Transparent, At: 0},
			{Color: mask, At: stop},
			{Color: mask, At: 1},
		},
	}})
}

// CardMaterial returns the shared raised card column: flat p.Sheet, RadiusSheet,
// a quiet hairline rim, and precision matte layering (dual micro-shadow on light
// surfaces; pure tonal separation + hairline on dark surfaces).
func CardMaterial() ui.Element {
	c := ui.Current()
	return ui.Column().Style(
		s.Radius(design.RadiusSheet),
		themeStyle(c, func(t *ui.Theme, p design.Palette) s.Attr {
			attrs := s.Of(
				s.Background(p.Sheet),
				bevelAttrs(p),
			)
			if t.Dark {
				return attrs
			}
			return s.Of(attrs, cardShadow(p))
		}),
	)
}

// PopoverBase shows fn's panel anchored to anchor while *open is true.
func PopoverBase(anchor ui.Element, open *bool, fn func(panel ui.Element), place ...ui.Placement) {
	sig := ui.NewSignal(*open)
	ui.Watch(sig.Get, func(v, _ bool) { *open = v })
	ui.PopoverBase(anchor, sig, fn, place...)
}

// Dialog shows body in a centered dialog over a dimmed window while open is
// true. The signal owns visibility, so opening or closing the dialog wakes
// only its layer and never remakes the page or shell around it. The panel
// carries the entrance and exit so MyGo fades the backdrop with it.
func Dialog(open *ui.Signal[bool], body func()) {
	c := ui.Current()
	size := c.Size()
	ui.DialogBase(open, func(back, panel ui.Element) {
		back.Style(paletteStyle(c, func(p design.Palette) s.Attr {
			return s.Background(p.Scrim)
		}))
		panel.Style(
			s.Padding(design.Space5),
			s.Gap(design.Space3),
			s.Radius(design.RadiusSheet),
			s.MaxWidth(func() float32 {
				return size.Get().Width - design.Space10
			}),
			s.MaxHeight(func() float32 {
				return size.Get().Height - design.Space10
			}),
			paletteStyle(c, func(p design.Palette) s.Attr {
				return s.Of(
					s.Background(p.Sheet),
					bevelAttrs(p),
					overlayShadow(p, 3),
				)
			}),
			motionSheet,
			s.Enter(s.Opacity(0), s.Y(8)),
			s.Exit(s.Opacity(0), s.Y(4)),
		)
		body()
	})
}

// ModalShell is Dialog with one fixed width and the standard gap, for the
// dialogs whose body does not size itself.
func ModalShell(open *ui.Signal[bool], width float32, body func()) {
	Dialog(open, func() {
		ui.Column().Style(s.Width(width), s.Gap(design.Space4)).Children(body)
	})
}
