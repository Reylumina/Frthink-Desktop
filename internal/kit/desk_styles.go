package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// DeskStyle builds attributes from the active palette and rebuilds them when
// the window's theme changes.
func DeskStyle(c *ui.Context, build func(design.Palette) s.Attr) s.Attr {
	return s.Dynamic(func() s.Attr {
		return build(design.For(c.Theme()))
	})
}

// ThemeStyle builds attributes from the active theme and palette, for the few
// controls whose appearance also depends on light or dark mode.
func ThemeStyle(c *ui.Context, build func(*ui.Theme, design.Palette) s.Attr) s.Attr {
	return s.Dynamic(func() s.Attr {
		t := c.Theme()
		return build(t, design.For(t))
	})
}

// SizeStyle builds attributes from the current window size and rebuilds them
// when the window resizes or zooms.
func SizeStyle(c *ui.Context, build func(ui.Size) s.Attr) s.Attr {
	return s.Dynamic(func() s.Attr {
		return build(c.Size().Get())
	})
}

// DeskColor returns a reactive color selected from the active palette.
func DeskColor(c *ui.Context, pick func(design.Palette) s.Color) func() s.Color {
	return func() s.Color {
		return pick(design.For(c.Theme()))
	}
}

// DeskCardStyle paints a raised sheet with the same light-mode dual micro
// shadow and dark-mode tonal separation as CardMaterial.
func DeskCardStyle(c *ui.Context) s.Attr {
	return ThemeStyle(c, func(t *ui.Theme, p design.Palette) s.Attr {
		attrs := s.Of(
			s.Background(p.Sheet),
			s.BorderWidth(1),
			s.BorderColor(p.Rule),
		)
		if t.Dark {
			return attrs
		}
		return s.Of(attrs, cardShadow(p))
	})
}

// DeskFloatingStyle gives a popover or floating pill its sheet face, hairline
// rim and shared elevation step.
func DeskFloatingStyle(c *ui.Context, level int) s.Attr {
	return DeskStyle(c, func(p design.Palette) s.Attr {
		dy, blur, color := design.Elevation(p, level)
		return s.Of(
			s.Background(p.Sheet),
			s.BorderWidth(1),
			s.BorderColor(p.Rule),
			s.Shadow(s.BoxShadow{X: 0, Y: dy, Blur: blur, Color: color}),
		)
	})
}

// Shared layout styles used by pages across the app.
var (
	// CenterFillStyle centers content in the full parent box; empty, loading
	// and placeholder pages share it so they sit on one optical axis.
	CenterFillStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
	)
	// FillAreaStyle stretches a surface to fill the parent box.
	FillAreaStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
	)
	// FillScrollStyle fills a scrollable pane: full width and height, allowed
	// to shrink below its content so the inner list owns the overflow.
	FillScrollStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.MinHeight(0),
	)
	// AbsoluteFillStyle pins a surface to all four edges of its positioned
	// parent, for rounding over a chart or under a gradient veil.
	AbsoluteFillStyle = s.Of(
		s.Position(s.Absolute),
		s.Top(0),
		s.Left(0),
		s.Right(0),
		s.Bottom(0),
	)
	// FormRowStyle lays out one row of a settings form: full width, tall
	// enough for a control, with the shared row gap and centered alignment.
	FormRowStyle = s.Of(
		s.Width(s.Fill),
		s.MinHeight(design.ControlHeightRow),
		s.Gap(design.Space3),
		s.Align(s.Center),
	)
)
