package app

import (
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

// quietUntilHover dims a row's secondary control until the pointer reaches the
// row, as a list does with its per-row actions. The control keeps its place in
// the tab order and stays legible; it simply stops competing with the row's own
// content for the eye.
func quietUntilHover(control ui.Element) ui.Element {
	return kit.QuietUntilHover(control)
}

// selectField is the app's dropdown. MyGo's Select paints the row under the
// pointer with the theme accent, and this product's accent is near black, so a
// menu opened from a form showed a black band that no other surface shows. The
// trigger keeps the field look; the popup uses the same quiet rows as the rest
// of the app, with the hover fill and a bolder current choice. A width of zero
// fills the column. onChange runs after the chosen value is written back.
func selectField[T comparable](selected *T, options []T, label func(T) string, width, height float32, onChange ...func()) ui.Element {
	return kit.SelectField(selected, options, label, width, height, onChange...)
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
