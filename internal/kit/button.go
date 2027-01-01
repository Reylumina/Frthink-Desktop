package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// Clickable returns a pointer-cursor ButtonBase, the root for custom buttons,
// rows and tabs.
func Clickable() ui.Element {
	return ui.ButtonBase().Style(s.Cursor(s.CursorPointer))
}

// PrimaryButton renders the signature full-pill primary capsule action.
func PrimaryButton(label string) ui.Element {
	return PrimaryButtonHeight(label, design.ControlHeightLarge)
}

// PrimaryButtonHeight renders a full-pill primary capsule at a custom height.
func PrimaryButtonHeight(label string, height float32) ui.Element {
	c := ui.Current()
	return ui.PrimaryButton(label).Style(
		s.Cursor(s.CursorPointer),
		s.Height(height),
		s.Radius(design.RadiusPill),
		s.Padding(0, design.Space5),
		s.FontSize(design.TypeUISize),
		s.FontWeight(600),
		MotionPress,
		ThemeStyle(c, func(t *ui.Theme, p design.Palette) s.Attr {
			attrs := s.Of(
				s.Background(p.Accent),
				s.TextColor(p.OnAccent),
				s.Hover(s.Background(p.AccentHover)),
				s.Pressed(
					s.Background(p.AccentPressed),
					s.Scale(0.97),
				),
			)
			if t.Dark {
				return attrs
			}
			return s.Of(
				attrs,
				s.Shadow(liftShadow(p.ShadowControl)),
			)
		}),
	)
}

// SecondaryButton renders a crisp tonal capsule action paired beside PrimaryButton.
func SecondaryButton(label string) ui.Element {
	return tonalCapsuleButton(
		label,
		design.ControlHeightLarge,
		design.Space4,
		design.TypeSmallSize,
		false,
	)
}

// QuietButton renders a 32 DIP secondary capsule action for compact rows and dialogs.
func QuietButton(label string) ui.Element {
	return tonalCapsuleButton(
		label,
		design.ControlHeight,
		design.Space3,
		design.TypeCaptionSize,
		true,
	)
}

func tonalCapsuleButton(label string, height, paddingX, fontSize float32, shrink bool) ui.Element {
	c := ui.Current()
	return ui.Button(label).Style(
		s.Cursor(s.CursorPointer),
		s.Height(height),
		s.Padding(0, paddingX),
		s.Radius(design.RadiusPill),
		s.FontSize(fontSize),
		s.FontWeight(500),
		s.When(shrink, s.NoShrink(true)),
		MotionPress,
		ThemeStyle(c, func(t *ui.Theme, p design.Palette) s.Attr {
			attrs := s.Of(
				s.Background(p.Sheet),
				s.BorderWidth(1),
				s.BorderColor(p.FieldBorder),
				s.TextColor(p.Ink),
				s.Hover(
					s.Background(p.Hover),
					s.BorderColor(p.ControlHoverBorder),
				),
				s.Pressed(
					s.Background(p.Pressed),
					s.Scale(0.97),
				),
			)
			if t.Dark {
				return attrs
			}
			return s.Of(
				attrs,
				s.Shadow(liftShadow(p.ShadowFaint)),
			)
		}),
	)
}

// DangerButton renders a solid destructive capsule button for confirmation dialogs.
func DangerButton(label string) ui.Element {
	c := ui.Current()
	return ui.Button(label).Style(
		s.Cursor(s.CursorPointer),
		s.Height(design.ControlHeightLarge),
		s.Padding(0, design.Space5),
		s.Radius(design.RadiusPill),
		s.FontSize(design.TypeUISize),
		s.FontWeight(600),
		MotionPress,
		DeskStyle(c, func(p design.Palette) s.Attr {
			hover := p.Danger.MixOklab(p.Ink, 0.10)
			pressed := p.Danger.MixOklab(p.Ink, 0.20)
			return s.Of(
				s.Background(p.Danger),
				s.TextColor(p.OnAccent),
				s.Hover(s.Background(hover)),
				s.Pressed(
					s.Background(pressed),
					s.Scale(0.97),
				),
			)
		}),
	)
}

// TextAction renders a compact ghost text button.
func TextAction(label string) ui.Element {
	c := ui.Current()
	return ui.Button(label).Style(
		s.Cursor(s.CursorPointer),
		s.Height(design.ControlHeightSmall),
		s.Padding(0, design.Space2),
		s.Radius(design.RadiusTight),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.BorderColor(s.Transparent),
		s.FontSize(design.TypeCaptionSize),
		s.FontWeight(500),
		s.Justify(s.Start),
		MotionPress,
		DeskStyle(c, func(p design.Palette) s.Attr {
			return s.Of(
				s.TextColor(p.InkMuted),
				s.Hover(
					s.Background(p.Hover),
					s.TextColor(p.Ink),
				),
				s.Pressed(
					s.Background(p.Pressed),
					s.Scale(0.97),
				),
			)
		}),
	)
}

// DangerAction renders a compact ghost destructive text button.
func DangerAction(label string) ui.Element {
	c := ui.Current()
	return ui.Button(label).Style(
		s.Cursor(s.CursorPointer),
		s.Height(design.ControlHeightSmall),
		s.Padding(0, design.Space2),
		s.Radius(design.RadiusTight),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.BorderColor(s.Transparent),
		s.FontSize(design.TypeCaptionSize),
		s.Justify(s.Start),
		MotionPress,
		DeskStyle(c, func(p design.Palette) s.Attr {
			return s.Of(
				s.TextColor(p.InkMuted),
				s.Hover(
					s.Background(p.DangerHover),
					s.TextColor(p.Danger),
				),
				s.Pressed(s.Scale(0.97)),
			)
		}),
	)
}

// IconButton renders a 28 DIP square ghost icon button with tooltip and label.
func IconButton(glyph *ui.SVG, label string) ui.Element {
	return GhostIconButton(glyph, label, design.ControlHeightSmall, design.RadiusTight, 15)
}

// HeaderIconButton renders a 32 DIP ghost icon button for page headers and toolbars.
func HeaderIconButton(glyph *ui.SVG, label string) ui.Element {
	return GhostIconButton(glyph, label, design.ControlHeight, design.RadiusControl, 16)
}

// PopoverIconButtonConfig customizes the active state or click handling of a
// header icon that owns a popover. The zero value toggles open and highlights
// while the popover is showing.
type PopoverIconButtonConfig struct {
	Active  func() bool
	OnClick func()
}

// PopoverIconButton renders a header ghost icon whose selected face follows
// open and whose click toggles the anchored popover.
func PopoverIconButton(
	glyph *ui.SVG,
	label string,
	open *ui.Signal[bool],
	panel func(ui.Element),
	configs ...PopoverIconButtonConfig,
) ui.Element {
	c := ui.Current()
	var config PopoverIconButtonConfig
	if len(configs) > 0 {
		config = configs[0]
	}
	active := config.Active
	if active == nil {
		active = func() bool { return open != nil && open.Get() }
	}
	button := HeaderIconButton(glyph, label)
	button.Style(DeskStyle(c, func(p design.Palette) s.Attr {
		if active() {
			return s.Background(p.Selected)
		}
		return s.Attr{}
	}))
	button.OnClick(func() {
		if config.OnClick != nil {
			config.OnClick()
			return
		}
		if open != nil {
			open.Set(!open.Peek())
		}
	})
	if open != nil && panel != nil {
		ui.PopoverBase(button, open, panel)
	}
	return button
}

// GhostIconButton renders a transparent square icon target that takes a quiet
// neutral fill on hover and a small press scale. Every icon-only action shares
// this face so row, header and transcript controls stay on one geometry.
func GhostIconButton(glyph *ui.SVG, label string, size, radius, iconSize float32) ui.Element {
	c := ui.Current()
	button := Clickable().Label(label).Group().Style(
		s.Width(size),
		s.Height(size),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(radius),
		s.Background(s.Transparent),
		MotionPress,
		DeskStyle(c, func(p design.Palette) s.Attr {
			return s.Of(
				s.Hover(s.Background(p.Hover)),
				s.Pressed(s.Background(p.Pressed)),
			)
		}),
	).Tooltip(label)
	button.Children(func() {
		ui.Icon(glyph).Style(
			s.Width(iconSize),
			s.Height(iconSize),
			DeskStyle(c, func(p design.Palette) s.Attr {
				return s.Of(
					s.TextColor(p.InkMuted),
					s.GroupHover(s.TextColor(p.Ink)),
				)
			}),
		)
	})
	return button
}
