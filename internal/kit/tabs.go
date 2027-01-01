package kit

// Ported and rewritten from Onevra (MIT, https://github.com/oneo-me/onevra).

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// TabItem pairs a comparable selection value with its visible label.
type TabItem[T comparable] struct {
	Value T
	Label string
}

// SegmentedTabs renders a pill-shaped segmented control bound to selected.
// Each segment exposes RoleRadio with checked state, and arrow keys move
// selection and focus. An optional label names the group for assistive
// technology.
func SegmentedTabs[T comparable](
	selected *ui.Signal[T],
	items []TabItem[T],
	label ...string,
) ui.Element {
	if selected == nil {
		panic("kit.SegmentedTabs: selected signal must not be nil")
	}
	c := ui.Current()
	row := ui.Row().Role(ui.RoleRadioGroup).Style(
		s.Padding(3),
		s.Gap(2),
		s.Radius(design.RadiusPill),
		s.AlignSelf(s.Start),
		s.Align(s.Center),
		s.NoShrink(true),
		MotionHover,
		DeskStyle(c, func(p design.Palette) s.Attr {
			return s.Of(
				s.Background(p.Field),
				s.BorderWidth(1),
				s.BorderColor(p.Rule),
			)
		}),
	).FocusGroup(ui.Horizontal)
	if len(label) > 0 && label[0] != "" {
		row.Label(label[0])
	}
	tabs := make([]ui.Element, len(items))
	row.Children(func() {
		for i, item := range items {
			tab := newTab(selected, item, design.RadiusPill, false)
			tab.Role(ui.RoleRadio).Style(
				s.Height(28),
				s.Padding(0, design.Space3),
				s.Radius(design.RadiusPill),
				s.Gap(design.Space1),
				s.Cursor(s.CursorPointer),
				MotionHover,
				ThemeStyle(c, func(t *ui.Theme, p design.Palette) s.Attr {
					attrs := s.Of(
						s.Background(s.Transparent),
						s.TextColor(p.InkMuted),
						s.Hover(s.Background(p.Hover), s.TextColor(p.Ink)),
						s.Pressed(s.Background(p.Pressed)),
						s.Checked(s.Background(p.Sheet), s.TextColor(p.Ink)),
					)
					if !t.Dark {
						attrs = s.Of(attrs, s.Checked(s.Shadow(liftShadow(p.ShadowControl))))
					}
					return attrs
				}),
			)
			tab.Children(func() {
				ui.Text(item.Label).Style(
					s.FontSize(design.TypeSmallSize),
					s.LineHeight(design.TypeCompactLine),
					s.FontWeight(500),
					s.MaxLines(1),
				)
			})
			tabs[i] = tab
		}
	})
	bindTabKeys(tabs, items, selected, true)
	return row
}

// UnderlineTabs renders a text tab row bound to selected, with an accent
// underline beneath the active tab. Each tab exposes RoleTab with selected
// accessibility state, and arrow keys move selection and focus.
func UnderlineTabs[T comparable](
	selected *ui.Signal[T],
	items []TabItem[T],
	label ...string,
) ui.Element {
	if selected == nil {
		panic("kit.UnderlineTabs: selected signal must not be nil")
	}
	c := ui.Current()
	row := ui.Row().Role(ui.RoleTabList).Style(
		s.Gap(design.Space1),
		s.Align(s.Center),
		s.AlignSelf(s.Start),
		s.NoShrink(true),
	).FocusGroup(ui.Horizontal)
	if len(label) > 0 && label[0] != "" {
		row.Label(label[0])
	}
	tabs := make([]ui.Element, len(items))
	row.Children(func() {
		for i, item := range items {
			tab := newTab(selected, item, design.RadiusTight, true)
			tab.Role(ui.RoleTab).Style(
				s.Height(design.ControlHeightComfort),
				s.Padding(0, design.Space3),
				s.Radius(design.RadiusTight),
				s.Cursor(s.CursorPointer),
				MotionHover,
				DeskStyle(c, func(p design.Palette) s.Attr {
					return s.Of(
						s.Background(s.Transparent),
						s.TextColor(p.InkMuted),
						s.Hover(s.Background(p.Hover), s.TextColor(p.Ink)),
						s.Checked(s.Background(s.Transparent), s.TextColor(p.Ink)),
					)
				}),
			)
			tab.Children(func() {
				ui.Text(item.Label).Style(
					s.FontSize(design.TypeUISize),
					s.LineHeight(design.TypeUILine),
					s.FontWeight(500),
					s.MaxLines(1),
				)
			})
			tabs[i] = tab
		}
	})
	bindTabKeys(tabs, items, selected, true)
	return row
}

func newTab[T comparable](
	selected *ui.Signal[T],
	item TabItem[T],
	radius float32,
	underline bool,
) ui.Element {
	tab := ui.ButtonBase().Label(item.Label).FocusRing(false)
	tab.Checked(func() bool { return selected.Get() == item.Value })
	tab.OnClick(func() {
		if selected.Peek() != item.Value {
			selected.Set(item.Value)
		}
	})
	tab.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if tab.FocusVisible() {
			p.FocusRing(ui.Rect{
				X: r.X - 1,
				Y: r.Y - 1,
				W: r.W + 2,
				H: r.H + 2,
			}, radius+1)
		}
		if underline && selected.Peek() == item.Value {
			pal := design.For(p.Theme())
			h := float32(2)
			w := max(r.W-2*design.Space3, 0)
			p.Fill(ui.Rect{
				X: r.X + design.Space3,
				Y: r.Y + r.H - h,
				W: w,
				H: h,
			}, pal.Accent, h/2)
		}
	})
	return tab
}

func bindTabKeys[T comparable](
	tabs []ui.Element,
	items []TabItem[T],
	selected *ui.Signal[T],
	horizontal bool,
) {
	binding := tabKeyBinding[T]{tabs: tabs, items: items, selected: selected, horizontal: horizontal}
	for i := range tabs {
		index := i
		tabs[i].OnKey(func(ev ui.KeyEvent) bool { return binding.handle(ev, index) })
	}
}

type tabKeyBinding[T comparable] struct {
	tabs       []ui.Element
	items      []TabItem[T]
	selected   *ui.Signal[T]
	horizontal bool
}

func (b tabKeyBinding[T]) handle(ev ui.KeyEvent, index int) bool {
	if ev.Mods != 0 || len(b.items) == 0 {
		return false
	}
	next, ok := b.nextIndex(ev.Key, index)
	if !ok {
		return false
	}
	b.selected.Set(b.items[next].Value)
	b.tabs[next].Focus()
	return true
}

func (b tabKeyBinding[T]) nextIndex(key ui.Key, index int) (int, bool) {
	count := len(b.items)
	switch key {
	case ui.KeyHome:
		return 0, true
	case ui.KeyEnd:
		return count - 1, true
	case ui.KeyRight, ui.KeyDown:
		if (b.horizontal && key == ui.KeyDown) || (!b.horizontal && key == ui.KeyRight) {
			return 0, false
		}
		return (index + 1) % count, true
	case ui.KeyLeft, ui.KeyUp:
		if (b.horizontal && key == ui.KeyUp) || (!b.horizontal && key == ui.KeyLeft) {
			return 0, false
		}
		return (index - 1 + count) % count, true
	default:
		return 0, false
	}
}
