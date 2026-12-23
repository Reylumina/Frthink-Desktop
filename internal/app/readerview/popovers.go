package readerview

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

func morePanel(props Props, panel ui.Element) {
	panel = kit.StylePopover(panel, 124, design.Space2)
	panel.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
			item := func(label string, action func()) {
				text := kit.TextAction(label).Style(
					style.Width(style.Fill),
					style.Height(28),
					style.FontSize(design.TypeSmallSize),
				)
				text.OnClick(func() {
					props.MoreOpen.Set(false)
					if action != nil {
						action()
					}
				})
			}
			item("在此处加书签", props.OnSetBookmark)
			if props.HasBookmark != nil && props.HasBookmark() {
				item("跳到书签", props.OnJumpBookmark)
				clearAction := kit.DangerAction("清除书签").Style(
					style.Width(style.Fill),
					style.Height(28),
					style.FontSize(design.TypeSmallSize),
					style.Justify(style.Start),
				)
				clearAction.OnClick(func() {
					props.MoreOpen.Set(false)
					if props.OnClearBookmark != nil {
						props.OnClearBookmark()
					}
				})
			}
			kit.HairlineRule()
			item("导出正文", props.OnExportBody)
		})
	})
}

func searchPopover(props Props, panel ui.Element) {
	c := ui.Current()
	query := props.Query
	kit.StylePopover(panel, 300, design.Space4).Style(style.Gap(design.Space3)).Children(func() {
		ui.Text("搜索正文").Style(
			style.FontSize(design.TypeSmallSize),
			style.FontWeight(600),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
		)
		field := kit.SearchField(query, "输入关键词…").Style(style.Width(style.Fill))
		field.OnChange(func() {
			if props.OnSearchQueryChange != nil {
				props.OnSearchQueryChange(query.Peek())
			}
		})
		ui.Dynamic(func() {
			if query.Get() == "" {
				return
			}
			_ = props.BodyRev.Get()
			ui.Row().Style(
				style.Width(style.Fill),
				style.Align(style.Center),
				style.Gap(design.Space2),
			).Children(func() {
				total := 0
				if props.MatchCount != nil {
					total = props.MatchCount()
				}
				status := "无匹配"
				if total > 0 {
					position := 0
					if props.MatchPosition != nil {
						position = props.MatchPosition()
					}
					status = fmt.Sprintf("第 %d / %d 处", position+1, total)
				}
				ui.Text(status).Style(
					style.FontSize(design.TypeCaptionSize),
					style.FontFeatures("tnum"),
					style.Grow(1),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				)
				if total > 0 {
					previous := kit.QuietButton("上一处")
					if props.OnPreviousMatch != nil {
						previous.OnClick(props.OnPreviousMatch)
					}
					next := kit.QuietButton("下一处")
					if props.OnNextMatch != nil {
						next.OnClick(props.OnNextMatch)
					}
				}
			})
		})
	})
}

func displayPopover(props Props, panel ui.Element) {
	c := ui.Current()
	typography := currentTypography(props)
	kit.StylePopover(panel, 300, design.Space4).Style(style.Gap(design.Space3)).Children(func() {
		ui.Text("阅读显示").Style(
			style.FontSize(design.TypeSmallSize),
			style.FontWeight(600),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
		)
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
			ui.Text("字体").Style(
				style.FontSize(design.TypeSmallSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			)
			ui.Dynamic(func() {
				props.FontRev.Get()
				current := currentTypography(props)
				for pair := range slices.Chunk(models.AllReaderFontChoices(), 2) {
					readerFontChoiceRow(props, current, pair)
				}
			})
		})
		typographySliders(props, typography)
		kit.HairlineRule()
		darkPageToggleRow(props)
	})
}

func readerFontChoiceRow(props Props, current Typography, choices []models.ReaderFontChoice) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		for _, choice := range choices {
			active := current.Font == choice ||
				(current.Font == "" && choice == models.ReaderFontSystemDefault)
			readerFontChoiceButton(props, choice, active)
		}
	})
}

func readerFontChoiceButton(props Props, choice models.ReaderFontChoice, active bool) ui.Element {
	c := ui.Current()
	buttonStyle := []style.Attr{
		style.Grow(1),
		style.MinWidth(0),
		style.Height(30),
		style.Padding(0, design.Space2),
		style.Radius(design.RadiusControl),
		style.Align(style.Center),
		style.Justify(style.Center),
		kit.MotionHover,
	}
	buttonStyle = append(buttonStyle, kit.DeskStyle(c, func(p design.Palette) style.Attr {
		attrs := style.Of(
			style.BorderWidth(1),
			style.BorderColor(p.Rule),
			style.Background(p.Paper),
		)
		if active {
			return style.Of(
				attrs,
				style.BorderColor(p.Accent),
				style.Background(p.Accent.Alpha(0.10)),
			)
		}
		return style.Of(attrs, style.Hover(style.Background(p.Hover)))
	}))
	button := kit.Clickable().Label(choice.Title()).Style(buttonStyle...).FocusRing(false).AccessSelected(active)
	button.Children(func() {
		ui.Text(choice.Title()).Style(
			style.Font(fontFamilyFor(choice)),
			style.FontSize(design.TypeCaptionSize),
			style.MaxLines(1),
			kit.DeskStyle(c, func(p design.Palette) style.Attr {
				ink := p.Ink
				if active {
					ink = p.Accent
				}
				return style.TextColor(ink)
			}),
		)
	})
	button.OnClick(func() {
		if active || props.OnSelectReaderFont == nil {
			return
		}
		props.OnSelectReaderFont(choice)
	})
	return button
}

func darkPageToggleRow(props Props) {
	c := ui.Current()
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
		ui.Text("护眼深色纸张").Style(
			style.FontSize(design.TypeSmallSize),
			style.Grow(1),
			style.MinWidth(0),
			style.MaxLines(1),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
		)
		darkPage := props.DarkPage
		kit.Switch(&darkPage, "护眼深色纸张").OnChange(func() {
			if props.OnDarkPageChange != nil {
				props.OnDarkPageChange(darkPage)
			}
		})
	})
}

func typographySliders(props Props, typography Typography) {
	sizeSig := ui.NewSignal(typography.FontSize)
	lineSig := ui.NewSignal(typography.LineHeight)
	gapSig := ui.NewSignal(typography.ParagraphGap)
	lastSize, lastLine, lastGap := typography.FontSize, typography.LineHeight, typography.ParagraphGap
	changed := func() {
		size, line, gap := sizeSig.Peek(), lineSig.Peek(), gapSig.Peek()
		if size == lastSize && line == lastLine && gap == lastGap {
			return
		}
		lastSize, lastLine, lastGap = size, line, gap
		if props.OnDisplayTypography != nil {
			props.OnDisplayTypography(size, line, gap)
		}
	}
	sliderBlock(sliderBlockProps{
		sig: sizeSig, label: "阅读字号",
		format: func(value float64) string { return fmt.Sprintf("%.0f pt", value) },
		lo:     models.MinBodyFontSize, hi: models.MaxBodyFontSize, step: 1,
		onChange: changed,
	})
	sliderBlock(sliderBlockProps{
		sig: lineSig, label: "阅读行距",
		format: func(value float64) string { return fmt.Sprintf("%.1f 倍", value) },
		lo:     models.MinReaderLineHeight, hi: models.MaxReaderLineHeight, step: 0.1,
		onChange: changed,
	})
	sliderBlock(sliderBlockProps{
		sig: gapSig, label: "阅读段距",
		format: func(value float64) string { return fmt.Sprintf("%.0f pt", value) },
		lo:     0, hi: 24, step: 2,
		onChange: changed,
	})
}

type sliderBlockProps struct {
	sig      *ui.Signal[float64]
	label    string
	format   func(float64) string
	lo, hi   float64
	step     float64
	onChange func()
}

func sliderBlock(props sliderBlockProps) {
	c := ui.Current()
	ui.Column().Style(style.Gap(design.Space1)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(props.label).Style(
				style.FontSize(design.TypeSmallSize),
				style.FontWeight(500),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				style.Grow(1),
			)
			ui.Text(func() string { return props.format(props.sig.Get()) }).Style(
				style.FontSize(design.TypeCaptionSize),
				style.FontWeight(400),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				style.FontFeatures("tnum"),
			)
		})
		kit.SliderSignal(props.sig, kit.SliderOptions{
			Lo: props.lo, Hi: props.hi, Step: props.step, Height: 36, TrackHeight: 2, Ticks: true,
		}, props.onChange)
	})
}
