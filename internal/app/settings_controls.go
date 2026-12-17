package app

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// The settings form controls keep one shape across every tab: the same label, the
// same control height and the same switch, so a row from one tab reads like a row
// from another.
// typographySliders draws the shared font-size, line-height and paragraph-gap
// controls used by both the appearance settings and the reader display popover.
func typographySliders(c *ui.Context, sizeLabel, lineLabel, gapLabel string, size, lineHeight, gap *float64, onChange func()) {
	vSize := *size
	settingSlider(c, sizeLabel, fmt.Sprintf("%.0f pt", vSize), func() {
		next := vSize
		notchSlider(c, &next, models.MinBodyFontSize, models.MaxBodyFontSize, 1)
		if next != vSize {
			*size = next
			onChange()
		}
	}).FillWidth()
	vLine := *lineHeight
	settingSlider(c, lineLabel, fmt.Sprintf("%.1f 倍", vLine), func() {
		next := vLine
		notchSlider(c, &next, models.MinReaderLineHeight, models.MaxReaderLineHeight, 0.1)
		if next != vLine {
			*lineHeight = next
			onChange()
		}
	}).FillWidth()
	vGap := *gap
	settingSlider(c, gapLabel, fmt.Sprintf("%.0f pt", vGap), func() {
		next := vGap
		notchSlider(c, &next, 0, 24, 2)
		if next != vGap {
			*gap = next
			onChange()
		}
	}).FillWidth()
}

func settingLabel(c *ui.Context, label string) {
	ui.Text(c, label).FontSize(TypeSmallSize).FontWeight(400).TextColor(c.Theme().TextMuted)
}

func settingTextInput(c *ui.Context, value *string, label, placeholder string, password bool) {
	input := kit.TextInput(c, value).Label(label).Placeholder(placeholder).FillWidth()
	if password {
		input.Password()
	}
}

func settingSelect(c *ui.Context, selected *string, options []string) {
	selectField(c, selected, options, func(option string) string { return option }, 0, ControlHeightComfort)
}

func settingSlider(c *ui.Context, label, value string, control func()) ui.Element {
	t := c.Theme()
	return ui.Column(c).Gap(Space2).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(TypeSmallSize).FontWeight(400).TextColor(t.TextMuted).Grow(1)
			ui.Text(c, value).FontSize(TypeCaptionSize).FontWeight(400).TextColor(t.TextMuted).FontFeatures("tnum")
		})
		control()
	})
}

// notchSlider is the native SliderBase drawn as a hairline rail: a 2 pt track,
// a 2 pt accent fill, faint snap marks and a 14 pt thumb with a 10 pt paper
// center. SliderBase keeps drag, keyboard stepping, snapping and accessibility
// behavior native.
func notchSlider(c *ui.Context, value *float64, lo, hi, step float64) {
	t := c.Theme()
	s := ui.SliderBase(c, value, lo, hi).Step(step).FillWidth().Height(36).
		Padding(0, 0).Cursor(ui.CursorPointer)
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		w := r.W
		frac := float32(0)
		if hi > lo {
			frac = float32((*value - lo) / (hi - lo))
			if frac < 0 {
				frac = 0
			} else if frac > 1 {
				frac = 1
			}
		}
		cy := r.Y + r.H/2
		p.Fill(ui.Rect{X: r.X, Y: cy - 1, W: w, H: 2}, t.Text.Alpha(0.12), 1)
		if frac > 0 {
			p.Fill(ui.Rect{X: r.X, Y: cy - 1, W: 7 + (w-14)*frac, H: 2}, t.Accent, 1)
		}
		// Each mark stands on a value the slider can stop at, drawn where the
		// thumb would sit for it, so the marks measure the step rather than
		// dividing the track evenly. Nine marks at most: whole steps apart, and
		// the last value always gets one.
		if step > 0 && hi > lo {
			steps := int(math.Round((hi - lo) / step))
			every := 1
			if steps > 8 {
				every = (steps + 7) / 8
			}
			tick := func(at float64) {
				frac := float32(at / (hi - lo))
				x := r.X + 7 + (w-14)*frac
				p.Fill(ui.Rect{X: x - 0.5, Y: cy + 7, W: 1, H: 4}, t.TextMuted.Alpha(0.45), 0.5)
			}
			last := 0
			for k := 0; k <= steps; k += every {
				tick(float64(k) * step)
				last = k
			}
			if last != steps {
				tick(hi - lo)
			}
		}
		x := r.X + 7 + (w-14)*frac - 7
		if x < r.X {
			x = r.X
		}
		if x > r.X+w-14 {
			x = r.X + w - 14
		}
		p.Fill(ui.Rect{X: x, Y: cy - 7, W: 14, H: 14}, t.Accent, 7)
		p.Fill(ui.Rect{X: x + 2, Y: cy - 5, W: 10, H: 10}, t.Surface, 5)
	})
}

func settingSwitch(c *ui.Context, on *bool, label string) ui.Element {
	t := c.Theme()
	row := clickableBase(c).Label(label).Role(ui.RoleSwitch).AccessSelected(*on).
		FillWidth().Height(ControlHeightComfort).Padding(0, Space2).Radius(RadiusTight).Transition(motionSwitch)
	if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	if row.Clicked() {
		*on = !*on
	}
	row.Children(func() {
		ui.Text(c, label).FontSize(TypeUISize).FontWeight(400).Grow(1)
		inkSwitchFace(c, *on, row.Pressed(), row.Hovered())
	})
	return row
}

// compactSwitch is the switch used inside list rows, where the label is
// already the row's text. It keeps the same 38 by 22 face and native toggle
// semantics as the settings switch.
func compactSwitch(c *ui.Context, on *bool, label string) ui.Element {
	button := clickableBase(c).Label(label).Role(ui.RoleSwitch).AccessSelected(*on).
		Size(38, 28).Center().Radius(RadiusTight).Background(ui.Transparent).Transition(motionSwitch)
	if button.Hovered() {
		button.Background(c.Theme().SurfaceHover)
	}
	if button.Clicked() {
		*on = !*on
	}
	button.Children(func() {
		inkSwitchFace(c, *on, button.Pressed(), button.Hovered())
	})
	return button
}

// inkSwitchFace is a 38 by 22 track with a 16 pt knob. The off track is a
// quiet outlined well; the on track takes the product's enabling color, so a
// switch that is on reads as a state instead of a black chip. Hovering leaves a
// faint halo, and a press compresses the knob before it travels.
func inkSwitchFace(c *ui.Context, on, pressed, hovered bool) {
	t := c.Theme()
	p := deskPalette(t)
	track := ui.Box(c).Size(38, 22).Radius(RadiusPill).Padding(3).
		Background(fieldColor(t)).Border(1, t.Border).Transition(motionSwitch)
	if on {
		track.Background(p.Success).BorderColor(p.Success)
	}
	if hovered && !on {
		track.BorderColor(t.Text.Alpha(0.28))
	}
	track.Children(func() {
		knob := ui.Box(c).Size(14, 14).Radius(RadiusPill).Background(t.Surface).
			Shadow(0, 1, 2, 0, deskPalette(t).ShadowControl).Transition(motionSwitch)
		if hovered {
			knob.Shadow(0, 0, 0, 3, t.Accent.Alpha(0.14))
		}
		if pressed {
			knob.Scale(0.84, 0.84)
		}
		if on {
			knob.Translate(16, 0)
		}
	})
}
