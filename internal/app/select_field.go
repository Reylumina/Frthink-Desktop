package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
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

// quietUntilHover dims a row's secondary control until the pointer reaches the
// row, as a list does with its per-row actions. The control keeps its place in
// the tab order and stays legible; it simply stops competing with the row's own
// content for the eye.
func quietUntilHover(control ui.Element) ui.Element {
	return control.Style(
		style.Opacity(0.38),
		style.GroupHover(style.Opacity(1)),
		style.Focused(style.Opacity(1)),
	)
}

// selectField is the app's dropdown. MyGo's Select paints the row under the
// pointer with the theme accent, and this product's accent is near black, so a
// menu opened from a form showed a black band that no other surface shows. The
// trigger keeps the field look; the popup uses the same quiet rows as the rest
// of the app, with the hover fill and a bolder current choice. A width of zero
// fills the column. onChange runs after the chosen value is written back.
func selectField[T comparable](selected *T, options []T, label func(T) string, width, height float32, onChange ...func()) ui.Element {
	if len(options) > largeOptionThreshold {
		return largeSelectField(selected, options, label, width, height, onChange...)
	}
	c := ui.Current()
	sig := ui.NewSignal(*selected)
	parts := ui.SelectBase(sig)
	triggerStyle := []style.Attr{
		style.Height(height),
		style.Padding(0, Space3),
		style.Justify(style.Start),
		style.Align(style.Center),
		style.Cursor(style.CursorPointer),
	}
	if width > 0 {
		triggerStyle = append(triggerStyle, style.Width(width))
	} else {
		triggerStyle = append(triggerStyle, style.Width(style.Fill))
	}
	trigger := parts.Trigger.Style(triggerStyle...)
	trigger = kit.ApplyFieldSurface(trigger, RadiusControl)
	trigger.Children(func() {
		ui.Text(func() string { return label(sig.Get()) }).Style(
			style.FontSize(TypeUISize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
			style.MaxLines(1),
			style.Grow(1),
		)
		ui.Icon(iconChevron).Style(
			style.Width(12),
			style.Height(12),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
		)
	})
	parts.Popup(func(panel ui.Element) {
		panel.Style(style.Padding(Space1))
		overlaySurface(panel)
		ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Width(style.Fill), style.MaxHeight(popupListMaxHeight)).Children(func() {
			ui.Column().Style(style.Gap(1)).Children(func() {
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

// largeSelectField is the virtualized select for long option lists (hundreds of
// models). It keeps the trigger and popover look of selectField, while the
// popup builds only the visible rows with ui.List; keyboard navigation stays on
// the trigger so focus does not move into the scrolling list.
func largeSelectField[T comparable](selected *T, options []T, label func(T) string, width, height float32, onChange ...func()) ui.Element {
	c := ui.Current()
	sig := ui.NewSignal(*selected)
	open := ui.NewSignal(false)
	highlight := ui.NewSignal(-1)
	triggerStyle := []style.Attr{
		style.Height(height),
		style.Padding(0, Space3),
		style.Justify(style.Start),
		style.Align(style.Center),
		style.Cursor(style.CursorPointer),
	}
	if width > 0 {
		triggerStyle = append(triggerStyle, style.Width(width))
	} else {
		triggerStyle = append(triggerStyle, style.Width(style.Fill))
	}
	trigger := clickableBase().Style(triggerStyle...)
	trigger = kit.ApplyFieldSurface(trigger, RadiusControl)
	trigger.Children(func() {
		ui.Text(func() string { return label(sig.Get()) }).Style(
			style.FontSize(TypeUISize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
			style.MaxLines(1),
			style.Grow(1),
		)
		ui.Icon(iconChevron).Style(
			style.Width(12),
			style.Height(12),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
		)
	})
	selectedIndex := func() int {
		if index := slices.Index(options, sig.Peek()); index >= 0 {
			return index
		}
		return 0
	}
	var list *ui.ListElement[T, int]
	openAtSelection := func() {
		highlight.Set(selectedIndex())
		open.Set(true)
		if list != nil {
			list.ScrollTo(highlight.Peek(), style.Center)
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
				list.ScrollTo(next, style.Center)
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
					list.ScrollTo(0, style.Start)
				}
			}
		}).
		OnShortcut(0, ui.KeyEnd, func() {
			if open.Peek() && len(options) > 0 {
				highlight.Set(len(options) - 1)
				if list != nil {
					list.ScrollTo(highlight.Peek(), style.End)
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
		panel.Style(style.Padding(Space1))
		panel = overlaySurface(panel)
		if width > 0 {
			panel.Style(style.Width(width))
		} else {
			panel.Style(style.MinWidth(220))
		}
		panel.Role(ui.RoleListBox)
		list = ui.List(options, func(v T) int { return slices.Index(options, v) }, func(option T, r ui.ListRow) {
			index := r.Index()
			row := r.Element().Style(
				style.Width(style.Fill),
				style.Height(ControlHeight),
				style.Padding(0, Space2),
				style.Radius(RadiusTight),
				style.Align(style.Center),
				deskStyle(c, func(p palette) style.Attr {
					return style.Hover(style.Background(p.Hover))
				}),
			)
			row.OnClick(func() { choose(index) })
			weight := 400
			if option == sig.Peek() {
				weight = 600
			}
			ui.Text(label(option)).Style(
				style.FontSize(TypeUISize),
				style.FontWeight(style.Weight(weight)),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
				style.MaxLines(1),
			)
		})
		list.Style(style.Height(min(float32(len(options))*ControlHeight, popupListMaxHeight))).Scrollbars(false)
		list.ScrollTo(max(highlight.Peek(), 0), style.Center)
	})
	ui.Watch(sig.Get, func(v, _ T) {
		*selected = v
		if len(onChange) > 0 && onChange[0] != nil {
			onChange[0]()
		}
	})
	return trigger
}

// comboField is the editable sibling of selectField: a text field that keeps
// free text and lists the known values below it. Typing filters the list, and
// an arrow key or a click takes one. The settings page uses it for a model
// name, where the text must stay writable (a provider may serve a model the
// list does not name) and the list is the convenience.
func comboField(text *string, placeholder string, options []string, height float32, onChange ...func()) ui.Element {
	c := ui.Current()
	base := strings.ToLower(strings.TrimSpace(*text))
	sig := ui.NewSignal(*text)
	cb := ui.ComboboxBase(sig)
	input := cb.Input.Placeholder(placeholder).Style(
		style.Height(height),
		style.Padding(0, Space3),
		style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
		style.PlaceholderColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
		style.FontSize(TypeSmallSize),
		style.Width(style.Fill),
	)
	input = kit.ApplyFieldSurface(input, RadiusControl)
	input.OnChange(func() {
		*text = sig.Peek()
		if len(onChange) > 0 && onChange[0] != nil {
			onChange[0]()
		}
	})
	apply := func(option string) {
		*text = option
		if len(onChange) > 0 && onChange[0] != nil {
			onChange[0]()
		}
	}
	cb.Popup(func(panel ui.Element) {
		panel.Style(style.Padding(Space1))
		overlaySurface(panel)
		filtered := func() []string {
			if !cb.Filtering() {
				return options
			}
			query := strings.ToLower(strings.TrimSpace(cb.Filter()))
			// The field holds the current name when it opens, so typing
			// appends to it; what the user typed is the text past that name.
			if base != "" && strings.HasPrefix(query, base) {
				query = strings.TrimSpace(query[len(base):])
			}
			if query == "" {
				return options
			}
			matched := make([]string, 0, len(options))
			for _, option := range options {
				if strings.Contains(strings.ToLower(option), query) {
					matched = append(matched, option)
				}
			}
			return matched
		}
		ui.List(filtered, func(option string) string { return option }, func(option string, _ ui.ListRow) {
			row := cb.Item(option).Style(
				style.Width(style.Fill),
				style.Height(ControlHeight),
				style.Padding(0, Space2),
				style.Radius(RadiusTight),
				style.Align(style.Center),
				deskStyle(c, func(p palette) style.Attr {
					return style.Of(
						style.Hover(style.Background(p.Hover)),
						style.Checked(style.Background(p.Selected)),
					)
				}),
			)
			row.OnClick(func() { apply(option) })
			weight := 400
			if option == sig.Peek() {
				weight = 600
			}
			row.Children(func() {
				ui.Text(option).Style(
					style.FontSize(TypeUISize),
					style.FontWeight(style.Weight(weight)),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
					style.MaxLines(1),
				)
			})
		}).Scrollbars(false).Style(
			style.Width(style.Fill),
			style.Height(func() float32 {
				return min(float32(len(filtered()))*ControlHeight, popupListMaxHeight)
			}),
		)
		cb.Empty(func() {
			ui.Text("没有匹配的模型").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				style.Padding(Space1, Space2),
			)
		})
	})
	return input
}

func optionRow[T comparable](c *ui.Context, item ui.Element, label string, selected *ui.Signal[T], value T, width float32) {
	rowStyle := []style.Attr{
		style.Height(ControlHeight),
		style.Padding(0, Space2),
		style.Radius(RadiusTight),
		style.Justify(style.Start),
		style.Align(style.Center),
		motionHover,
		deskStyle(c, func(p palette) style.Attr {
			attrs := style.Of(
				style.Hover(style.Background(p.Hover)),
				style.Checked(style.Background(p.Selected)),
			)
			if selected.Get() == value {
				return style.Of(attrs, style.Background(p.Selected))
			}
			return attrs
		}),
	}
	if width > 0 {
		rowStyle = append(rowStyle, style.Width(width-2*Space1))
	}
	item.Style(rowStyle...)
	item.Children(func() {
		weight := 400
		if selected.Peek() == value {
			weight = 600
		}
		ui.Text(label).Style(
			style.FontSize(TypeUISize),
			style.FontWeight(style.Weight(weight)),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
			style.MaxLines(1),
		)
	})
}
