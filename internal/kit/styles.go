package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// paletteStyle builds attributes from the active palette and rebuilds them
// when the window's theme changes.
func paletteStyle(c *ui.Context, build func(design.Palette) s.Attr) s.Attr {
	return s.Dynamic(func() s.Attr {
		return build(design.For(c.Theme()))
	})
}

// themeStyle builds attributes from the active theme and palette, for the
// few controls whose shadow differs between light and dark appearance.
func themeStyle(c *ui.Context, build func(*ui.Theme, design.Palette) s.Attr) s.Attr {
	return s.Dynamic(func() s.Attr {
		t := c.Theme()
		return build(t, design.For(t))
	})
}

// bevelAttrs outlines a raised surface with the palette's hairline rule.
func bevelAttrs(p design.Palette) s.Attr {
	return s.Of(
		s.BorderWidth(1),
		s.BorderColor(p.Rule),
	)
}

// liftShadow is the tight contact shadow under a small raised control.
func liftShadow(color s.Color) s.BoxShadow {
	return s.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: color}
}

// cardShadow is the light-mode dual shadow under a resting card. Dark cards
// stay flat and separate by tonal steps instead of murky drop shadows.
func cardShadow(p design.Palette) s.Attr {
	return s.Shadow(
		liftShadow(p.ShadowFaint),
		s.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: -2, Color: p.ShadowRaised},
	)
}

// overlayShadow is the elevation shadow for popovers, toasts and dialogs.
func overlayShadow(p design.Palette, level int) s.Attr {
	dy, blur, color := design.Elevation(p, level)
	return s.Shadow(s.BoxShadow{
		X: 0, Y: dy, Blur: blur, Spread: 0, Color: color,
	})
}
