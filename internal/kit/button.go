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
	t := c.Theme()
	p := design.For(t)
	button := ui.PrimaryButton(c, label).Cursor(ui.CursorPointer).Height(height).
		Radius(design.RadiusPill).Padding(0, design.Space5).
		Background(p.Accent).TextColor(p.OnAccent).
		FontSize(design.TypeUISize).FontWeight(600).Transition(MotionPress)
	if !t.Dark {
		button.Shadow(0, 1, 2, 0, p.ShadowControl)
	}
	if button.Hovered() {
		button.Background(p.AccentHover)
	}
	if button.Pressed() {
		button.Background(p.AccentPressed).Scale(0.97, 0.97)
	}
	return button
}

// SecondaryButton renders a crisp tonal capsule action paired beside PrimaryButton.
func SecondaryButton(c *ui.Context, label string) ui.Element {
	return tonalCapsuleButton(c, label, design.ControlHeightLarge, design.Space4, design.TypeSmallSize, false)
}

// QuietButton renders a 32 DIP secondary capsule action for compact rows and dialogs.
func QuietButton(c *ui.Context, label string) ui.Element {
	return tonalCapsuleButton(c, label, design.ControlHeight, design.Space3, design.TypeCaptionSize, true)
}

func tonalCapsuleButton(c *ui.Context, label string, height, padX, fontSize float32, shrink bool) ui.Element {
	t := c.Theme()
	p := design.For(t)
	button := ui.Button(c, label).Cursor(ui.CursorPointer).Height(height).
		Padding(0, padX).Radius(design.RadiusPill).
		Background(p.Sheet).Border(1, p.FieldBorder).
		TextColor(p.Ink).FontSize(fontSize).FontWeight(500).Transition(MotionPress)
	if shrink {
		button.Shrink(0)
	}
	if !t.Dark {
		button.Shadow(0, 1, 2, 0, p.ShadowFaint)
	}
	if button.Hovered() {
		button.Background(p.Hover).BorderColor(p.ControlHoverBorder)
	}
	if button.Pressed() {
		button.Background(p.Pressed).Scale(0.97, 0.97)
	}
	return button
}

// DangerButton renders a solid destructive capsule button for confirmation dialogs.
func DangerButton(c *ui.Context, label string) ui.Element {
	t := c.Theme()
	p := design.For(t)
	hover := p.Danger.MixOklab(p.Ink, 0.10)
	pressed := p.Danger.MixOklab(p.Ink, 0.20)
	button := ui.Button(c, label).Cursor(ui.CursorPointer).Height(design.ControlHeightLarge).
		Padding(0, design.Space5).Radius(design.RadiusPill).
		Background(p.Danger).
		TextColor(p.OnAccent).FontSize(design.TypeUISize).FontWeight(600).Transition(MotionPress)
	if button.Hovered() {
		button.Background(hover)
	}
	if button.Pressed() {
		button.Background(pressed).Scale(0.97, 0.97)
	}
	return button
}

// TextAction renders a compact ghost text button.
func TextAction(c *ui.Context, label string) ui.Element {
	p := design.For(c.Theme())
	button := ui.Button(c, label).Cursor(ui.CursorPointer).Height(design.ControlHeightSmall).
		Padding(0, design.Space2).Radius(design.RadiusTight).
		Background(ui.Transparent).Border(0, ui.Transparent).
		TextColor(p.InkMuted).FontSize(design.TypeCaptionSize).FontWeight(500).
		Justify(ui.Start).Transition(MotionPress)
	if button.Hovered() {
		button.Background(p.Hover).TextColor(p.Ink)
	}
	if button.Pressed() {
		button.Background(p.Pressed).Scale(0.97, 0.97)
	}
	return button
}

// DangerAction renders a compact ghost destructive text button.
func DangerAction(c *ui.Context, label string) ui.Element {
	p := design.For(c.Theme())
	button := ui.Button(c, label).Cursor(ui.CursorPointer).Height(design.ControlHeightSmall).
		Padding(0, design.Space2).Radius(design.RadiusTight).
		Background(ui.Transparent).Border(0, ui.Transparent).
		TextColor(p.InkMuted).FontSize(design.TypeCaptionSize).
		Justify(ui.Start).Transition(MotionPress)
	if button.Hovered() {
		button.Background(p.DangerHover).TextColor(p.Danger)
	}
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

// IconButton renders a 28 DIP square ghost icon button with tooltip and label.
func IconButton(c *ui.Context, glyph *ui.SVG, label string) ui.Element {
	return GhostIconButton(c, glyph, label, design.ControlHeightSmall, design.RadiusTight, 15)
}

// HeaderIconButton renders a 32 DIP ghost icon button for page headers and toolbars.
func HeaderIconButton(c *ui.Context, glyph *ui.SVG, label string) ui.Element {
	return GhostIconButton(c, glyph, label, design.ControlHeight, design.RadiusControl, 16)
}

// GhostIconButton renders a transparent square icon target that takes a quiet
// neutral fill on hover and a small press scale. Every icon-only action shares
// this face so row, header and transcript controls stay on one geometry.
func GhostIconButton(c *ui.Context, glyph *ui.SVG, label string, size, radius, iconSize float32) ui.Element {
	p := design.For(c.Theme())
	button := Clickable(c).Label(label).Size(size, size).
		Center().Radius(radius).Background(ui.Transparent).
		Transition(MotionPress).Tooltip(label)
	if button.Pressed() {
		button.Background(p.Pressed)
	} else if button.Hovered() {
		button.Background(p.Hover)
	}
	button.Children(func() {
		color := p.InkMuted
		if button.Hovered() {
			color = p.Ink
		}
		ui.Icon(c, glyph).Size(iconSize, iconSize).TextColor(color)
	})
	return button
}
