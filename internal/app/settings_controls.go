package app

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// The settings form controls keep one shape across every tab: the same label, the
// same control height and the same switch, so a row from one tab reads like a row
// from another.
// typographySliders draws the shared font-size, line-height and paragraph-gap
// controls used by both the appearance settings and the reader display popover.
func typographySliders(sizeLabel, lineLabel, gapLabel string, size, lineHeight, gap *float64, onChange func()) {
	vSize := *size
	settingSlider(sizeLabel, fmt.Sprintf("%.0f pt", vSize), func() {
		value := vSize
		notchSlider(&value, models.MinBodyFontSize, models.MaxBodyFontSize, 1, func() {
			if value != *size {
				*size = value
				onChange()
			}
		})
	}).Style(style.Width(style.Fill))
	vLine := *lineHeight
	settingSlider(lineLabel, fmt.Sprintf("%.1f 倍", vLine), func() {
		value := vLine
		notchSlider(&value, models.MinReaderLineHeight, models.MaxReaderLineHeight, 0.1, func() {
			if value != *lineHeight {
				*lineHeight = value
				onChange()
			}
		})
	}).Style(style.Width(style.Fill))
	vGap := *gap
	settingSlider(gapLabel, fmt.Sprintf("%.0f pt", vGap), func() {
		value := vGap
		notchSlider(&value, 0, 24, 2, func() {
			if value != *gap {
				*gap = value
				onChange()
			}
		})
	}).Style(style.Width(style.Fill))
}

func settingLabel(label string) {
	c := ui.Current()
	ui.Text(label).Style(
		style.FontSize(TypeSmallSize),
		style.FontWeight(500),
		style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
	)
}

func settingTextInput(value *string, label, placeholder string, password bool, onChange ...func()) {
	var input ui.Element
	if password {
		input = kit.PasswordInput(value)
	} else {
		input = kit.TextInput(value)
	}
	input = input.Label(label).Placeholder(placeholder).Style(style.Width(style.Fill))
	if len(onChange) > 0 {
		input.OnChange(onChange[0])
	}
}

func settingSelect(selected *string, options []string, onChange ...func()) {
	selectField(selected, options, func(option string) string { return option }, 0, ControlHeightComfort, onChange...)
}

func settingSlider(label, value string, control func()) ui.Element {
	c := ui.Current()
	return ui.Column().Style(style.Gap(Space1)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(label).Style(
				style.FontSize(TypeSmallSize),
				style.FontWeight(500),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.Grow(1),
			)
			ui.Text(value).Style(
				style.FontSize(TypeCaptionSize),
				style.FontWeight(400),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.FontFeatures("tnum"),
			)
		})
		control()
	})
}

// notchSlider is the native SliderBase drawn as a hairline rail: a 2 pt track,
// a 2 pt accent fill, faint snap marks and a 14 pt thumb with a 10 pt paper
// center. SliderBase keeps drag, keyboard stepping, snapping and accessibility
// behavior native.
func notchSlider(value *float64, lo, hi, step float64, onChange ...func()) {
	kit.Slider(value, kit.SliderOptions{
		Lo: lo, Hi: hi, Step: step, Height: 36, TrackHeight: 2, Ticks: true,
	}, onChange...)
}

func settingSwitch(on *bool, label string, onChange ...func()) ui.Element {
	c := ui.Current()
	sig := ui.NewSignal(*on)
	row := clickableBase().Label(label).Role(ui.RoleSwitch).Group().Checked(func() bool { return sig.Get() }).Style(
		style.Width(style.Fill),
		style.Height(ControlHeightComfort),
		style.Padding(0, Space2),
		style.Radius(RadiusTight),
		style.Background(style.Transparent),
		deskStyle(c, func(p palette) style.Attr {
			return style.Of(
				style.Hover(style.Background(p.Hover)),
				style.Pressed(style.Background(p.Pressed)),
			)
		}),
		motionSwitch,
	)
	row.OnClick(func() {
		sig.Set(!sig.Peek())
		*on = sig.Peek()
		if len(onChange) > 0 && onChange[0] != nil {
			onChange[0]()
		}
	})
	row.Children(func() {
		ui.Text(label).Style(style.FontSize(TypeUISize), style.FontWeight(400), style.Grow(1))
		kit.SwitchFace(sig)
	})
	return row
}

// compactSwitch is the switch used inside list rows, where the label is
// already the row's text. It keeps the same 38 by 22 face and 28 DIP target as
// every other standalone switch.
func compactSwitch(on *bool, label string, onChange ...func()) ui.Element {
	el := kit.Switch(on, label)
	if len(onChange) > 0 && onChange[0] != nil {
		el.OnChange(onChange[0])
	}
	return el
}
