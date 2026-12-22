package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

const (
	// SwitchWidth is the width of the shared switch track.
	SwitchWidth float32 = 38
	// SwitchHeight is the height of the shared switch track.
	SwitchHeight float32 = 22
	// SwitchHitHeight is the row height of the shared switch target.
	SwitchHitHeight float32 = 28
	switchInset     float32 = 3
	switchKnob      float32 = 14
	switchTravel    float32 = 16

	// CheckboxSize is the drawn box edge length.
	CheckboxSize float32 = 18
	// CheckboxHitHeight is the row height of the checkbox target.
	CheckboxHitHeight float32 = 24
)

// SwitchFace draws the shared 38 by 22 track and 14 DIP knob from a boolean
// signal. Callers own the surrounding hit target and boolean update.
func SwitchFace(on *ui.Signal[bool]) ui.Element {
	c := ui.Current()
	track := ui.Box().Style(
		s.Width(SwitchWidth),
		s.Height(SwitchHeight),
		s.Radius(design.RadiusPill),
		s.Padding(switchInset),
		s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			p := design.For(c.Theme())
			if on.Get() {
				return s.Of(
					s.Background(p.Accent),
					s.BorderColor(p.Accent),
				)
			}
			return s.Of(
				s.Background(p.Field),
				s.BorderColor(p.Rule),
				s.GroupHover(s.BorderColor(p.FieldHover)),
			)
		}),
		MotionSwitch,
	)
	track.Children(func() {
		ui.Box().Style(
			s.Width(switchKnob),
			s.Height(switchKnob),
			s.Radius(design.RadiusPill),
			s.X(func() float32 {
				if on.Get() {
					return switchTravel
				}
				return 0
			}),
			paletteStyle(c, switchKnobStyle),
			MotionSwitch,
		)
	})
	return track
}

func switchKnobStyle(p design.Palette) s.Attr {
	return s.Of(
		s.Background(p.Sheet),
		s.Shadow(liftShadow(p.ShadowControl)),
		s.GroupHover(s.Shadow(s.BoxShadow{
			X: 0, Y: 0, Blur: 3, Spread: 0, Color: p.FocusHalo,
		})),
		s.GroupPressed(s.Scale(0.84)),
	)
}

// Switch renders the shared standalone switch control for list rows and
// toolbars. It toggles value on click or keyboard activation.
func Switch(value *bool, label string) ui.Element {
	c := ui.Current()
	sig := ui.NewSignal(*value)
	button := ui.SwitchBase(sig).Label(label).Group().Style(
		s.Width(SwitchWidth),
		s.Height(SwitchHitHeight),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(design.RadiusTight),
		s.Background(s.Transparent),
		paletteStyle(c, func(p design.Palette) s.Attr {
			return s.Hover(s.Background(p.Hover))
		}),
		MotionSwitch,
	)
	button.OnChange(func() { *value = sig.Peek() })
	button.Children(func() {
		SwitchFace(sig)
	})
	return button
}

// Checkbox renders the shared check box face with the platform check-box role
// and keyboard toggle behavior. Use this for multi-select and independent
// booleans; settings that switch a mode immediately use Switch.
func Checkbox(value *bool, label string) ui.Element {
	c := ui.Current()
	sig := ui.NewSignal(*value)
	wrapper := ui.CheckboxBase(sig).Label(label).FocusRing(false).Group().Style(
		s.Gap(design.Space2),
		s.Align(s.Center),
		s.MinHeight(CheckboxHitHeight),
		s.Cursor(s.CursorPointer),
		MotionSwitch,
	)
	wrapper.OnChange(func() { *value = sig.Peek() })
	wrapper.Children(func() {
		var boxRef ui.Element
		face := ui.Box().Style(
			s.Width(CheckboxSize),
			s.Height(CheckboxSize),
			s.Radius(design.RadiusMark),
			s.NoShrink(true),
			s.BorderWidth(1),
			s.Dynamic(func() s.Attr {
				p := design.For(c.Theme())
				if sig.Get() {
					return s.Of(
						s.Background(p.Accent),
						s.BorderColor(p.Accent),
					)
				}
				return s.Of(
					s.Background(p.Field),
					s.BorderColor(p.Rule),
					s.GroupHover(s.BorderColor(p.Edge)),
				)
			}),
			MotionSwitch,
		)
		face.DrawOver(func(painter *ui.Painter, r ui.Rect) {
			p := design.For(painter.Theme())
			if sig.Peek() {
				check := ui.Path{}
				check.MoveTo(r.X+r.W*0.24, r.Y+r.H*0.52)
				check.LineTo(r.X+r.W*0.43, r.Y+r.H*0.70)
				check.LineTo(r.X+r.W*0.77, r.Y+r.H*0.32)
				painter.StrokePath(&check, 1.8, p.OnAccent)
			}
			if wrapper.FocusVisible() {
				focus := ui.Rect{
					X: r.X - 2, Y: r.Y - 2, W: r.W + 4, H: r.H + 4,
				}
				painter.Border(focus, p.Accent, 1.5, design.RadiusMark+2)
			}
		})
		face.Ref(&boxRef)
		ui.Effect(func() {
			sig.Get()
			boxRef.Repaint()
		})
		if label != "" {
			ui.Text(label).Style(
				s.FontSize(design.TypeUISize),
				s.LineHeight(design.TypeUILine),
				paletteStyle(c, func(p design.Palette) s.Attr {
					return s.TextColor(p.Ink)
				}),
			)
		}
	})
	return wrapper
}
