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

// comboField is the editable sibling of kit.SelectField: a text field that keeps
// free text and lists the known values below it. Typing filters the list, and
// an arrow key or a click takes one. The settings page uses it for a model
// name, where the text must stay writable (a provider may serve a model the
// list does not name) and the list is the convenience.
func comboField(text *string, placeholder string, options []string, height float32, onChange func()) ui.Element {
	ctx := ui.Current()
	sig := ui.NewSignal(*text)
	cb := ui.ComboboxBase(sig)
	state := comboFieldState{
		ctx:      ctx,
		text:     text,
		cb:       cb,
		sig:      sig,
		options:  options,
		base:     strings.ToLower(strings.TrimSpace(*text)),
		onChange: onChange,
	}
	input := cb.Input.Placeholder(placeholder).Style(
		style.Height(height),
		style.Padding(0, Space3),
		style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.Ink })),
		style.PlaceholderColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkTertiary })),
		style.FontSize(TypeSmallSize),
		style.Width(style.Fill),
	)
	input = kit.ApplyFieldSurface(input, RadiusControl)
	input.OnChange(func() {
		*state.text = state.sig.Peek()
		state.notify()
	})
	cb.Popup(state.popup)
	return input
}

type comboFieldState struct {
	ctx      *ui.Context
	text     *string
	cb       *ui.ComboboxParts
	sig      *ui.Signal[string]
	options  []string
	base     string
	onChange func()
}

func (s comboFieldState) notify() {
	if s.onChange != nil {
		s.onChange()
	}
}

func (s comboFieldState) apply(option string) {
	*s.text = option
	s.notify()
}

func (s comboFieldState) filtered() []string {
	return filterComboOptions(comboFilterOptions{
		options:   s.options,
		base:      s.base,
		filtering: s.cb.Filtering(),
		filter:    s.cb.Filter(),
	})
}

type comboFilterOptions struct {
	options   []string
	base      string
	filtering bool
	filter    string
}

func filterComboOptions(opts comboFilterOptions) []string {
	if !opts.filtering {
		return opts.options
	}
	query := strings.ToLower(strings.TrimSpace(opts.filter))
	// The field holds the current name when it opens, so typing appends to
	// it; what the user typed is the text past that name.
	if opts.base != "" && strings.HasPrefix(query, opts.base) {
		query = strings.TrimSpace(query[len(opts.base):])
	}
	if query == "" {
		return opts.options
	}
	return slices.DeleteFunc(slices.Clone(opts.options), func(option string) bool {
		return !strings.Contains(strings.ToLower(option), query)
	})
}

func (s comboFieldState) popup(panel ui.Element) {
	panel.Style(style.Padding(Space1))
	overlaySurface(panel)
	ui.List(s.filtered, func(option string) string { return option }, func(option string, _ ui.ListRow) {
		s.optionRow(option)
	}).Scrollbars(false).Style(
		style.Width(style.Fill),
		style.Height(func() float32 {
			return min(float32(len(s.filtered()))*ControlHeight, popupListMaxHeight)
		}),
	)
	s.cb.Empty(func() {
		ui.Text("没有匹配的模型").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(kit.DeskColor(s.ctx, func(p palette) style.Color { return p.InkTertiary })),
			style.Padding(Space1, Space2),
		)
	})
}

func (s comboFieldState) optionRow(option string) {
	row := s.cb.Item(option).Style(
		style.Width(style.Fill),
		style.Height(ControlHeight),
		style.Padding(0, Space2),
		style.Radius(RadiusTight),
		style.Align(style.Center),
		kit.DeskStyle(s.ctx, func(p palette) style.Attr {
			return style.Of(
				style.Hover(style.Background(p.Hover)),
				style.Checked(style.Background(p.Selected)),
			)
		}),
	)
	row.OnClick(func() { s.apply(option) })
	weight := comboRowWeight(option, s.sig.Peek())
	row.Children(func() {
		ui.Text(option).Style(
			style.FontSize(TypeUISize),
			style.FontWeight(style.Weight(weight)),
			style.TextColor(kit.DeskColor(s.ctx, func(p palette) style.Color { return p.Ink })),
			style.MaxLines(1),
		)
	})
}

func comboRowWeight(option, selected string) int {
	if option == selected {
		return 600
	}
	return 400
}
