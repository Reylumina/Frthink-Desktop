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
type typographySliderProps struct {
	sizeLabel, lineLabel, gapLabel string
	size, lineHeight, gap          *float64
	onChange                       func()
}

// typographySliders draws the shared font-size, line-height and paragraph-gap
// controls used by both the appearance settings and the reader display popover.
func typographySliders(props typographySliderProps) {
	sizeSig := ui.NewSignal(*props.size)
	settingSliderDynamic(props.sizeLabel, func() string {
		return fmt.Sprintf("%.0f pt", sizeSig.Get())
	}, func() {
		notchSliderSignal(sizeSig, models.MinBodyFontSize, models.MaxBodyFontSize, 1, func() {
			if value := sizeSig.Peek(); value != *props.size {
				*props.size = value
				props.onChange()
			}
		})
	}).Style(style.Width(style.Fill))
	lineSig := ui.NewSignal(*props.lineHeight)
	settingSliderDynamic(props.lineLabel, func() string {
		return fmt.Sprintf("%.1f 倍", lineSig.Get())
	}, func() {
		notchSliderSignal(lineSig, models.MinReaderLineHeight, models.MaxReaderLineHeight, 0.1, func() {
			if value := lineSig.Peek(); value != *props.lineHeight {
				*props.lineHeight = value
				props.onChange()
			}
		})
	}).Style(style.Width(style.Fill))
	gapSig := ui.NewSignal(*props.gap)
	settingSliderDynamic(props.gapLabel, func() string {
		return fmt.Sprintf("%.0f pt", gapSig.Get())
	}, func() {
		notchSliderSignal(gapSig, 0, 24, 2, func() {
			if value := gapSig.Peek(); value != *props.gap {
				*props.gap = value
				props.onChange()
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

// settingTwoColumns lays out two equal-width 1fr tracks via MyGo's native CSS
// Grid (`minmax(0, 1fr)`), so dynamic readouts in either column never shift
// the split or jitter adjacent sliders.
func settingTwoColumns(build func()) {
	ui.Box().Style(
		style.Width(style.Fill),
		style.Columns(style.Repeat(2, style.Fr(1))),
		style.Gap(PanelGutter),
	).Children(build)
}

// settingSliderDynamic binds the trailing readout to a reactive value so a
// slider drag updates its label without rebuilding the control.
func settingSliderDynamic(label string, value func() string, control func()) ui.Element {
	c := ui.Current()
	return ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(Space1)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
			ui.Text(label).Style(
				style.FontSize(TypeSmallSize),
				style.FontWeight(500),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.Grow(1),
				style.MinWidth(0),
				style.MaxLines(1),
			)
			ui.Text(value).Style(
				style.FontSize(TypeCaptionSize),
				style.FontWeight(400),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.FontFeatures("tnum"),
				style.NoShrink(true),
				style.MaxLines(1),
			)
		})
		control()
	})
}

// notchSliderSignal is the native SliderBase drawn as a hairline rail, editing
// a caller-owned signal so reactive readouts follow the same value the slider
// moves.
func notchSliderSignal(sig *ui.Signal[float64], lo, hi, step float64, onChange ...func()) {
	kit.SliderSignal(sig, kit.SliderOptions{
		Lo: lo, Hi: hi, Step: step, Height: 36, TrackHeight: 2, Ticks: true,
	}, onChange...)
}

func settingSwitch(on *bool, label string, onChange ...func()) ui.Element {
	c := ui.Current()
	sig := ui.NewSignal(*on)
	row := ui.SwitchBase(sig).Label(label).Group().Style(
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
	row.OnChange(func() {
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
