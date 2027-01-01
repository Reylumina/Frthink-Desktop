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
					selectOptionRow(c, parts.Item(option), label(option), sig, option, width)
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
	state := newLargeSelectState(selected, options, label, width, onChange)
	trigger := largeSelectTrigger(state, height)
	trigger.OnClick(func() {
		if state.open.Peek() {
			state.open.Set(false)
		} else {
			state.openAtSelection()
		}
	})
	trigger = bindLargeSelectShortcuts(trigger, state)
	ui.PopoverBase(trigger, state.open, func(panel ui.Element) {
		renderLargeSelectPopup(panel, state)
	})
	ui.Watch(state.sig.Get, func(v, _ T) {
		*selected = v
		if state.onChange != nil {
			state.onChange()
		}
	})
	return trigger
}

type largeSelectState[T comparable] struct {
	c            *ui.Context
	options      []T
	label        func(T) string
	width        float32
	sig          *ui.Signal[T]
	open         *ui.Signal[bool]
	highlight    *ui.Signal[int]
	indexByValue map[T]int
	list         *ui.ListElement[T, int]
	onChange     func()
}

func newLargeSelectState[T comparable](selected *T, options []T, label func(T) string, width float32, onChange []func()) *largeSelectState[T] {
	indexByValue := make(map[T]int, len(options))
	for i, option := range options {
		if _, exists := indexByValue[option]; !exists {
			indexByValue[option] = i
		}
	}
	var change func()
	if len(onChange) > 0 {
		change = onChange[0]
	}
	return &largeSelectState[T]{
		c:            ui.Current(),
		options:      options,
		label:        label,
		width:        width,
		sig:          ui.NewSignal(*selected),
		open:         ui.NewSignal(false),
		highlight:    ui.NewSignal(-1),
		indexByValue: indexByValue,
		onChange:     change,
	}
}

func (state *largeSelectState[T]) selectedIndex() int {
	if index, ok := state.indexByValue[state.sig.Peek()]; ok {
		return index
	}
	return 0
}

func (state *largeSelectState[T]) openAtSelection() {
	state.highlight.Set(state.selectedIndex())
	state.open.Set(true)
	if state.list != nil {
		state.list.ScrollTo(state.highlight.Peek(), s.Center)
	}
}

func (state *largeSelectState[T]) choose(index int) {
	if index < 0 || index >= len(state.options) {
		return
	}
	state.sig.Set(state.options[index])
	state.highlight.Set(index)
	state.open.Set(false)
}

func (state *largeSelectState[T]) move(delta int) {
	if len(state.options) == 0 {
		return
	}
	next := state.highlight.Peek()
	if next < 0 || next >= len(state.options) {
		next = state.selectedIndex()
	} else {
		next += delta
	}
	next = min(max(next, 0), len(state.options)-1)
	if next != state.highlight.Peek() {
		state.highlight.Set(next)
		if state.list != nil {
			state.list.ScrollTo(next, s.Center)
		}
	}
}

func largeSelectTrigger[T comparable](state *largeSelectState[T], height float32) ui.Element {
	triggerStyle := []s.Attr{
		s.Height(height),
		s.Padding(0, design.Space3),
		s.Justify(s.Start),
		s.Align(s.Center),
		s.Cursor(s.CursorPointer),
	}
	if state.width > 0 {
		triggerStyle = append(triggerStyle, s.Width(state.width))
	} else {
		triggerStyle = append(triggerStyle, s.Width(s.Fill))
	}
	trigger := Clickable().Style(triggerStyle...)
	trigger = ApplyFieldSurface(trigger, design.RadiusControl)
	trigger.Children(func() {
		ui.Text(func() string { return state.label(state.sig.Get()) }).Style(
			s.FontSize(design.TypeUISize),
			s.TextColor(DeskColor(state.c, func(p design.Palette) s.Color { return p.Ink })),
			s.MaxLines(1),
			s.Grow(1),
		)
		ui.Icon(IconChevron).Style(
			s.Width(12),
			s.Height(12),
			s.TextColor(DeskColor(state.c, func(p design.Palette) s.Color { return p.InkTertiary })),
		)
	})
	return trigger
}

func bindLargeSelectShortcuts[T comparable](trigger ui.Element, state *largeSelectState[T]) ui.Element {
	trigger = trigger.
		OnShortcut(0, ui.KeyDown, func() { state.keyMove(1) }).
		OnShortcut(0, ui.KeyUp, func() { state.keyMove(-1) }).
		OnShortcut(0, ui.KeyHome, func() { state.keyEdge(false) }).
		OnShortcut(0, ui.KeyEnd, func() { state.keyEdge(true) }).
		OnShortcut(0, ui.KeyEnter, state.keyEnter).
		OnShortcut(0, ui.KeyEscape, state.keyEscape)
	return trigger
}

func (state *largeSelectState[T]) keyMove(delta int) {
	if state.open.Peek() {
		state.move(delta)
		return
	}
	state.openAtSelection()
}

func (state *largeSelectState[T]) keyEdge(toEnd bool) {
	if !state.open.Peek() || len(state.options) == 0 {
		return
	}
	index := 0
	at := s.Start
	if toEnd {
		index = len(state.options) - 1
		at = s.End
	}
	state.highlight.Set(index)
	if state.list != nil {
		state.list.ScrollTo(index, at)
	}
}

func (state *largeSelectState[T]) keyEnter() {
	if state.open.Peek() {
		state.choose(state.highlight.Peek())
		return
	}
	state.openAtSelection()
}

func (state *largeSelectState[T]) keyEscape() {
	if state.open.Peek() {
		state.open.Set(false)
	}
}

func renderLargeSelectPopup[T comparable](panel ui.Element, state *largeSelectState[T]) {
	panel = panel.Style(
		s.Padding(design.Space1),
		s.Radius(design.RadiusSheet),
		MotionOverlay,
		DeskFloatingStyle(state.c, 2),
	)
	if state.width > 0 {
		panel.Style(s.Width(state.width))
	} else {
		panel.Style(s.MinWidth(220))
	}
	panel.Role(ui.RoleListBox)
	state.list = ui.List(state.options, func(v T) int { return state.indexByValue[v] }, func(option T, r ui.ListRow) {
		largeSelectOptionRow(state, option, r)
	}).RowLabel(state.label)
	state.list.Style(s.Height(min(float32(len(state.options))*design.ControlHeight, popupListMaxHeight))).Scrollbars(false)
	state.list.ScrollTo(max(state.highlight.Peek(), 0), s.Center)
}

func largeSelectOptionRow[T comparable](state *largeSelectState[T], option T, r ui.ListRow) {
	index := state.indexByValue[option]
	row := r.Element().Style(
		s.Width(s.Fill),
		s.Height(design.ControlHeight),
		s.Padding(0, design.Space2),
		s.Radius(design.RadiusTight),
		s.Align(s.Center),
		MotionHover,
		DeskStyle(state.c, func(p design.Palette) s.Attr {
			attrs := s.Of(
				s.Hover(s.Background(p.Hover)),
				s.Checked(s.Background(p.Selected)),
			)
			if state.sig.Get() == option {
				return s.Of(attrs, s.Background(p.Selected))
			}
			if state.highlight.Get() == index {
				return s.Of(attrs, s.Background(p.Hover))
			}
			return attrs
		}),
	)
	row.Selected(func() bool { return state.sig.Get() == option })
	row.OnClick(func() { state.choose(index) })
	ui.Text(state.label(option)).Style(
		s.FontSize(design.TypeUISize),
		s.TextColor(DeskColor(state.c, func(p design.Palette) s.Color { return p.Ink })),
		s.MaxLines(1),
		s.Dynamic(func() s.Attr {
			weight := 400
			if state.sig.Get() == option {
				weight = 600
			}
			return s.FontWeight(s.Weight(weight))
		}),
	)
}

func selectOptionRow[T comparable](c *ui.Context, item ui.Element, label string, selected *ui.Signal[T], value T, width float32) {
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
