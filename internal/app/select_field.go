package app

import (
	"strings"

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
	t := c.Theme()
	p := deskPalette(t)
	parts := ui.SelectBase(c, selected)
	trigger := parts.Trigger.Height(height).Padding(0, Space3).Radius(RadiusControl).
		Background(fieldColor(t)).Border(1, t.Border).Justify(ui.Start).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Transition(motionHover)
	if width > 0 {
		trigger.Width(width)
	} else {
		trigger.FillWidth()
	}
	if trigger.Hovered() {
		trigger.BorderColor(t.Text.Alpha(0.28))
	}
	if trigger.Focused() {
		trigger.BorderColor(t.Accent).Shadow(0, 0, 0, 3, t.Accent.Alpha(0.14))
	}
	trigger.Children(func() {
		ui.Text(c, label(*selected)).FontSize(TypeUISize).TextColor(p.Ink).MaxLines(1).Grow(1)
		ui.Icon(c, iconChevron).Size(12, 12).TextColor(p.InkTertiary)
	})
	parts.Popup(func(panel ui.Element) {
		dy, blur, shadow := elevation(p, 2)
		kit.ApplySurfaceBevel(panel.Padding(Space1).Background(p.Sheet).
			Radius(RadiusSheet).Shadow(0, dy, blur, 0, shadow).Transition(motionOverlay), p, t.Dark)
		ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).FillWidth().MaxHeight(popupListMaxHeight).Children(func() {
			ui.Column(c).Gap(1).Children(func() {
				for _, option := range options {
					item := parts.Item(option).Height(28).Padding(0, Space2).
						Radius(RadiusControl).Justify(ui.Start).AlignItems(ui.Center).Transition(motionHover)
					if width > 0 {
						item.Width(width - 2*Space1)
					}
					if item.Highlighted() {
						item.Background(p.Hover)
					}
					item.Children(func() {
						weight := 400
						if option == *selected {
							weight = 600
						}
						ui.Text(c, label(option)).FontSize(TypeUISize).FontWeight(weight).
							TextColor(p.Ink).MaxLines(1)
					})
				}
			})
		})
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
	open bool
	base string
}

// comboField is the editable sibling of selectField: a text field that keeps
// free text and lists the known values below it. Typing filters the list, and
// an arrow key or a click takes one. The settings page uses it for a model
// name, where the text must stay writable (a provider may serve a model the
// list does not name) and the list is the convenience.
func comboField(c *ui.Context, text *string, placeholder string, options []string, height float32) ui.Element {
	t := c.Theme()
	p := deskPalette(t)
	parts := ui.ComboboxBase(c, text)
	q := ui.Local(parts.Input, "comboQuery", func() comboQuery { return comboQuery{} })
	input := parts.Input.Height(height).Padding(0, Space3).Radius(RadiusControl).
		Background(fieldColor(t)).Border(1, t.Border).TextColor(p.Ink).PlaceholderColor(p.InkTertiary).
		Placeholder(placeholder).FontSize(TypeSmallSize).FillWidth().Transition(motionHover)
	if input.Hovered() && !input.Focused() {
		input.BorderColor(t.Text.Alpha(0.28))
	}
	if input.Focused() {
		input.Background(p.Sheet).BorderColor(t.Accent).Shadow(0, 0, 0, 3, t.Accent.Alpha(0.14))
	}
	parts.Popup(func(panel ui.Element) {
		dy, blur, shadow := elevation(p, 2)
		kit.ApplySurfaceBevel(panel.Padding(Space1).Background(p.Sheet).
			Radius(RadiusSheet).Shadow(0, dy, blur, 0, shadow).Transition(motionOverlay), p, t.Dark)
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
					item := parts.Item(option).Height(28).Padding(0, Space2).
						Radius(RadiusControl).Justify(ui.Start).AlignItems(ui.Center).Transition(motionHover)
					if item.Highlighted() {
						item.Background(p.Hover)
					}
					item.Children(func() {
						weight := 400
						if option == *text {
							weight = 600
						}
						ui.Text(c, option).FontSize(TypeUISize).FontWeight(weight).
							TextColor(p.Ink).MaxLines(1)
					})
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
