package kit

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// Clickable returns a pointer-cursor ButtonBase, the root for custom buttons,
// rows and tabs.
func Clickable(c *ui.Context) ui.Element {
	return ui.ButtonBase(c).Cursor(ui.CursorPointer)
}

// PrimaryButton renders the signature full-pill primary capsule action.
func PrimaryButton(c *ui.Context, label string) ui.Element {
	return PrimaryButtonHeight(c, label, design.ControlHeightLarge)
}

// PrimaryButtonHeight renders a full-pill primary capsule at a custom height.
func PrimaryButtonHeight(c *ui.Context, label string, height float32) ui.Element {
	p := design.For(c.Theme())
	button := ui.PrimaryButton(c, label).Cursor(ui.CursorPointer).Height(height).
		Radius(design.RadiusPill).Padding(0, design.Space5).
		InsetShadow(0, 1, 0, 0, p.OnAccent.Alpha(0.22)).
		FontSize(design.TypeUISize).FontWeight(600).Transition(MotionPress)
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

// SecondaryButton renders a soft tonal capsule action paired beside PrimaryButton.
func SecondaryButton(c *ui.Context, label string) ui.Element {
	p := design.For(c.Theme())
	button := ui.Button(c, label).Cursor(ui.CursorPointer).Height(design.ControlHeightLarge).
		Padding(0, design.Space4).Radius(design.RadiusPill).
		Background(p.Field).Border(1, p.Rule.Alpha(0.7)).
		TextColor(p.Ink).FontSize(design.TypeSmallSize).FontWeight(500).Transition(MotionPress)
	if button.Hovered() {
		button.Background(p.Hover).BorderColor(p.Edge)
	}
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

// QuietButton renders a 32 DIP secondary capsule action for compact rows and dialogs.
func QuietButton(c *ui.Context, label string) ui.Element {
	p := design.For(c.Theme())
	button := ui.Button(c, label).Cursor(ui.CursorPointer).Height(design.ControlHeight).
		Padding(0, design.Space3).Radius(design.RadiusPill).
		Background(p.Field).Border(1, p.Rule.Alpha(0.65)).Shrink(0).
		TextColor(p.Ink).FontSize(design.TypeCaptionSize).Transition(MotionPress)
	if button.Hovered() {
		button.Background(p.Hover).BorderColor(p.Edge)
	}
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

// DangerButton renders a solid destructive capsule button for confirmation dialogs.
func DangerButton(c *ui.Context, label string) ui.Element {
	p := design.For(c.Theme())
	button := ui.Button(c, label).Cursor(ui.CursorPointer).Height(design.ControlHeightLarge).
		Padding(0, design.Space5).Radius(design.RadiusPill).
		Background(p.Danger).Border(0, ui.Transparent).
		InsetShadow(0, 1, 0, 0, p.OnAccent.Alpha(0.22)).
		TextColor(p.OnAccent).FontSize(design.TypeUISize).FontWeight(600).Transition(MotionPress)
	if button.Hovered() {
		button.Background(p.Danger.Alpha(0.88))
	}
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

// TextAction renders a compact ghost text button.
func TextAction(c *ui.Context, label string) ui.Element {
	t := c.Theme()
	button := ui.Button(c, label).Cursor(ui.CursorPointer).Height(design.ControlHeightSmall).
		Padding(0, design.Space2).Radius(design.RadiusTight).
		Background(ui.Transparent).Border(0, ui.Transparent).
		TextColor(t.TextMuted).FontSize(design.TypeCaptionSize).
		Justify(ui.Start).Transition(MotionPress)
	if button.Hovered() {
		button.Background(t.SurfaceHover).TextColor(t.Accent)
	}
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

// DangerAction renders a compact ghost destructive text button.
func DangerAction(c *ui.Context, label string) ui.Element {
	t := c.Theme()
	button := ui.Button(c, label).Cursor(ui.CursorPointer).Height(design.ControlHeightSmall).
		Padding(0, design.Space2).Radius(design.RadiusTight).
		Background(ui.Transparent).Border(0, ui.Transparent).
		TextColor(t.TextMuted).FontSize(design.TypeCaptionSize).
		Justify(ui.Start).Transition(MotionPress)
	if button.Hovered() {
		button.Background(t.Danger.Alpha(0.1)).TextColor(t.Danger)
	}
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

// IconButton renders a 28 DIP square ghost icon button with tooltip and label.
func IconButton(c *ui.Context, glyph *ui.SVG, label string) ui.Element {
	t := c.Theme()
	button := Clickable(c).Label(label).Size(design.ControlHeightSmall, design.ControlHeightSmall).
		Center().Radius(design.RadiusTight).Background(ui.Transparent).
		Transition(MotionPress).Tooltip(label)
	if button.Hovered() {
		button.Background(t.SurfaceHover)
	}
	if button.Pressed() {
		button.Scale(0.94, 0.94)
	}
	button.Children(func() {
		color := t.TextMuted
		if button.Hovered() {
			color = t.Text
		}
		ui.Icon(c, glyph).Size(15, 15).TextColor(color)
	})
	return button
}

// HeaderIconButton renders a 32 DIP ghost icon button for page headers and toolbars.
func HeaderIconButton(c *ui.Context, glyph *ui.SVG, label string) ui.Element {
	t := c.Theme()
	button := Clickable(c).Label(label).Size(design.ControlHeight, design.ControlHeight).
		Center().Radius(design.RadiusControl).Background(ui.Transparent).
		Transition(MotionPress).Tooltip(label)
	if button.Hovered() {
		button.Background(t.SurfaceHover)
	}
	if button.Pressed() {
		button.Scale(0.95, 0.95)
	}
	button.Children(func() {
		color := t.TextMuted
		if button.Hovered() {
			color = t.Text
		}
		ui.Icon(c, glyph).Size(16, 16).TextColor(color)
	})
	return button
}
