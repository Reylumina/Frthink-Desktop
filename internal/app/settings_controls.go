package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// The settings form controls keep one shape across every tab: the same label, the
// same control height and the same switch, so a row from one tab reads like a row
// from another.
// typographySliders draws the shared font-size, line-height and paragraph-gap
// controls used by both the appearance settings and the reader display popover.
func typographySliders(c *ui.Context, sizeLabel, lineLabel, gapLabel string, size, lineHeight, gap *float64, onChange func()) {
	vSize := *size
	settingSlider(c, sizeLabel, fmt.Sprintf("%.0f pt", vSize), func() {
		next := vSize
		notchSlider(c, &next, models.MinBodyFontSize, models.MaxBodyFontSize, 1)
		if next != vSize {
			*size = next
			onChange()
		}
	}).FillWidth()
	vLine := *lineHeight
	settingSlider(c, lineLabel, fmt.Sprintf("%.1f 倍", vLine), func() {
		next := vLine
		notchSlider(c, &next, models.MinReaderLineHeight, models.MaxReaderLineHeight, 0.1)
		if next != vLine {
			*lineHeight = next
			onChange()
		}
	}).FillWidth()
	vGap := *gap
	settingSlider(c, gapLabel, fmt.Sprintf("%.0f pt", vGap), func() {
		next := vGap
		notchSlider(c, &next, 0, 24, 2)
		if next != vGap {
			*gap = next
			onChange()
		}
	}).FillWidth()
}

func settingLabel(c *ui.Context, label string) {
	p := deskPalette(c.Theme())
	ui.Text(c, label).FontSize(TypeSmallSize).FontWeight(500).TextColor(p.InkMuted)
}

func settingTextInput(c *ui.Context, value *string, label, placeholder string, password bool) {
	input := kit.TextInput(c, value).Label(label).Placeholder(placeholder).FillWidth()
	if password {
		input.Password()
	}
}

func settingSelect(c *ui.Context, selected *string, options []string) {
	selectField(c, selected, options, func(option string) string { return option }, 0, ControlHeightComfort)
}

func settingSlider(c *ui.Context, label, value string, control func()) ui.Element {
	p := deskPalette(c.Theme())
	return ui.Column(c).Gap(Space1).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(TypeSmallSize).FontWeight(500).TextColor(p.InkMuted).Grow(1)
			ui.Text(c, value).FontSize(TypeCaptionSize).FontWeight(400).TextColor(p.InkMuted).FontFeatures("tnum")
		})
		control()
	})
}

// notchSlider is the native SliderBase drawn as a hairline rail: a 2 pt track,
// a 2 pt accent fill, faint snap marks and a 14 pt thumb with a 10 pt paper
// center. SliderBase keeps drag, keyboard stepping, snapping and accessibility
// behavior native.
func notchSlider(c *ui.Context, value *float64, lo, hi, step float64) {
	kit.Slider(c, value, kit.SliderOptions{
		Lo: lo, Hi: hi, Step: step, Height: 36, TrackHeight: 2, Ticks: true,
	})
}

func settingSwitch(c *ui.Context, on *bool, label string) ui.Element {
	p := deskPalette(c.Theme())
	row := clickableBase(c).Label(label).Role(ui.RoleSwitch).Checked(*on).
		FillWidth().Height(ControlHeightComfort).Padding(0, Space2).Radius(RadiusTight).Transition(motionSwitch)
	if row.Hovered() {
		row.Background(p.Hover)
	}
	if row.Clicked() {
		*on = !*on
	}
	row.Children(func() {
		ui.Text(c, label).FontSize(TypeUISize).FontWeight(400).Grow(1)
		kit.SwitchFace(c, *on, row.Pressed(), row.Hovered())
	})
	return row
}

// compactSwitch is the switch used inside list rows, where the label is
// already the row's text. It keeps the same 38 by 22 face and 28 DIP target as
// every other standalone switch.
func compactSwitch(c *ui.Context, on *bool, label string) ui.Element {
	return kit.Switch(c, on, label)
}
