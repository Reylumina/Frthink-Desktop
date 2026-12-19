package kit

import (
	"math"

	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// SliderOptions configures the shared hairline slider. SliderBase keeps drag,
// keyboard stepping, snapping and accessibility native; this draws the product
// face once for settings, typography and the model panel.
type SliderOptions struct {
	Lo, Hi, Step float64
	Height       float32
	TrackHeight  float32
	Ticks        bool
}

// Slider renders a hairline rail with an accent fill, optional snap marks and a
// 14 DIP thumb with a paper center.
func Slider(c *ui.Context, value *float64, opts SliderOptions) ui.Element {
	pal := design.For(c.Theme())
	slider := ui.SliderBase(c, value, opts.Lo, opts.Hi).FillWidth().Height(opts.Height).
		Padding(0, 0).Cursor(ui.CursorPointer)
	if opts.Step > 0 {
		slider.Step(opts.Step)
	}
	track := max(opts.TrackHeight, 2)
	slider.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		thumb := min(float32(14), r.W)
		travel := r.W - thumb
		frac := float32(0)
		if opts.Hi > opts.Lo {
			frac = float32((*value - opts.Lo) / (opts.Hi - opts.Lo))
			if frac < 0 {
				frac = 0
			} else if frac > 1 {
				frac = 1
			}
		}
		cy := r.Y + r.H/2
		p.Fill(ui.Rect{X: r.X, Y: cy - track/2, W: r.W, H: track}, pal.Rule, track/2)
		x := r.X + travel*frac
		if frac > 0 {
			p.Fill(ui.Rect{X: r.X, Y: cy - track/2, W: x - r.X + thumb/2, H: track}, pal.Accent, track/2)
		}
		if opts.Ticks && opts.Step > 0 && opts.Hi > opts.Lo && travel > 0 {
			steps := int(math.Round((opts.Hi - opts.Lo) / opts.Step))
			every := 1
			if steps > 8 {
				every = (steps + 7) / 8
			}
			tick := func(k int) {
				at := float32(k) / float32(steps)
				tx := r.X + thumb/2 + travel*at
				p.Fill(ui.Rect{X: tx - 0.5, Y: cy + track/2 + 2, W: 1, H: 3}, pal.Tick, 0.5)
			}
			last := 0
			for k := 0; k <= steps; k += every {
				tick(k)
				last = k
			}
			if last != steps {
				tick(steps)
			}
		}
		x = min(max(x, r.X), r.X+travel)
		p.Fill(ui.Rect{X: x, Y: cy - thumb/2, W: thumb, H: thumb}, pal.Accent, thumb/2)
		p.Fill(ui.Rect{X: x + thumb*2/14, Y: cy - thumb*5/14, W: thumb * 10 / 14, H: thumb * 10 / 14}, pal.Sheet, thumb*5/14)
	})
	return slider
}
