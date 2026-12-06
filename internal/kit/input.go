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
		Padding(0, design.Space3).Radius(radius).
		Background(p.Field).Border(1, p.Rule.Alpha(0.75)).
		TextColor(p.Ink).PlaceholderColor(p.InkTertiary).
		FontSize(design.TypeSmallSize).Transition(MotionSurface)
	if field.Hovered() && !field.Focused() {
		field.BorderColor(p.Edge)
	}
	if field.Focused() {
		field.Background(p.Sheet).BorderColor(p.Accent)
	}
	return field
}

// TextArea renders a desk-styled multi-line text area with consistent focus lift.
func TextArea(c *ui.Context, value *string) ui.Element {
	p := design.For(c.Theme())
	area := ui.TextArea(c, value).
		Padding(design.Space2, design.Space3).Radius(design.RadiusControl).
		Background(p.Field).Border(1, p.Rule.Alpha(0.75)).
		TextColor(p.Ink).PlaceholderColor(p.InkTertiary).
		FontSize(design.TypeSmallSize).LineHeight(design.TypeBodyLine).
		Transition(MotionSurface)
	if area.Hovered() && !area.Focused() {
		area.BorderColor(p.Edge)
	}
	if area.Focused() {
		area.Background(p.Sheet).BorderColor(p.Accent)
	}
	return area
}

// SearchField renders a unified desk search input with recessed rest well and
// lifted focus state.
func SearchField(c *ui.Context, query *string, placeholder string) ui.Element {
	p := design.For(c.Theme())
	field := ui.SearchField(c, query).Height(design.ControlHeight).
		Padding(0, design.Space3).Radius(design.RadiusControl).
		Background(p.Field).Border(1, p.Rule.Alpha(0.7)).
		TextColor(p.Ink).PlaceholderColor(p.InkTertiary).
		FontSize(design.TypeSmallSize).Transition(MotionSurface)
	if placeholder != "" {
		field.Placeholder(placeholder)
	}
	if field.Hovered() && !field.Focused() {
		field.BorderColor(p.Edge)
	}
	if field.Focused() {
		field.Background(p.Sheet).BorderColor(p.Accent)
	}
	return field
}
