package app

import (
	"slices"
	"strings"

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
// content for the eye. A row that reports itself hovered passes revealed, and
// the control reads at full strength.
func quietUntilHover(control ui.Element, revealed bool) ui.Element {
	if revealed {
		return control
	}
	return control.Opacity(0.38)
}

// selectField is the app's dropdown. MyGo's Select paints the row under the
// pointer with the theme accent, and this product's accent is near black, so a
// menu opened from a form showed a black band that no other surface shows. The
// trigger keeps the field look; the popup uses the same quiet rows as the rest
// of the app, with the hover fill and a bolder current choice. A width of zero
// fills the column.
func selectField[T comparable](c *ui.Context, selected *T, options []T, label func(T) string, width, height float32) ui.Element {
	if len(options) > largeOptionThreshold {
		return largeSelectField(c, selected, options, label, width, height)
	}
	p := deskPalette(c.Theme())
	parts := ui.SelectBase(c, selected)
	trigger := parts.Trigger.Height(height).Padding(0, Space3).
		Justify(ui.Start).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	trigger = kit.ApplyFieldSurface(c, trigger, RadiusControl)
	if width > 0 {
		trigger.Width(width)
	} else {
		trigger.FillWidth()
	}
	trigger.Children(func() {
		ui.Text(c, label(*selected)).FontSize(TypeUISize).TextColor(p.Ink).MaxLines(1).Grow(1)
		ui.Icon(c, iconChevron).Size(12, 12).TextColor(p.InkTertiary)
	})
	parts.Popup(func(panel ui.Element) {
		overlaySurface(c, panel.Padding(Space1))
		ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).FillWidth().MaxHeight(popupListMaxHeight).Children(func() {
			ui.Column(c).Gap(1).Children(func() {
				for _, option := range options {
					isSelected := option == *selected
					item := parts.Item(option)
					if width > 0 {
						optionRow(c, p, item, label(option), isSelected, width)
					} else {
						optionRow(c, p, item, label(option), isSelected, 0)
					}
				}
			})
		})
	})
	return trigger
}

type optionKey[T comparable] struct{ value T }

type largeSelectState struct {
	open      bool
	highlight int
	list      ui.ListState
}

// largeSelectField is the virtualized select for long option lists (hundreds of
// models). It keeps the trigger and popover look of selectField, while the
// popup builds only the visible rows with ui.List; keyboard navigation stays on
// the trigger so focus does not move into the scrolling list.
func largeSelectField[T comparable](c *ui.Context, selected *T, options []T, label func(T) string, width, height float32) ui.Element {
	p := deskPalette(c.Theme())
	trigger := clickableBase(c).Height(height).Padding(0, Space3).
		Justify(ui.Start).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	trigger = kit.ApplyFieldSurface(c, trigger, RadiusControl)
	if width > 0 {
		trigger.Width(width)
	} else {
		trigger.FillWidth()
	}
	state := ui.Local(trigger, "largeSelect", func() largeSelectState {
		return largeSelectState{highlight: -1}
	})
	trigger.Children(func() {
		ui.Text(c, label(*selected)).FontSize(TypeUISize).TextColor(p.Ink).MaxLines(1).Grow(1)
		ui.Icon(c, iconChevron).Size(12, 12).TextColor(p.InkTertiary)
	})
	selectedIndex := func() int {
		if index := slices.Index(options, *selected); index >= 0 {
			return index
		}
		return 0
	}
	openAtSelection := func() {
		state.open = true
		state.highlight = selectedIndex()
		state.list.ScrollTo(state.highlight, ui.Center)
		c.Invalidate()
	}
	choose := func(index int) {
		if index < 0 || index >= len(options) {
			return
		}
		*selected = options[index]
		state.highlight = index
		state.open = false
		c.Invalidate()
	}
	move := func(delta int) {
		if len(options) == 0 {
			return
		}
		next := state.highlight
		if next < 0 || next >= len(options) {
			next = selectedIndex()
		} else {
			next += delta
		}
		next = min(max(next, 0), len(options)-1)
		if next != state.highlight {
			state.highlight = next
			state.list.ScrollTo(next, ui.Center)
		}
	}
	if trigger.Clicked() {
		if state.open {
			state.open = false
		} else {
			openAtSelection()
		}
	}
	trigger = trigger.
		OnShortcut(0, ui.KeyDown, func() {
			if state.open {
				move(1)
			} else {
				openAtSelection()
			}
		}).
		OnShortcut(0, ui.KeyUp, func() {
			if state.open {
				move(-1)
			} else {
				openAtSelection()
			}
		}).
		OnShortcut(0, ui.KeyHome, func() {
			if state.open && len(options) > 0 {
				state.highlight = 0
				state.list.ScrollTo(0, ui.Start)
				c.Invalidate()
			}
		}).
		OnShortcut(0, ui.KeyEnd, func() {
			if state.open && len(options) > 0 {
				state.highlight = len(options) - 1
				state.list.ScrollTo(state.highlight, ui.End)
				c.Invalidate()
			}
		}).
		OnShortcut(0, ui.KeyEnter, func() {
			if state.open {
				choose(state.highlight)
			} else {
				openAtSelection()
			}
		}).
		OnShortcut(0, ui.KeyEscape, func() {
			if state.open {
				state.open = false
				c.Invalidate()
			}
		})
	ui.PopoverBase(c, trigger, &state.open, func(panel ui.Element) {
		panel = overlaySurface(c, panel.Padding(Space1))
		if width > 0 {
			panel.Width(width)
		} else {
			panel.MinWidth(220)
		}
		panel.Role(ui.RoleListBox)
		state.list.Selected = &state.highlight
		state.list.KeepAccent = true
		state.list.SelectionColor = p.Selected
		state.list.SelectionTextColor = p.Ink
		state.list.Key = func(i int) any { return optionKey[T]{value: options[i]} }
		state.list.Label = func(i int) string { return label(options[i]) }
		list := ui.List(c, &state.list, len(options), func(i int) {
			option := options[i]
			weight := 400
			if option == *selected {
				weight = 600
			}
			ui.Row(c).Height(ControlHeight).Padding(0, Space2).Radius(RadiusTight).AlignItems(ui.Center).
				OnClick(func() { choose(i) }).Children(func() {
				ui.Text(c, label(option)).FontSize(TypeUISize).FontWeight(weight).
					TextColor(p.Ink).MaxLines(1)
			})
		}).Scrollbars(false).Height(min(float32(len(options))*ControlHeight, popupListMaxHeight))
		if list.Changed() && state.highlight >= 0 && state.highlight < len(options) {
			choose(state.highlight)
			trigger.Focus()
		}
	})
	return trigger
}

// comboQuery is the filter state of a comboField, kept for the field between
// frames. The field's text is the model itself, so opening it fills the input
// with the current name rather than clearing it; typing then appends to that
// name, and what the user typed is the text past it. Remembering the name the
// popup opened with is what lets typing filter, the way a native combobox
// selects its text as it opens.
type comboQuery struct {
	open       bool
	base       string
	highlight  int
	list       ui.ListState
	matchKey   comboMatchKey
	matched    []string
	matchValid bool
}

type comboMatchKey struct {
	query string
	count int
	first string
	last  string
}

// comboField is the editable sibling of selectField: a text field that keeps
// free text and lists the known values below it. Typing filters the list, and
// an arrow key or a click takes one. The settings page uses it for a model
// name, where the text must stay writable (a provider may serve a model the
// list does not name) and the list is the convenience.
func comboField(c *ui.Context, text *string, placeholder string, options []string, height float32) ui.Element {
	if len(options) > largeOptionThreshold {
		return largeComboField(c, text, placeholder, options, height)
	}
	p := deskPalette(c.Theme())
	parts := ui.ComboboxBase(c, text)
	q := ui.Local(parts.Input, "comboQuery", func() comboQuery { return comboQuery{} })
	input := parts.Input.Height(height).Padding(0, Space3).
		TextColor(p.Ink).PlaceholderColor(p.InkTertiary).
		Placeholder(placeholder).FontSize(TypeSmallSize).FillWidth()
	input = kit.ApplyFieldSurface(c, input, RadiusControl)
	parts.Popup(func(panel ui.Element) {
		overlaySurface(c, panel.Padding(Space1))
		if !q.open {
			q.open, q.base = true, *text
		}
		// What the user typed is the text apart from the name the popup
		// opened with, which typing appends to on either side of it.
		query := strings.ToLower(strings.TrimSpace(*text))
		base := strings.ToLower(q.base)
		switch {
		case base != "" && strings.HasPrefix(query, base):
			query = strings.TrimSpace(query[len(base):])
		case base != "" && strings.HasSuffix(query, base):
			query = strings.TrimSpace(query[:len(query)-len(base)])
		}
		shown := 0
		ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).FillWidth().MaxHeight(popupListMaxHeight).Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				for _, option := range options {
					if query != "" && !strings.Contains(strings.ToLower(option), query) {
						continue
					}
					shown++
					isSelected := option == *text
					optionRow(c, p, parts.Item(option), option, isSelected, 0)
				}
				if shown == 0 {
					ui.Text(c, "没有匹配的模型").FontSize(TypeCaptionSize).TextColor(p.InkTertiary).
						Padding(Space1, Space2)
				}
			})
		})
	})
	if chosen, ok := parts.Chosen(); ok {
		*text = chosen
	}
	if !parts.Open() {
		q.open = false
	}
	return input
}

// largeComboField is the editable sibling of largeSelectField. The text input
// keeps the filter typing, while the option popup is a virtual List so a
// provider that reports hundreds of models does not build hundreds of rows.
func largeComboField(c *ui.Context, text *string, placeholder string, options []string, height float32) ui.Element {
	p := deskPalette(c.Theme())
	input := ui.TextInputBase(c, text).Height(height).Padding(0, Space3).
		TextColor(p.Ink).PlaceholderColor(p.InkTertiary).
		Placeholder(placeholder).FontSize(TypeSmallSize).FillWidth()
	input = kit.ApplyFieldSurface(c, input, RadiusControl)
	q := ui.Local(input, "comboQuery", func() comboQuery { return comboQuery{highlight: -1} })
	anchor := input
	openPopup := func(base string, highlight int) {
		q.open = true
		q.base = base
		q.highlight = highlight
		q.list = ui.ListState{}
	}
	choose := func(name string) {
		*text = name
		q.open = false
		q.highlight = -1
		anchor.Focus()
		c.Invalidate()
	}
	move := func(delta int) {
		if len(q.matched) == 0 {
			return
		}
		if q.highlight < 0 || q.highlight >= len(q.matched) {
			q.highlight = 0
			if delta < 0 {
				q.highlight = len(q.matched) - 1
			}
		} else {
			q.highlight = min(max(q.highlight+delta, 0), len(q.matched)-1)
		}
		q.list.ScrollTo(q.highlight, ui.Center)
		c.Invalidate()
	}
	if input.Submitted() && q.open && q.highlight >= 0 && q.highlight < len(q.matched) {
		choose(q.matched[q.highlight])
	}
	if input.Changed() {
		if !q.open {
			openPopup("", 0)
		} else {
			q.highlight = 0
		}
	} else if input.Clicked() && !q.open {
		openPopup(*text, -1)
	}
	input = input.
		OnShortcut(0, ui.KeyDown, func() {
			if q.open {
				move(1)
				return
			}
			openPopup(*text, 0)
			c.Invalidate()
		}).
		OnShortcut(0, ui.KeyUp, func() {
			if !q.open {
				openPopup(*text, -1)
			}
			move(-1)
			c.Invalidate()
		}).
		OnShortcut(0, ui.KeyEscape, func() {
			if q.open {
				q.open = false
				q.highlight = -1
				c.Invalidate()
			}
		})
	ui.PopoverBase(c, anchor, &q.open, func(panel ui.Element) {
		panel = overlaySurface(c, panel.Padding(Space1))
		panel.MinWidth(240)
		query, _ := comboFilterText(*text, q.base)
		matched := q.filteredOptions(options, query)
		if input.Changed() && len(matched) > 0 {
			q.highlight = 0
		}
		if q.highlight >= len(matched) {
			q.highlight = len(matched) - 1
		}
		if len(matched) == 0 {
			ui.Text(c, "没有匹配的模型").FontSize(TypeCaptionSize).TextColor(p.InkTertiary).
				Padding(Space1, Space2)
			return
		}
		q.list.Selected = &q.highlight
		q.list.KeepAccent = true
		q.list.SelectionColor = p.Selected
		q.list.SelectionTextColor = p.Ink
		q.list.Key = func(i int) any { return optionKey[string]{value: matched[i]} }
		q.list.Label = func(i int) string { return matched[i] }
		list := ui.List(c, &q.list, len(matched), func(i int) {
			option := matched[i]
			weight := 400
			if option == *text {
				weight = 600
			}
			row := ui.Row(c).FillWidth().Height(ControlHeight).Padding(0, Space2).
				Radius(RadiusTight).AlignItems(ui.Center).OnClick(func() { choose(option) })
			if option == *text && i != q.highlight {
				row.Background(p.Selected)
			}
			row.Children(func() {
				ui.Text(c, option).FontSize(TypeUISize).FontWeight(weight).TextColor(p.Ink).MaxLines(1)
			})
		}).Scrollbars(false).FillWidth().Height(min(float32(len(matched))*ControlHeight, popupListMaxHeight))
		if list.Changed() && q.highlight >= 0 && q.highlight < len(matched) {
			choose(matched[q.highlight])
			return
		}
	})
	if !q.open {
		q.highlight = -1
	}
	return input
}

func comboFilterText(text, base string) (query, lowerBase string) {
	query = strings.ToLower(strings.TrimSpace(text))
	lowerBase = strings.ToLower(base)
	switch {
	case lowerBase != "" && strings.HasPrefix(query, lowerBase):
		query = strings.TrimSpace(query[len(lowerBase):])
	case lowerBase != "" && strings.HasSuffix(query, lowerBase):
		query = strings.TrimSpace(query[:len(query)-len(lowerBase)])
	}
	return query, lowerBase
}

func (q *comboQuery) filteredOptions(options []string, query string) []string {
	key := comboMatchKey{query: query, count: len(options)}
	if len(options) > 0 {
		key.first, key.last = options[0], options[len(options)-1]
	}
	if q.matchValid && q.matchKey == key {
		return q.matched
	}
	matched := make([]string, 0, len(options))
	for _, option := range options {
		if query == "" || strings.Contains(strings.ToLower(option), query) {
			matched = append(matched, option)
		}
	}
	q.matched = matched
	q.matchKey = key
	q.matchValid = true
	return matched
}

func optionRow(c *ui.Context, p palette, item ui.Element, label string, selected bool, width float32) ui.Element {
	item.Height(ControlHeight).Padding(0, Space2).
		Radius(RadiusTight).Justify(ui.Start).AlignItems(ui.Center).Transition(motionHover)
	if width > 0 {
		item.Width(width - 2*Space1)
	}
	if selected {
		item.Background(p.Selected)
	}
	if item.Highlighted() || item.Hovered() {
		item.Background(p.Hover)
	}
	item.Children(func() {
		weight := 400
		if selected {
			weight = 600
		}
		ui.Text(c, label).FontSize(TypeUISize).FontWeight(weight).
			TextColor(p.Ink).MaxLines(1)
	})
	return item
}
