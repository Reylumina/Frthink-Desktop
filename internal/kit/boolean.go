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
			DeskStyle(c, switchKnobStyle),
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

// SwitchSignal renders the shared standalone switch control around an
// existing signal. It toggles the signal on click or keyboard activation and
// reports each user change to onChange when it is non-nil.
func SwitchSignal(sig *ui.Signal[bool], label string, onChange func(bool)) ui.Element {
	c := ui.Current()
	button := ui.SwitchBase(sig).Label(label).Group().Style(
		s.Width(SwitchWidth),
		s.Height(SwitchHitHeight),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(design.RadiusTight),
		s.Background(s.Transparent),
		DeskStyle(c, func(p design.Palette) s.Attr {
			return s.Hover(s.Background(p.Hover))
		}),
		MotionSwitch,
	)
	if onChange != nil {
		button.OnChange(func() { onChange(sig.Peek()) })
	}
	button.Children(func() {
		SwitchFace(sig)
	})
	return button
}

// BoolInput is a boolean field a toggle can edit: a plain pointer, a store
// field, or a signal.
type BoolInput interface {
	*bool | *ui.Store[bool] | *ui.Signal[bool]
}

// Switch renders the shared standalone switch control for list rows and
// toolbars. It toggles value on click or keyboard activation and accepts a
// *bool, *ui.Store[bool] field, or *ui.Signal[bool].
func Switch[T BoolInput](value T, label string) ui.Element {
	sig, commit := bindBool(value)
	return SwitchSignal(sig, label, commit)
}

// CheckboxSignal renders the shared check box face around an existing signal.
// It keeps the platform check-box role and keyboard toggle behavior, and
// reports each user change to onChange when it is non-nil.
func CheckboxSignal(sig *ui.Signal[bool], label string, onChange func(bool)) ui.Element {
	c := ui.Current()
	wrapper := ui.CheckboxBase(sig).Label(label).FocusRing(false).Group().Style(
		s.Gap(design.Space2),
		s.Align(s.Center),
		s.MinHeight(CheckboxHitHeight),
		s.Cursor(s.CursorPointer),
		MotionSwitch,
	)
	if onChange != nil {
		wrapper.OnChange(func() { onChange(sig.Peek()) })
	}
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
				DeskStyle(c, func(p design.Palette) s.Attr {
					return s.TextColor(p.Ink)
				}),
			)
		}
	})
	return wrapper
}

// Checkbox renders the shared check box face with the platform check-box role
// and keyboard toggle behavior. Use this for multi-select and independent
// booleans; settings that switch a mode immediately use Switch. It accepts a
// *bool or a *ui.Store[bool] field.
func Checkbox[T BoolInput](value T, label string) ui.Element {
	sig, commit := bindBool(value)
	return CheckboxSignal(sig, label, commit)
}

func bindBool[T BoolInput](value T) (*ui.Signal[bool], func(bool)) {
	switch v := any(value).(type) {
	case *bool:
		sig := ui.NewSignal(*v)
		return sig, func(on bool) { *v = on }
	case *ui.Store[bool]:
		sig := storeSignal(v)
		return sig, func(on bool) { v.Set(on) }
	case *ui.Signal[bool]:
		return v, nil
	default:
		panic("kit: unsupported bool input")
	}
}
