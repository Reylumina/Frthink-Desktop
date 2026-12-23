package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// popMenu draws one app overflow menu in the 132 DIP popover the reply menu
// and the writer's more panel already use. MyGo's platform menu sizes itself
// to its widest label and drew a wide sheet here, out of step with every other
// menu in the product, so these menus are drawn as the app's own rows.
type popMenu struct {
	parts *ui.MenuParts
}

// Separator draws the product's hairline after an item.
func (m *popMenu) Separator() {
	divider()
}

// Item draws one row and runs onClick when it is chosen.
func (m *popMenu) Item(label string, onClick func()) {
	m.row(label, false, false, onClick)
}

// DangerItem draws one row in the danger color, for a row that deletes.
func (m *popMenu) DangerItem(label string, onClick func()) {
	m.row(label, true, false, onClick)
}

// DisabledItem draws one row that cannot be chosen.
func (m *popMenu) DisabledItem(label string, disabled bool, onClick func()) {
	m.row(label, false, disabled, onClick)
}

func (m *popMenu) row(label string, danger, disabled bool, onClick func()) {
	c := ui.Current()
	it := m.parts.Item().Style(
		style.Cursor(style.CursorPointer),
		style.Width(style.Fill),
		style.Height(ControlHeight),
		style.Padding(0, Space2),
		style.Radius(RadiusTight),
		style.Justify(style.Start),
		style.Align(style.Center),
		deskStyle(c, func(p design.Palette) style.Attr {
			hover := p.Hover
			if danger {
				hover = p.DangerHover
			}
			if disabled {
				hover = style.Transparent
			}
			return style.Of(
				style.Hover(style.Background(hover)),
				style.Focused(style.Background(hover)),
			)
		}),
		motionPress,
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
			style.FontSize(TypeSmallSize),
			style.MaxLines(1),
			deskStyle(c, func(p design.Palette) style.Attr {
				textColor := p.Ink
				if danger {
					textColor = p.Danger
				}
				if disabled {
					textColor = p.InkTertiary
				}
				return style.TextColor(textColor)
			}),
		)
	})
}

// moreMenuButton is the unified 24 pt three-dot menu trigger shared by chat
// turns, replies, and list rows so every overflow menu looks and behaves alike.
// Its rows are the app's own 132 DIP popover, not the platform menu. key names
// this one trigger among the others on screen, so only one menu is ever open.
func (a *App) moreMenuButton(key, label string, build func(*popMenu)) ui.Element {
	c := ui.Current()
	open := ui.NewSignal(a.overflowMenuKey.Peek() == key)
	ui.Watch(open.Get, func(v, _ bool) {
		if v {
			a.overflowMenuKey.Set(key)
		} else if a.overflowMenuKey.Peek() == key {
			a.overflowMenuKey.Set("")
		}
	})
	ui.Watch(a.overflowMenuKey.Get, func(current, _ string) {
		if current != key && open.Peek() {
			open.Set(false)
		}
	})
	m := ui.MenuBase(open)
	trigger := m.Trigger.Style(
		style.Cursor(style.CursorPointer),
		style.Width(24),
		style.Height(24),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Radius(RadiusTight),
		style.BorderWidth(0),
		style.BorderColor(style.Transparent),
		deskStyle(c, func(p design.Palette) style.Attr {
			bg := style.Transparent
			if open.Get() {
				bg = p.Hover
			}
			return style.Of(
				style.Background(bg),
				style.Hover(style.Background(p.Hover)),
				style.Pressed(style.Scale(0.92)),
			)
		}),
		motionPress,
	).Label(label).Tooltip(label)
	trigger.Children(func() {
		ui.Icon(iconMore).Style(
			style.Width(14),
			style.Height(14),
			deskStyle(c, func(p design.Palette) style.Attr {
				color := p.InkTertiary
				if open.Get() {
					color = p.Ink
				}
				return style.Of(
					style.TextColor(color),
					style.GroupHover(style.TextColor(p.Ink)),
				)
			}),
		)
	})
	m.Popup(func(panel ui.Element) {
		stylePopover(panel, 132, Space2).Style(style.Gap(1))
		build(&popMenu{parts: m})
	})
	return trigger
}

// overlaySurface gives a floating panel the shared sheet face, hairline rule,
// overlay elevation step and overlay motion.
func overlaySurface(panel ui.Element) ui.Element {
	c := ui.Current()
	return panel.Style(
		style.Radius(RadiusSheet),
		motionOverlay,
		deskFloatingStyle(c, 2),
	)
}

// stylePopover gives a popover panel the floating surface: the sheet face, a
// 1 pt rule, the overlay step of the elevation ladder and the overlay motion.
// Every popover in the app builds on it so they cannot drift apart.
func stylePopover(panel ui.Element, width, padding float32) ui.Element {
	return overlaySurface(panel.Style(style.Margin(6, 0, 0, 0), style.Width(width), style.Padding(padding)))
}

// railSelectionPill paints the active selection pill shared by the main sidebar
// and settings rail so both rails share one surface treatment in light and dark mode.
func railSelectionPill(key string) {
	c := ui.Current()
	ui.Box().Key(key).Style(
		style.Position(style.Absolute),
		style.Top(0),
		style.Right(0),
		style.Bottom(0),
		style.Left(0),
		style.ZIndex(0),
		style.Radius(RadiusControl),
		deskFloatingStyle(c, 1),
	).IgnoreInput(true)
}
