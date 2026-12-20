package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

// popMenu draws one app overflow menu in the 132 DIP popover the reply menu
// and the writer's more panel already use. MyGo's platform menu sizes itself
// to its widest label and drew a wide sheet here, out of step with every other
// menu in the product, so these menus are drawn as the app's own rows.
type popMenu struct {
	c     *ui.Context
	parts ui.MenuParts
	p     palette
}

// Separator draws the product's hairline after an item.
func (m *popMenu) Separator() { divider(m.c) }

// Item draws one row and reports whether it was chosen.
func (m *popMenu) Item(label string) bool { return m.row(label, false, false) }

// DangerItem draws one row in the danger color, for a row that deletes.
func (m *popMenu) DangerItem(label string) bool { return m.row(label, true, false) }

// DisabledItem draws one row that cannot be chosen.
func (m *popMenu) DisabledItem(label string, disabled bool) bool {
	return m.row(label, false, disabled)
}

func (m *popMenu) row(label string, danger, disabled bool) bool {
	p := m.p
	it := m.parts.Item().Cursor(ui.CursorPointer).FillWidth().Height(ControlHeight).
		Padding(0, Space2).Radius(RadiusTight).Justify(ui.Start).
		AlignItems(ui.Center).Transition(motionPress)
	textColor := p.Ink
	if danger {
		textColor = p.Danger
	}
	if disabled {
		textColor = p.InkTertiary
	}
	if it.Highlighted() || it.Hovered() {
		if danger {
			it.Background(p.DangerHover)
		} else {
			it.Background(p.Hover)
		}
	}
	it.Children(func() {
		ui.Text(m.c, label).FontSize(TypeSmallSize).TextColor(textColor).MaxLines(1)
	})
	if disabled {
		return false
	}
	return it.Clicked()
}

// moreMenuButton is the unified 24 pt three-dot menu trigger shared by chat
// turns, replies, and list rows so every overflow menu looks and behaves alike.
// Its rows are the app's own 132 DIP popover, not the platform menu. key names
// this one trigger among the others on screen, so only one menu is ever open.
func (a *App) moreMenuButton(c *ui.Context, key, label string, build func(*popMenu)) ui.Element {
	p := deskPalette(c.Theme())
	open := a.overflowMenuKey == key
	m := ui.MenuBase(c, &open)
	trigger := m.Trigger.Cursor(ui.CursorPointer).Label(label).Tooltip(label).
		Size(24, 24).Center().Radius(RadiusTight).
		Background(ui.Transparent).Border(0, ui.Transparent).Transition(motionPress)
	color := p.InkTertiary
	if open || trigger.Hovered() {
		trigger.Background(p.Hover)
		color = p.Ink
	}
	if trigger.Pressed() {
		trigger.Scale(0.92, 0.92)
	}
	trigger.Children(func() {
		ui.Icon(c, iconMore).Size(14, 14).TextColor(color)
	})
	m.Popup(func(panel ui.Element) {
		stylePopover(c, panel, 132, Space2).Gap(1)
		build(&popMenu{c: c, parts: m, p: p})
	})
	// MyGo closes the menu in the popup for Escape, Tab, an outside press and a
	// chosen row, after writing the closed state into open. Copy it back only
	// now, or the next build reads a stale key and reopens the menu.
	if open {
		a.overflowMenuKey = key
	} else if a.overflowMenuKey == key {
		a.overflowMenuKey = ""
	}
	return trigger
}

// overlaySurface gives a floating panel the shared sheet face, hairline rule,
// overlay elevation step and overlay motion.
func overlaySurface(c *ui.Context, panel ui.Element) ui.Element {
	p := deskPalette(c.Theme())
	surface := kit.ApplySurfaceBevel(panel.Background(p.Sheet).Radius(RadiusSheet), p)
	return kit.ElevateOverlay(surface.Transition(motionOverlay), p, 2)
}

// stylePopover gives a popover panel the floating surface: the sheet face, a
// 1 pt rule, the overlay step of the elevation ladder and the overlay motion.
// Every popover in the app builds on it so they cannot drift apart.
func stylePopover(c *ui.Context, panel ui.Element, width, padding float32) ui.Element {
	return overlaySurface(c, panel.Margin(6, 0, 0, 0).Width(width).Padding(padding))
}

// railSelectionPill paints the active selection pill shared by the main sidebar
// and settings rail so both rails share one surface treatment in light and dark mode.
func railSelectionPill(c *ui.Context, key string, p palette) {
	pill := ui.Box(c).Key(key).Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(0).Radius(RadiusControl).
		IgnoreInput(true).
		Background(p.Sheet)
	kit.ElevateOverlay(pill, p, 1)
	kit.ApplySurfaceBevel(pill, p)
}
