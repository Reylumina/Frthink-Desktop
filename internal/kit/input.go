package kit

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// TextInput renders the standard desk single-line input: recessed p.Field at rest,
// lifting to p.Sheet with an accent ring when focused.
func TextInput(c *ui.Context, value *string) ui.Element {
	return textInputWithHeight(c, value, design.ControlHeightComfort, design.RadiusControl)
}

// CompactTextInput renders a 32 DIP single-line input for toolbars and dialogs.
func CompactTextInput(c *ui.Context, value *string) ui.Element {
	return textInputWithHeight(c, value, design.ControlHeight, design.RadiusTight)
}

func textInputWithHeight(c *ui.Context, value *string, height, radius float32) ui.Element {
	p := design.For(c.Theme())
	field := ui.TextInput(c, value).Height(height).
		Padding(0, design.Space3).
		TextColor(p.Ink).PlaceholderColor(p.InkTertiary).
		FontSize(design.TypeSmallSize)
	return ApplyFieldSurface(c, field, radius)
}

// TextArea renders a desk-styled multi-line text area with consistent focus lift.
func TextArea(c *ui.Context, value *string) ui.Element {
	p := design.For(c.Theme())
	area := ui.TextArea(c, value).
		Padding(design.Space2, design.Space3).
		TextColor(p.Ink).PlaceholderColor(p.InkTertiary).
		FontSize(design.TypeSmallSize).LineHeight(design.TypeBodyLine)
	return ApplyFieldSurface(c, area, design.RadiusControl)
}

// SearchField renders a unified desk search input with recessed rest well and
// lifted focus state.
func SearchField(c *ui.Context, query *string, placeholder string) ui.Element {
	p := design.For(c.Theme())
	field := ui.SearchField(c, query).Height(design.ControlHeight).
		Padding(0, design.Space3).
		TextColor(p.Ink).PlaceholderColor(p.InkTertiary).
		FontSize(design.TypeSmallSize)
	if placeholder != "" {
		field.Placeholder(placeholder)
	}
	return ApplyFieldSurface(c, field, design.RadiusControl)
}

// ApplyFieldSurface gives any form field the shared recessed rest state and
// the lifted focus state with an accent ring. Text inputs, text areas, search
// fields, select triggers and combo boxes all call it so their borders and
// focus feedback cannot drift apart.
func ApplyFieldSurface(c *ui.Context, field ui.Element, radius float32) ui.Element {
	p := design.For(c.Theme())
	field.Radius(radius).Background(p.Field).Border(1, p.FieldBorder).Transition(MotionSurface)
	if field.Focused() {
		field.Background(p.Sheet).BorderColor(p.Accent).Shadow(0, 0, 0, 3, p.FocusHalo)
	} else if field.Hovered() {
		field.BorderColor(p.FieldHover)
	}
	return field
}
