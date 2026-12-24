package kit

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// StatusTone names the semantic weight of a status dot, badge or readout.
// Every status surface draws its foreground, tinted fill and rim from the same
// tone, so a state reads the same in settings, the setup wizard and the usage
// views.
type StatusTone int

const (
	// StatusNeutral marks a quiet reference state that carries no action.
	StatusNeutral StatusTone = iota
	// StatusActive marks work in progress or a state waiting on the author.
	StatusActive
	// StatusSuccess marks a finished, healthy state.
	StatusSuccess
	// StatusWarning marks a state that needs attention before continuing.
	StatusWarning
	// StatusDanger marks a failure.
	StatusDanger
)

const (
	statusDotFrame float32 = 12
	statusDotSize  float32 = 6
)

// toneTokens resolves one tone into the palette colors that paint its dot,
// label, soft surface and rim.
type toneTokens struct {
	ink     s.Color
	surface s.Color
	border  s.Color
	dot     s.Color
	halo    s.Color
}

func resolveTone(p design.Palette, tone StatusTone) toneTokens {
	switch tone {
	case StatusActive:
		return toneTokens{
			ink:     p.Accent,
			surface: p.Accent.Alpha(0.08),
			border:  p.Accent.Alpha(0.22),
			dot:     p.Accent,
			halo:    p.Accent.Alpha(0.16),
		}
	case StatusSuccess:
		return toneTokens{
			ink:     p.Success,
			surface: p.Success.Alpha(0.10),
			border:  p.Success.Alpha(0.26),
			dot:     p.Success,
		}
	case StatusWarning:
		return toneTokens{
			ink:     p.Warning,
			surface: p.Warning.Alpha(0.10),
			border:  p.Warning.Alpha(0.28),
			dot:     p.Warning,
		}
	case StatusDanger:
		return toneTokens{
			ink:     p.Danger,
			surface: p.DangerSurface,
			border:  p.DangerBorder,
			dot:     p.Danger,
		}
	default:
		return toneTokens{
			ink:     p.InkMuted,
			surface: p.Field,
			border:  p.Rule,
			dot:     p.InkTertiary,
		}
	}
}

// StatusDot paints a crisp semantic dot. An active tone adds a quiet alpha
// halo so work in flight reads without becoming a spinner.
func StatusDot(tone StatusTone) {
	ui.Box().Style(
		s.Width(statusDotFrame),
		s.Height(statusDotFrame),
		s.NoShrink(true),
	).Draw(func(painter *ui.Painter, r ui.Rect) {
		tokens := resolveTone(design.For(painter.Theme()), tone)
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		if tone == StatusActive {
			painter.Fill(ui.Rect{
				X: cx - statusDotFrame/2,
				Y: cy - statusDotFrame/2,
				W: statusDotFrame,
				H: statusDotFrame,
			}, tokens.halo, statusDotFrame/2)
		}
		painter.Fill(ui.Rect{
			X: cx - statusDotSize/2,
			Y: cy - statusDotSize/2,
			W: statusDotSize,
			H: statusDotSize,
		}, tokens.dot, statusDotSize/2)
	})
}

// StatusBadge renders a calm non-interactive capsule: a semantic dot, one-line
// tabular label and a softly tinted surface. Use it to name a state rather
// than an action, so it never competes with buttons beside it.
func StatusBadge(label string, tone StatusTone) {
	c := ui.Current()
	statusBadgeFrame(
		label,
		func(p design.Palette) s.Attr {
			tokens := resolveTone(p, tone)
			return s.Of(
				s.Background(tokens.surface),
				s.BorderWidth(1),
				s.BorderColor(tokens.border),
			)
		},
		DeskStyle(c, func(p design.Palette) s.Attr {
			return s.TextColor(resolveTone(p, tone).ink)
		}),
		func() {
			StatusDot(tone)
		},
	)
}

// statusBadgeFrame draws the capsule geometry shared by StatusBadge and
// StatusPill: one fixed 24 DIP height, a tabular single-line label and an
// optional leading dot.
func statusBadgeFrame(
	label string,
	surface func(design.Palette) s.Attr,
	text s.Attr,
	dot func(),
) {
	c := ui.Current()
	ui.Row().Style(
		s.Height(24),
		s.Padding(0, design.Space2),
		s.Radius(design.RadiusPill),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(6),
		MotionSurface,
		DeskStyle(c, surface),
	).Role(ui.RoleStatus).Label(label).Children(func() {
		if dot != nil {
			dot()
		}
		ui.Text(label).Style(
			s.FontSize(design.TypeCaptionSize),
			s.LineHeight(design.TypeCompactLine),
			s.FontWeight(500),
			s.FontFeatures("tnum"),
			s.MaxLines(1),
			text,
		)
	})
}

// ProgressReadout renders a quiet label on the left, an optional tabular detail
// and percentage on the right, and a thin rounded progress track underneath. A
// negative or NaN fraction draws the indeterminate sweep for work whose total
// is unknown.
func ProgressReadout(label, detail string, fraction float64) {
	c := ui.Current()
	indeterminate := math.IsNaN(fraction) || fraction < 0
	value := -1.0
	if !indeterminate {
		value = min(max(fraction, 0), 1)
	}
	ui.Column().Style(
		s.Width(s.Fill),
		s.Gap(design.Space2),
	).Children(func() {
		if label != "" || detail != "" || !indeterminate {
			progressHeader(c, label, detail, value, indeterminate)
		}
		accessibleLabel := label
		if accessibleLabel == "" {
			accessibleLabel = detail
		}
		ui.ProgressBar(value).Label(accessibleLabel).Style(
			s.Width(s.Fill),
			s.Height(6),
			s.Radius(design.RadiusPill),
			DeskStyle(c, func(p design.Palette) s.Attr {
				return s.Of(
					s.Background(p.Rule),
					s.TextColor(p.Accent),
				)
			}),
		)
	})
}

func progressHeader(c *ui.Context, label, detail string, value float64, indeterminate bool) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Gap(design.Space2),
		s.Align(s.Center),
	).Children(func() {
		if label != "" {
			ui.Text(label).Style(
				s.FontSize(design.TypeCaptionSize),
				s.LineHeight(design.TypeCaptionLine),
				s.MaxLines(1),
				s.Grow(1),
				DeskStyle(c, func(p design.Palette) s.Attr {
					return s.TextColor(p.InkMuted)
				}),
			)
		} else {
			ui.Spacer().Style(s.Grow(1))
		}
		if detail != "" {
			ui.Text(detail).Style(
				s.FontSize(design.TypeCaptionSize),
				s.LineHeight(design.TypeCaptionLine),
				s.FontFeatures("tnum"),
				s.MaxLines(1),
				s.NoShrink(true),
				DeskStyle(c, func(p design.Palette) s.Attr {
					return s.TextColor(p.InkMuted)
				}),
			)
		}
		if !indeterminate {
			ui.Textf("%d%%", int(math.Round(value*100))).Style(
				s.FontSize(design.TypeCaptionSize),
				s.LineHeight(design.TypeCaptionLine),
				s.FontWeight(600),
				s.FontFeatures("tnum"),
				s.MaxLines(1),
				s.NoShrink(true),
				DeskStyle(c, func(p design.Palette) s.Attr {
					return s.TextColor(p.Ink)
				}),
			)
		}
	})
}
