package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

// popMenu is the shared kit.PopMenu under the package-local name every
// overflow menu builder already uses.
type popMenu = kit.PopMenu

// moreMenuButton is the unified 24 pt three-dot menu trigger shared by chat
// turns, replies, and list rows so every overflow menu looks and behaves alike.
// Its rows are the app's own 132 DIP popover, not the platform menu. key names
// this one trigger among the others on screen, so only one menu is ever open.
func (c *writerController) moreMenuButton(key, label string, build func(*popMenu)) ui.Element {
	return kit.MoreMenuButton(c.app.overflowMenuKey, key, label, build)
}

// overlaySurface gives a floating panel the shared sheet face, hairline rule,
// overlay elevation step and overlay motion.
func overlaySurface(panel ui.Element) ui.Element {
	c := ui.Current()
	return kit.OverlaySurfaceWith(panel, kit.DeskFloatingStyle(c, 2))
}
