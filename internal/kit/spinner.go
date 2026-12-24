package kit

// Ported and rewritten from Onevra (MIT, https://github.com/oneo-me/onevra).

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// SpinnerVariant selects the geometry of an indeterminate activity indicator.
type SpinnerVariant int

const (
	// SpinnerRing draws a quiet track with a rotating accent arc.
	SpinnerRing SpinnerVariant = iota
	// SpinnerSpokes draws twelve fading radial spokes.
	SpinnerSpokes
)

const (
	// SpinnerSize is the default indicator diameter in DIPs.
	SpinnerSize float32 = 20

	spinnerRingPeriod   = 900 * time.Millisecond
	spinnerSpokesPeriod = 900 * time.Millisecond
	spinnerSpokeCount   = 12
)

// Spinner renders an indeterminate activity indicator. A positive size
// overrides SpinnerSize; non-square boxes keep the indicator circular and
// centered. The element exposes RoleProgress with a default "加载中" label that
// callers can replace with Label. Under reduced motion both variants hold a
// static frame instead of asking the window for more frames.
func Spinner(variant SpinnerVariant, size ...float32) ui.Element {
	diameter := SpinnerSize
	if len(size) > 0 && size[0] > 0 {
		diameter = size[0]
	}
	el := ui.Box().Style(
		s.Width(diameter),
		s.Height(diameter),
		s.NoShrink(true),
		s.Background(s.Transparent),
	).Role(ui.RoleProgress).Range(0, 1, -1).Label("加载中")
	el.Draw(func(painter *ui.Painter, r ui.Rect) {
		pal := design.For(painter.Theme())
		d := min(r.W, r.H)
		if d <= 0 {
			return
		}
		if variant == SpinnerSpokes {
			drawSpinnerSpokes(painter, r, d, pal)
			return
		}
		drawSpinnerRing(painter, r, d, pal)
	})
	return el
}

func drawSpinnerRing(p *ui.Painter, r ui.Rect, diameter float32, palette design.Palette) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	stroke := min(max(diameter*0.10, 2), 3)
	radius := diameter/2 - stroke/2 - 1
	if radius <= 0 {
		return
	}
	var track ui.Path
	track.Circle(cx, cy, radius)
	p.StrokePath(&track, stroke, palette.Rule)

	var arc ui.Path
	arc.Circle(cx, cy, radius)
	arc.Trim(0, 0.72)
	angle := float32(-90)
	if !p.ReduceMotion() {
		period := spinnerRingPeriod.Milliseconds()
		elapsed := p.Now().UnixMilli() % period
		angle += float32(elapsed) / float32(period) * 360
		p.AnimationFrame()
	}
	p.Transform(ui.Rotation(angle).Around(cx, cy), func() {
		p.StrokePath(&arc, stroke, palette.Accent)
	})
}

func drawSpinnerSpokes(p *ui.Painter, r ui.Rect, diameter float32, palette design.Palette) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	stroke := min(max(diameter*0.085, 1.6), 3)
	inner, outer := diameter*0.24, diameter*0.46
	lead := 0
	if !p.ReduceMotion() {
		period := spinnerSpokesPeriod.Milliseconds()
		step := period / int64(spinnerSpokeCount)
		elapsed := p.Now().UnixMilli() % period
		lead = int(elapsed / step)
		if remaining := step - elapsed%step; remaining > 0 {
			p.RepaintAfter(time.Duration(remaining) * time.Millisecond)
		}
	}
	for i := range spinnerSpokeCount {
		sin, cos := math.Sincos(float64(i) * 2 * math.Pi / spinnerSpokeCount)
		dx, dy := float32(sin), -float32(cos)
		age := (lead - i + spinnerSpokeCount) % spinnerSpokeCount
		alpha := 1 - float32(age)/spinnerSpokeCount*0.85
		var path ui.Path
		path.MoveTo(cx+dx*inner, cy+dy*inner).
			LineTo(cx+dx*outer, cy+dy*outer)
		p.StrokePath(&path, stroke, palette.Accent.Alpha(alpha))
	}
}
