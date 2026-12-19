package kit

import (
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

// SwitchFace draws the shared 38 by 22 track and 14 DIP knob. Callers own
// the surrounding hit target and boolean update.
func SwitchFace(c *ui.Context, on, pressed, hovered bool) {
	p := design.For(c.Theme())
	track := ui.Box(c).Size(SwitchWidth, SwitchHeight).Radius(design.RadiusPill).Padding(switchInset).
		Background(p.Field).Border(1, p.Rule).Transition(MotionSwitch)
	if on {
		track.Background(p.Accent).BorderColor(p.Accent)
	}
	if hovered && !on {
		track.BorderColor(p.FieldHover)
	}
	track.Children(func() {
		knob := ui.Box(c).Size(switchKnob, switchKnob).Radius(design.RadiusPill).Background(p.Sheet).
			Shadow(0, 1, 2, 0, p.ShadowControl).Transition(MotionSwitch)
		if hovered {
			knob.Shadow(0, 0, 0, 3, p.FocusHalo)
		}
		if pressed {
			knob.Scale(0.84, 0.84)
		}
		if on {
			knob.Translate(switchTravel, 0)
		}
	})
}

// Switch renders the shared standalone switch control for list rows and
// toolbars. It toggles *value on click or keyboard activation.
func Switch(c *ui.Context, value *bool, label string) ui.Element {
	p := design.For(c.Theme())
	button := Clickable(c).Label(label).Role(ui.RoleSwitch).Checked(*value).
		Size(SwitchWidth, SwitchHitHeight).Center().Radius(design.RadiusTight).
		Background(ui.Transparent).Transition(MotionSwitch)
	if button.Hovered() {
		button.Background(p.Hover)
	}
	if button.Clicked() {
		*value = !*value
	}
	button.Children(func() {
		SwitchFace(c, *value, button.Pressed(), button.Hovered())
	})
	return button
}

// Checkbox renders the shared check box face with the platform check-box role
// and keyboard toggle behavior. Use this for multi-select and independent
// booleans; settings that switch a mode immediately use Switch.
func Checkbox(c *ui.Context, value *bool, label string) ui.Element {
	p := design.For(c.Theme())
	row := ui.CheckboxBase(c, value).Label(label).Gap(design.Space2).AlignItems(ui.Center).
		MinHeight(CheckboxHitHeight).Cursor(ui.CursorPointer).Transition(MotionSwitch).FocusRing(false)
	row.Children(func() {
		box := ui.Box(c).Size(CheckboxSize, CheckboxSize).Radius(design.RadiusMark).Shrink(0).
			Transition(MotionSwitch)
		if *value {
			box.Background(p.Accent).Border(1, p.Accent)
		} else {
			box.Background(p.Field).Border(1, p.Rule)
		}
		if row.Hovered() && !*value {
			box.BorderColor(p.Edge)
		}
		box.DrawOver(func(painter *ui.Painter, r ui.Rect) {
			if *value {
				check := ui.Path{}
				check.MoveTo(r.X+r.W*0.24, r.Y+r.H*0.52)
				check.LineTo(r.X+r.W*0.43, r.Y+r.H*0.70)
				check.LineTo(r.X+r.W*0.77, r.Y+r.H*0.32)
				painter.StrokePath(&check, 1.8, p.OnAccent)
			}
			if row.FocusVisible() {
				painter.Stroke(ui.Rect{X: r.X - 2, Y: r.Y - 2, W: r.W + 4, H: r.H + 4},
					p.Accent, design.RadiusMark+2, 1.5)
			}
		})
		if label != "" {
			ui.Text(c, label).FontSize(design.TypeUISize).LineHeight(design.TypeUILine).TextColor(p.Ink)
		}
	})
	return row
}
