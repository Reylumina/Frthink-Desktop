package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// popupListMaxHeight caps how tall a dropdown's option list may grow. A list
// longer than this scrolls inside the popup instead of running past the
// window edge, which a native menu does once a provider answers with a
// hundred models.
const popupListMaxHeight float32 = 300

// largeOptionThreshold is where a dropdown switches from building every row
// to MyGo's virtual List. Small menus (provider kinds, group pickers) keep the
// stock SelectBase/ComboboxBase path, whose keyboard and accessibility details
// match the rest of the app.
const largeOptionThreshold = 24

// QuietUntilHover dims a row's secondary control until the pointer reaches the
// row, as a list does with its per-row actions. The control keeps its place in
// the tab order and stays legible; it simply stops competing with the row's own
// content for the eye.
func QuietUntilHover(control ui.Element) ui.Element {
	return control.Style(
		s.Opacity(0.38),
		s.GroupHover(s.Opacity(1)),
		s.Focused(s.Opacity(1)),
	)
}

// SelectField is the desk dropdown. MyGo's Select paints the row under the
// pointer with the theme accent, and this product's accent is near black, so a
// menu opened from a form showed a black band that no other surface shows. The
// trigger keeps the field look; the popup uses the same quiet rows as the rest
// of the app, with the hover fill and a bolder current choice. A width of zero
// fills the column. onChange runs after the chosen value is written back.
func SelectField[T comparable](selected *T, options []T, label func(T) string, width, height float32, onChange ...func()) ui.Element {
	if len(options) > largeOptionThreshold {
		return LargeSelectField(selected, options, label, width, height, onChange...)
	}
	c := ui.Current()
	sig := ui.NewSignal(*selected)
	parts := ui.SelectBase(sig)
	triggerStyle := []s.Attr{
		s.Height(height),
		s.Padding(0, design.Space3),
		s.Justify(s.Start),
		s.Align(s.Center),
		s.Cursor(s.CursorPointer),
	}
	if width > 0 {
		triggerStyle = append(triggerStyle, s.Width(width))
	} else {
		triggerStyle = append(triggerStyle, s.Width(s.Fill))
	}
	trigger := parts.Trigger.Style(triggerStyle...)
	trigger = ApplyFieldSurface(trigger, design.RadiusControl)
	trigger.Children(func() {
		ui.Text(func() string { return label(sig.Get()) }).Style(
			s.FontSize(design.TypeUISize),
			s.TextColor(DeskColor(c, func(p design.Palette) s.Color { return p.Ink })),
			s.MaxLines(1),
			s.Grow(1),
		)
		ui.Icon(IconChevron).Style(
			s.Width(12),
			s.Height(12),
			s.TextColor(DeskColor(c, func(p design.Palette) s.Color { return p.InkTertiary })),
		)
	})
	parts.Popup(func(panel ui.Element) {
		panel.Style(
			s.Padding(design.Space1),
			s.Radius(design.RadiusSheet),
			MotionOverlay,
			DeskFloatingStyle(c, 2),
		)
		ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(s.Width(s.Fill), s.MaxHeight(popupListMaxHeight)).Children(func() {
			ui.Column().Style(s.Gap(1)).Children(func() {
				for _, option := range options {
					optionRow(c, parts.Item(option), label(option), sig, option, width)
				}
			})
		})
	})
	ui.Watch(sig.Get, func(v, _ T) {
		*selected = v
		if len(onChange) > 0 && onChange[0] != nil {
			onChange[0]()
		}
	})
	return trigger
}

// LargeSelectField is the virtualized select for long option lists (hundreds of
// models). It keeps the trigger and popover look of SelectField, while the
// popup builds only the visible rows with ui.List; keyboard navigation stays on
// the trigger so focus does not move into the scrolling list.
func LargeSelectField[T comparable](selected *T, options []T, label func(T) string, width, height float32, onChange ...func()) ui.Element {
	c := ui.Current()
	sig := ui.NewSignal(*selected)
	open := ui.NewSignal(false)
	highlight := ui.NewSignal(-1)
	triggerStyle := []s.Attr{
		s.Height(height),
		s.Padding(0, design.Space3),
		s.Justify(s.Start),
		s.Align(s.Center),
		s.Cursor(s.CursorPointer),
	}
	if width > 0 {
		triggerStyle = append(triggerStyle, s.Width(width))
	} else {
		triggerStyle = append(triggerStyle, s.Width(s.Fill))
	}
	trigger := Clickable().Style(triggerStyle...)
	trigger = ApplyFieldSurface(trigger, design.RadiusControl)
	trigger.Children(func() {
		ui.Text(func() string { return label(sig.Get()) }).Style(
			s.FontSize(design.TypeUISize),
			s.TextColor(DeskColor(c, func(p design.Palette) s.Color { return p.Ink })),
			s.MaxLines(1),
			s.Grow(1),
		)
		ui.Icon(IconChevron).Style(
			s.Width(12),
			s.Height(12),
			s.TextColor(DeskColor(c, func(p design.Palette) s.Color { return p.InkTertiary })),
		)
	})
	indexByValue := make(map[T]int, len(options))
	for i, option := range options {
		if _, exists := indexByValue[option]; !exists {
			indexByValue[option] = i
		}
	}
	selectedIndex := func() int {
		if index, ok := indexByValue[sig.Peek()]; ok {
			return index
		}
		return 0
	}
	var list *ui.ListElement[T, int]
	openAtSelection := func() {
		highlight.Set(selectedIndex())
		open.Set(true)
		if list != nil {
			list.ScrollTo(highlight.Peek(), s.Center)
		}
	}
	choose := func(index int) {
		if index < 0 || index >= len(options) {
			return
		}
		sig.Set(options[index])
		highlight.Set(index)
		open.Set(false)
	}
	move := func(delta int) {
		if len(options) == 0 {
			return
		}
		next := highlight.Peek()
		if next < 0 || next >= len(options) {
			next = selectedIndex()
		} else {
			next += delta
		}
		next = min(max(next, 0), len(options)-1)
		if next != highlight.Peek() {
			highlight.Set(next)
			if list != nil {
				list.ScrollTo(next, s.Center)
			}
		}
	}
	trigger.OnClick(func() {
		if open.Peek() {
			open.Set(false)
		} else {
			openAtSelection()
		}
	})
	trigger = trigger.
		OnShortcut(0, ui.KeyDown, func() {
			if open.Peek() {
				move(1)
			} else {
				openAtSelection()
			}
		}).
		OnShortcut(0, ui.KeyUp, func() {
			if open.Peek() {
				move(-1)
			} else {
				openAtSelection()
			}
		}).
		OnShortcut(0, ui.KeyHome, func() {
			if open.Peek() && len(options) > 0 {
				highlight.Set(0)
				if list != nil {
					list.ScrollTo(0, s.Start)
				}
			}
		}).
		OnShortcut(0, ui.KeyEnd, func() {
			if open.Peek() && len(options) > 0 {
				highlight.Set(len(options) - 1)
				if list != nil {
					list.ScrollTo(highlight.Peek(), s.End)
				}
			}
		}).
		OnShortcut(0, ui.KeyEnter, func() {
			if open.Peek() {
				choose(highlight.Peek())
			} else {
				openAtSelection()
			}
		}).
		OnShortcut(0, ui.KeyEscape, func() {
			if open.Peek() {
				open.Set(false)
			}
		})
	ui.PopoverBase(trigger, open, func(panel ui.Element) {
		panel = panel.Style(
			s.Padding(design.Space1),
			s.Radius(design.RadiusSheet),
			MotionOverlay,
			DeskFloatingStyle(c, 2),
		)
		if width > 0 {
			panel.Style(s.Width(width))
		} else {
			panel.Style(s.MinWidth(220))
		}
		panel.Role(ui.RoleListBox)
		list = ui.List(options, func(v T) int { return indexByValue[v] }, func(option T, r ui.ListRow) {
			index := indexByValue[option]
			row := r.Element().Style(
				s.Width(s.Fill),
				s.Height(design.ControlHeight),
				s.Padding(0, design.Space2),
				s.Radius(design.RadiusTight),
				s.Align(s.Center),
				MotionHover,
				DeskStyle(c, func(p design.Palette) s.Attr {
					attrs := s.Of(
						s.Hover(s.Background(p.Hover)),
						s.Checked(s.Background(p.Selected)),
					)
					if sig.Get() == option {
						return s.Of(attrs, s.Background(p.Selected))
					}
					if highlight.Get() == index {
						return s.Of(attrs, s.Background(p.Hover))
					}
					return attrs
				}),
			)
			row.Selected(func() bool { return sig.Get() == option })
			row.OnClick(func() { choose(index) })
			ui.Text(label(option)).Style(
				s.FontSize(design.TypeUISize),
				s.TextColor(DeskColor(c, func(p design.Palette) s.Color { return p.Ink })),
				s.MaxLines(1),
				s.Dynamic(func() s.Attr {
					weight := 400
					if sig.Get() == option {
						weight = 600
					}
					return s.FontWeight(s.Weight(weight))
				}),
			)
		}).RowLabel(label)
		list.Style(s.Height(min(float32(len(options))*design.ControlHeight, popupListMaxHeight))).Scrollbars(false)
		list.ScrollTo(max(highlight.Peek(), 0), s.Center)
	})
	ui.Watch(sig.Get, func(v, _ T) {
		*selected = v
		if len(onChange) > 0 && onChange[0] != nil {
			onChange[0]()
		}
	})
	return trigger
}

func optionRow[T comparable](c *ui.Context, item ui.Element, label string, selected *ui.Signal[T], value T, width float32) {
	rowStyle := []s.Attr{
		s.Height(design.ControlHeight),
		s.Padding(0, design.Space2),
		s.Radius(design.RadiusTight),
		s.Justify(s.Start),
		s.Align(s.Center),
		MotionHover,
		DeskStyle(c, func(p design.Palette) s.Attr {
			attrs := s.Of(
				s.Hover(s.Background(p.Hover)),
				s.Checked(s.Background(p.Selected)),
			)
			if selected.Get() == value {
				return s.Of(attrs, s.Background(p.Selected))
			}
			return attrs
		}),
	}
	if width > 0 {
		rowStyle = append(rowStyle, s.Width(width-2*design.Space1))
	}
	item.Style(rowStyle...)
	item.Children(func() {
		ui.Text(label).Style(
			s.FontSize(design.TypeUISize),
			s.TextColor(DeskColor(c, func(p design.Palette) s.Color { return p.Ink })),
			s.MaxLines(1),
			s.Dynamic(func() s.Attr {
				weight := 400
				if selected.Get() == value {
					weight = 600
				}
				return s.FontWeight(s.Weight(weight))
			}),
		)
	})
}
