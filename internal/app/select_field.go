package app

import (
	"github.com/egoist/mygo/ui"
)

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
		panel.Padding(Space1).Background(p.Sheet).Border(1, p.Rule).
			Radius(RadiusSheet).Shadow(0, dy, blur, 0, shadow).Transition(motionOverlay)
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
	return trigger
}
