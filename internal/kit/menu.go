package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// PopMenu draws one app overflow menu in the 132 DIP popover the reply menu
// and the writer's more panel already use. MyGo's platform menu sizes itself
// to its widest label and drew a wide sheet here, out of step with every other
// menu in the product, so these menus are drawn as the app's own rows.
type PopMenu struct {
	parts *ui.MenuParts
}

// Separator draws the product's hairline after an item.
func (m *PopMenu) Separator() {
	HairlineRule()
}

// Item draws one row and runs onClick when it is chosen.
func (m *PopMenu) Item(label string, onClick func()) {
	m.row(label, false, false, onClick)
}

// DangerItem draws one row in the danger color, for a row that deletes.
func (m *PopMenu) DangerItem(label string, onClick func()) {
	m.row(label, true, false, onClick)
}

// DisabledItem draws one row that cannot be chosen.
func (m *PopMenu) DisabledItem(label string, disabled bool, onClick func()) {
	m.row(label, false, disabled, onClick)
}

func (m *PopMenu) row(label string, danger, disabled bool, onClick func()) {
	c := ui.Current()
	it := m.parts.Item().Style(
		s.Cursor(s.CursorPointer),
		s.Width(s.Fill),
		s.Height(design.ControlHeight),
		s.Padding(0, design.Space2),
		s.Radius(design.RadiusTight),
		s.Justify(s.Start),
		s.Align(s.Center),
		DeskStyle(c, func(p design.Palette) s.Attr {
			hover := p.Hover
			if danger {
				hover = p.DangerHover
			}
			if disabled {
				hover = s.Transparent
			}
			return s.Of(
				s.Hover(s.Background(hover)),
				s.Focused(s.Background(hover)),
			)
		}),
		MotionPress,
	)
	it.Disabled(disabled)
	if !disabled && onClick != nil {
		it.OnClick(func() {
			m.parts.Close()
			onClick()
		})
	}
	it.Children(func() {
		ui.Text(label).Style(
			s.FontSize(design.TypeSmallSize),
			s.MaxLines(1),
			DeskStyle(c, func(p design.Palette) s.Attr {
				textColor := p.Ink
				if danger {
					textColor = p.Danger
				}
				if disabled {
					textColor = p.InkTertiary
				}
				return s.TextColor(textColor)
			}),
		)
	})
}

// MoreMenuButton is the unified 24 pt three-dot menu trigger shared by chat
// turns, replies, and list rows so every overflow menu looks and behaves alike.
// Its rows are the app's own 132 DIP popover, not the platform menu. key names
// this one trigger among the others on screen, so only one menu is ever open.
func MoreMenuButton(overflowKey *ui.Signal[string], key, label string, build func(*PopMenu)) ui.Element {
	c := ui.Current()
	open := ui.NewSignal(overflowKey.Peek() == key)
	ui.Watch(open.Get, func(v, _ bool) {
		if v {
			overflowKey.Set(key)
		} else if overflowKey.Peek() == key {
			overflowKey.Set("")
		}
	})
	ui.Watch(overflowKey.Get, func(current, _ string) {
		if current != key && open.Peek() {
			open.Set(false)
		}
	})
	m := ui.MenuBase(open)
	trigger := m.Trigger.Style(
		s.Cursor(s.CursorPointer),
		s.Width(24),
		s.Height(24),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(design.RadiusTight),
		s.BorderWidth(0),
		s.BorderColor(s.Transparent),
		DeskStyle(c, func(p design.Palette) s.Attr {
			bg := s.Transparent
			if open.Get() {
				bg = p.Hover
			}
			return s.Of(
				s.Background(bg),
				s.Hover(s.Background(p.Hover)),
				s.Pressed(s.Scale(0.92)),
			)
		}),
		MotionPress,
	).Label(label).Tooltip(label)
	trigger.Children(func() {
		ui.Icon(IconMore).Style(
			s.Width(14),
			s.Height(14),
			DeskStyle(c, func(p design.Palette) s.Attr {
				color := p.InkTertiary
				if open.Get() {
					color = p.Ink
				}
				return s.Of(
					s.TextColor(color),
					s.GroupHover(s.TextColor(p.Ink)),
				)
			}),
		)
	})
	m.Popup(func(panel ui.Element) {
		StylePopover(panel, 132, design.Space2).Style(s.Gap(1))
		build(&PopMenu{parts: m})
	})
	return trigger
}

// OverlaySurface gives a floating panel the shared sheet face, hairline rule,
// overlay elevation step and overlay motion.
func OverlaySurface(panel ui.Element) ui.Element {
	c := ui.Current()
	return OverlaySurfaceWith(panel, DeskFloatingStyle(c, 2))
}

// OverlaySurfaceWith gives a floating panel the shared sheet radius and
// overlay motion around a floating face the caller resolved from the active
// palette. OverlaySurface is the standard composition; this seam lets a
// package that owns its palette alias keep the face while sharing the rest.
func OverlaySurfaceWith(panel ui.Element, floating s.Attr) ui.Element {
	return panel.Style(
		s.Radius(design.RadiusSheet),
		MotionOverlay,
		floating,
	)
}

// StylePopover gives a popover panel the floating surface: the sheet face, a
// 1 pt rule, the overlay step of the elevation ladder and the overlay motion.
// Every popover in the app builds on it so they cannot drift apart.
func StylePopover(panel ui.Element, width, padding float32) ui.Element {
	return OverlaySurface(panel.Style(s.Margin(6, 0, 0, 0), s.Width(width), s.Padding(padding)))
}

// RailSelectionPill paints the active selection pill shared by the main sidebar
// and settings rail so both rails share one surface treatment in light and dark mode.
func RailSelectionPill(key string) {
	c := ui.Current()
	ui.Box().Key(key).Style(
		s.Position(s.Absolute),
		s.Top(0),
		s.Right(0),
		s.Bottom(0),
		s.Left(0),
		s.ZIndex(0),
		s.Radius(design.RadiusControl),
		DeskFloatingStyle(c, 1),
	).IgnoreInput(true)
}
