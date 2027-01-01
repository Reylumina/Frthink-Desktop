package kit

import (
	"maps"
	"slices"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// PopMenu draws one app overflow menu in the 132 DIP popover the reply menu
// and the writer's more panel already use. MyGo's platform menu sizes itself
// to its widest label and drew a wide sheet here, out of step with every other
// menu in the product, so these menus are drawn as the app's own rows.
type PopMenu struct {
	parts   *ui.MenuParts
	dismiss func()
}

// Item draws one row and runs onClick when it is chosen.
func (m *PopMenu) Item(label string, onClick func()) {
	m.renderRow(label, false, false, onClick)
}

// DangerItem draws one row in the danger color, for a row that deletes.
func (m *PopMenu) DangerItem(label string, onClick func()) {
	m.renderRow(label, true, false, onClick)
}

// DisabledItem draws one row that cannot be chosen.
func (m *PopMenu) DisabledItem(label string, disabled bool, onClick func()) {
	m.renderRow(label, false, disabled, onClick)
}

func (m *PopMenu) renderRow(label string, danger, disabled bool, onClick func()) {
	c := ui.Current()
	item := m.parts.Item().Style(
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
	item.Disabled(disabled)
	if !disabled && onClick != nil {
		item.OnClick(func() {
			m.parts.Close()
			if m.dismiss != nil {
				m.dismiss()
			}
			onClick()
		})
	}
	item.Children(func() {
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

// moreMenuHub keeps one open signal per key for a shared overflow key. A
// rebuild reattaches to the signal that already carries the menu's state
// instead of seeding a new signal from a key whose latest change may not have
// been observed yet: MyGo runs a parent's rebuild before its children's
// watches, so a per-build signal could restore a dismissed menu or let a
// dismissed menu reopen.
type moreMenuHub struct {
	overflow *ui.Signal[string]
	signals  map[string]*ui.Signal[bool]
	refs     map[string]int
	// active is the key the hub holds open.
	active string
}

var moreMenuHubs sync.Map // map[*ui.Signal[string]]*moreMenuHub

func moreMenuHubFor(overflowKey *ui.Signal[string]) *moreMenuHub {
	if hub, ok := moreMenuHubs.Load(overflowKey); ok {
		return hub.(*moreMenuHub)
	}
	hub := &moreMenuHub{
		overflow: overflowKey,
		signals:  make(map[string]*ui.Signal[bool]),
		refs:     make(map[string]int),
	}
	actual, _ := moreMenuHubs.LoadOrStore(overflowKey, hub)
	return actual.(*moreMenuHub)
}

func (h *moreMenuHub) acquire(key string) *ui.Signal[bool] {
	open := h.signals[key]
	if open == nil {
		open = ui.NewSignal(h.overflow.Peek() == key)
		h.signals[key] = open
	}
	h.refs[key]++
	return open
}

func (h *moreMenuHub) release(c *ui.Context, key string) {
	if h.refs[key] > 0 {
		h.refs[key]--
	}
	if h.refs[key] > 0 {
		return
	}
	delete(h.refs, key)
	// A rebuild replaces the old branch before the next frame; wait for it
	// so a kept trigger keeps its signal and a removed one releases its key.
	c.Post(func() { h.prune(key) })
}

func (h *moreMenuHub) prune(key string) {
	if h.refs[key] > 0 {
		return
	}
	if h.active == key {
		h.active = ""
		if h.overflow.Peek() == key {
			h.overflow.Set("")
		}
	}
	if open := h.signals[key]; open != nil {
		if open.Peek() {
			open.Set(false)
		}
		delete(h.signals, key)
	}
	if len(h.refs) == 0 && len(h.signals) == 0 {
		moreMenuHubs.CompareAndDelete(h.overflow, h)
	}
}

// activate makes key the one open menu, closing every other stable signal and
// publishing the key for the rest of the app.
func (h *moreMenuHub) activate(key string) {
	for candidate, open := range h.signals {
		if candidate != key && open.Peek() {
			open.Set(false)
		}
	}
	h.active = key
	if h.overflow.Peek() != key {
		h.overflow.Set(key)
	}
}

// dismiss closes one menu's stable signal and the shared overflow key before
// the chosen item's handler runs, so the handler observes a closed menu.
func (h *moreMenuHub) dismiss(key string, open *ui.Signal[bool]) {
	if open.Peek() {
		open.Set(false)
	}
	if h.active == key {
		h.active = ""
	}
	if h.overflow.Peek() == key {
		h.overflow.Set("")
	}
}

// reconcile converges the stable key signals and the shared overflow key.
// A signal turning true is a user opening that menu and wins; otherwise a
// change to the shared key comes from the app or a sibling and wins. Called
// from a watch's apply, it may write signals without being an owned write.
func (h *moreMenuHub) reconcile(key string, open *ui.Signal[bool]) {
	if h.adopt(key, open) {
		return
	}
	if h.adoptExternalOverflow() {
		return
	}
	if winner := h.nextOpenKey(); winner != "" {
		h.activate(winner)
		return
	}
	h.closeStaleActive()
	h.syncOverflow()
}

// adopt registers the watched signal and lets a menu the user just opened win
// immediately; it reports whether that consumed this reconcile.
func (h *moreMenuHub) adopt(key string, open *ui.Signal[bool]) bool {
	if h.signals[key] == nil {
		h.signals[key] = open
	}
	// The watch that brought us here may be reacting to its own menu opening,
	// which is the freshest user intent and wins over every other signal.
	signal := h.signals[key]
	if key == h.active || signal == nil || !signal.Peek() {
		return false
	}
	h.activate(key)
	return true
}

// adoptExternalOverflow lets a shared-key change from the app or a sibling win
// when it names a signal that is already open.
func (h *moreMenuHub) adoptExternalOverflow() bool {
	current := h.overflow.Peek()
	if current == "" || current == h.active {
		return false
	}
	target := h.signals[current]
	if target == nil || !target.Peek() {
		return false
	}
	h.activate(current)
	return true
}

// nextOpenKey picks the lexicographically first open menu other than the
// active one, so sibling signals converge deterministically.
func (h *moreMenuHub) nextOpenKey() string {
	for _, candidate := range slices.Sorted(maps.Keys(h.signals)) {
		if candidate != h.active && h.signals[candidate].Peek() {
			return candidate
		}
	}
	return ""
}

func (h *moreMenuHub) closeStaleActive() {
	if h.active == "" {
		return
	}
	active := h.signals[h.active]
	if active == nil || active.Peek() {
		return
	}
	closed := h.active
	h.active = ""
	if h.overflow.Peek() == closed {
		h.overflow.Set("")
	}
}

func (h *moreMenuHub) syncOverflow() {
	current := h.overflow.Peek()
	if current == h.active {
		return
	}
	if active := h.signals[h.active]; h.active != "" && active != nil && active.Peek() {
		active.Set(false)
	}
	h.active = current
	if current == "" {
		return
	}
	if target := h.signals[current]; target != nil && !target.Peek() {
		target.Set(true)
	}
}

type moreMenuSnapshot struct {
	open    bool
	current string
}

// MoreMenuButton is the unified 24 pt three-dot menu trigger shared by chat
// turns, replies, and list rows so every overflow menu looks and behaves alike.
// Its rows are the app's own 132 DIP popover, not the platform menu. key names
// this one trigger among the others on screen, so only one menu is ever open.
func MoreMenuButton(overflowKey *ui.Signal[string], key, label string, build func(*PopMenu)) ui.Element {
	c := ui.Current()
	hub := moreMenuHubFor(overflowKey)
	open := hub.acquire(key)
	ui.OnCleanup(func() { hub.release(c, key) })
	ui.Watch(func() moreMenuSnapshot {
		return moreMenuSnapshot{open: open.Get(), current: hub.overflow.Get()}
	}, func(moreMenuSnapshot, moreMenuSnapshot) {
		hub.reconcile(key, open)
	})
	menu := ui.MenuBase(open)
	trigger := menu.Trigger.Style(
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
	menu.Popup(func(panel ui.Element) {
		StylePopover(panel, 132, design.Space2).Style(s.Gap(1))
		build(&PopMenu{parts: menu, dismiss: func() { hub.dismiss(key, open) }})
	})
	return trigger
}

// OverlaySurfaceWith gives a floating panel the shared sheet radius and
// overlay motion around a floating face the caller resolved from the active
// palette, so packages that own a palette alias share the standard surface
// treatment.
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
	c := ui.Current()
	// MyGo anchors a layer to the root panel's edges and ignores the root's
	// own margin, so the clearance has to live inside the root box. The
	// transparent root reserves the same strip above and below the face;
	// the face paints the sheet inside it. Flipping above an anchor then
	// keeps the same gap as opening below instead of pulling the sheet
	// against the trigger.
	panel.Style(
		s.Width(width),
		s.Padding(6+padding, padding, 6+padding, padding),
		MotionOverlay,
	)
	panel.Children(func() {
		ui.Box().Style(
			s.Position(s.Absolute),
			s.Top(6),
			s.Right(0),
			s.Bottom(6),
			s.Left(0),
			s.Radius(design.RadiusSheet),
			DeskFloatingStyle(c, 2),
		).IgnoreInput(true)
	})
	return panel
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
