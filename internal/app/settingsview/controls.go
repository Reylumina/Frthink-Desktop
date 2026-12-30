// Package settingsview renders the pure, Props-driven settings controls, cards,
// and sections extracted from internal/app/settings*.go.
package settingsview

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// ModuleHead is a settings card header: a title, an optional hint below it,
// an optional state pill beside the title, and trailing actions.
type ModuleHead struct {
	Title      string
	TitleValue func() string
	Hint       string
	State      string
	Actions    func()
}

// ModuleCard renders a full-width card with the shared settings surface.
func ModuleCard(head ModuleHead, body func()) {
	ModulePane(head, body).Style(style.Width(style.Fill))
}

// ModulePane builds the same card while leaving outer sizing to the caller.
func ModulePane(head ModuleHead, body func()) ui.Element {
	return kit.CardMaterial().Style(style.MinHeight(0), style.Padding(design.Space5)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(design.Space4)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.NoShrink(true), style.Gap(design.Space1)).Children(func() {
				cardHead(head)
			})
			body()
		})
	})
}

func cardHead(head ModuleHead) {
	c := ui.Current()
	if head.Title != "" || head.TitleValue != nil {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space3)).Children(func() {
			title := ui.Text(head.Title)
			if head.TitleValue != nil {
				title = ui.Text(head.TitleValue)
			}
			title.Style(
				style.FontSize(design.TypeHeadingSize),
				style.FontWeight(600),
				style.LetterSpacing(-0.2),
				style.MaxLines(1),
				style.NoShrink(true),
			)
			if head.State != "" {
				kit.StatusPill(head.State, kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted }))
			}
			ui.Spacer().Style(style.Grow(1))
			if head.Actions != nil {
				head.Actions()
			}
		})
	}
	if head.Hint != "" {
		ui.Text(head.Hint).Style(
			style.FontSize(design.TypeSmallSize),
			style.LineHeight(design.TypeSmallLine),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
		)
	}
}

// SectionShell wraps a settings tab body in the shared scroll column so every
// settings tab keeps the same outer inset and card shadow room.
func SectionShell(body func()) {
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1)).Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(design.Space4, design.Space3, design.Space8, design.Space3),
			style.Gap(design.Space5),
		).Children(body)
	})
}

// TypographySliderProps configures the shared font-size, line-height and
// paragraph-gap controls used by appearance settings and reader display.
type TypographySliderProps struct {
	SizeLabel, LineLabel, GapLabel string
	Size, LineHeight, Gap          *float64
	OnChange                       func()
}

// TypographySliders draws the shared font-size, line-height and paragraph-gap
// controls.
func TypographySliders(props TypographySliderProps) {
	sizeSig := ui.NewSignal(*props.Size)
	SliderDynamic(props.SizeLabel, func() string {
		return fmt.Sprintf("%.0f pt", sizeSig.Get())
	}, func() {
		NotchSliderSignal(sizeSig, models.MinBodyFontSize, models.MaxBodyFontSize, 1, func() {
			if value := sizeSig.Peek(); value != *props.Size {
				*props.Size = value
				if props.OnChange != nil {
					props.OnChange()
				}
			}
		})
	}).Style(style.Width(style.Fill))
	lineSig := ui.NewSignal(*props.LineHeight)
	SliderDynamic(props.LineLabel, func() string {
		return fmt.Sprintf("%.1f 倍", lineSig.Get())
	}, func() {
		NotchSliderSignal(lineSig, models.MinReaderLineHeight, models.MaxReaderLineHeight, 0.1, func() {
			if value := lineSig.Peek(); value != *props.LineHeight {
				*props.LineHeight = value
				if props.OnChange != nil {
					props.OnChange()
				}
			}
		})
	}).Style(style.Width(style.Fill))
	gapSig := ui.NewSignal(*props.Gap)
	SliderDynamic(props.GapLabel, func() string {
		return fmt.Sprintf("%.0f pt", gapSig.Get())
	}, func() {
		NotchSliderSignal(gapSig, 0, 24, 2, func() {
			if value := gapSig.Peek(); value != *props.Gap {
				*props.Gap = value
				if props.OnChange != nil {
					props.OnChange()
				}
			}
		})
	}).Style(style.Width(style.Fill))
}

// Label renders a muted settings field label.
func Label(label string) {
	c := ui.Current()
	ui.Text(label).Style(
		style.FontSize(design.TypeSmallSize),
		style.FontWeight(500),
		style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
	)
}

// TextInput renders a full-width settings text or password input.
func TextInput(value *string, label, placeholder string, password bool, onChange ...func()) {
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

// Select renders a standard-height settings select dropdown over strings.
func Select(selected *string, options []string, onChange ...func()) {
	kit.SelectField(selected, options, func(option string) string { return option }, 0, design.ControlHeightComfort, onChange...)
}

// TwoColumns lays out two equal-width 1fr tracks via native CSS Grid so
// dynamic readouts in either column never shift the split.
func TwoColumns(build func()) {
	ui.Box().Style(
		style.Width(style.Fill),
		style.Columns(style.Repeat(2, style.Fr(1))),
		style.Gap(design.Space6),
	).Children(build)
}

// SliderDynamic binds the trailing readout to a reactive value so a slider
// drag updates its label without rebuilding the control.
func SliderDynamic(label string, value func() string, control func()) ui.Element {
	c := ui.Current()
	return ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(design.Space1)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text(label).Style(
				style.FontSize(design.TypeSmallSize),
				style.FontWeight(500),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				style.Grow(1),
				style.MinWidth(0),
				style.MaxLines(1),
			)
			ui.Text(value).Style(
				style.FontSize(design.TypeCaptionSize),
				style.FontWeight(400),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				style.FontFeatures("tnum"),
				style.NoShrink(true),
				style.MaxLines(1),
			)
		})
		control()
	})
}

// Slider draws a SliderDynamic with a caller-owned signal and hairline rail.
func Slider(label string, value func() string, sig *ui.Signal[float64], lo, hi, step float64, onChange ...func()) ui.Element {
	return SliderDynamic(label, value, func() {
		NotchSliderSignal(sig, lo, hi, step, onChange...)
	})
}

// NotchSliderSignal is the native SliderBase drawn as a hairline rail, editing
// a caller-owned signal so reactive readouts follow the same value the slider
// moves.
func NotchSliderSignal(sig *ui.Signal[float64], lo, hi, step float64, onChange ...func()) {
	kit.SliderSignal(sig, kit.SliderOptions{
		Lo: lo, Hi: hi, Step: step, Height: 36, TrackHeight: 2, Ticks: true,
	}, onChange...)
}

// Switch renders a full-width labeled settings switch row.
func Switch(on *bool, label string, onChange ...func()) ui.Element {
	c := ui.Current()
	sig := ui.NewSignal(*on)
	row := ui.SwitchBase(sig).Label(label).Group().Style(
		style.Width(style.Fill),
		style.Height(design.ControlHeightComfort),
		style.Padding(0, design.Space2),
		style.Radius(design.RadiusTight),
		style.Background(style.Transparent),
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			return style.Of(
				style.Hover(style.Background(p.Hover)),
				style.Pressed(style.Background(p.Pressed)),
			)
		}),
		kit.MotionSwitch,
	)
	row.OnChange(func() {
		*on = sig.Peek()
		if len(onChange) > 0 && onChange[0] != nil {
			onChange[0]()
		}
	})
	row.Children(func() {
		ui.Text(label).Style(style.FontSize(design.TypeUISize), style.FontWeight(400), style.Grow(1))
		kit.SwitchFace(sig)
	})
	return row
}

// CompactSwitch is the switch used inside list rows where the label is
// already the row's text.
func CompactSwitch(on *bool, label string, onChange ...func()) ui.Element {
	el := kit.Switch(on, label)
	if len(onChange) > 0 && onChange[0] != nil {
		el.OnChange(onChange[0])
	}
	return el
}

// ValueRow renders a label and static trailing tabular value.
func ValueRow(label, value string) {
	ValueRowDynamic(label, func() string { return value })
}

// ValueRowDynamic renders a label and reactive trailing tabular value.
func ValueRowDynamic(label string, value func() string) {
	ctx := ui.Current()
	ui.Row().Style(kit.FormRowStyle).Children(func() {
		ui.Text(label).Style(
			style.FontSize(design.TypeUISize),
			style.TextColor(kit.DeskColor(ctx, func(p design.Palette) style.Color { return p.Ink })),
			style.Grow(1),
		)
		ui.Text(value).Style(
			style.FontSize(design.TypeSmallSize),
			style.TextColor(kit.DeskColor(ctx, func(p design.Palette) style.Color { return p.InkMuted })),
			style.FontFeatures("tnum"),
		)
	})
}

// DrillRow renders a navigation row with a title, trailing detail and chevron.
func DrillRow(title, detail string, onClick func()) {
	row := kit.Clickable().Label(title).Style(
		style.Width(style.Fill),
		style.Height(design.ControlHeightRow),
		style.Padding(0, design.Space2),
		style.Gap(design.Space2),
		style.Justify(style.Start),
		style.Align(style.Center),
		style.Radius(design.RadiusTight),
		style.Pressed(style.Scale(0.985)),
		kit.MotionPress,
		kit.HoverBg(),
	)
	row.Children(func() {
		ui.Text(title).Style(
			style.FontSize(design.TypeUISize),
			kit.TextInk(),
			style.Grow(1),
		)
		if detail != "" {
			ui.Text(detail).Style(
				style.FontSize(design.TypeCaptionSize),
				kit.TextMuted(),
				style.FontFeatures("tnum"),
			)
		}
		ui.Icon(kit.IconChevronRight).Style(
			style.Width(14),
			style.Height(14),
			kit.TextTertiary(),
		)
	})
	row.OnClick(func() {
		if onClick != nil {
			onClick()
		}
	})
}

// SubHeader renders the back row of a secondary settings page.
func SubHeader(action string, onBack, onAction func()) {
	ui.Row().Style(
		style.Width(style.Fill),
		style.Height(design.ControlHeightRow),
		style.Gap(design.Space2),
		style.Align(style.Center),
	).Children(func() {
		back := kit.Clickable().Label("返回提示词与资料").Style(
			style.Height(design.ControlHeight),
			style.Padding(0, design.Space2),
			style.Gap(design.Space1),
			style.Radius(design.RadiusTight),
			style.Background(style.Transparent),
			style.BorderWidth(0),
			style.BorderColor(style.Transparent),
			kit.HoverBg(),
			kit.MotionHover,
		)
		back.Children(func() {
			ui.Icon(kit.IconArrow).Style(
				style.Width(14),
				style.Height(14),
				kit.TextMuted(),
			)
			ui.Text("提示词与资料").Style(
				style.FontSize(design.TypeSmallSize),
				kit.TextMuted(),
			)
		})
		back.OnClick(func() {
			if onBack != nil {
				onBack()
			}
		})
		ui.Spacer().Style(style.Grow(1))
		if action != "" {
			kit.SecondaryButton(action).OnClick(func() {
				if onAction != nil {
					onAction()
				}
			})
		}
	})
}
