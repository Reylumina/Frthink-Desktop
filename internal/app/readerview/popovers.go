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
	c := ui.Current()
	panel = kit.StylePopover(panel, 240, design.Space2)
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
			if props.HasContinuationAnchor && !props.TranslationMode {
				item("跳到续写锚点", props.OnJumpContinuationAnchor)
			}
			ui.Dynamic(func() {
				_ = props.BodyRev.Get()
				var bookmarks []models.ReaderBookmark
				if props.Bookmarks != nil {
					bookmarks = props.Bookmarks()
				}
				has := len(bookmarks) > 0 || (props.HasBookmark != nil && props.HasBookmark())
				if !has {
					return
				}
				if len(bookmarks) > 0 {
					kit.HairlineRule()
					ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(
						style.Width(style.Fill),
						style.MaxHeight(180),
					).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
							ui.For(bookmarks, func(bm models.ReaderBookmark) string { return bm.ID }, func(bm models.ReaderBookmark) {
								bookmarkRow(c, props, bm)
							})
						})
					})
				}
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
			})
			kit.HairlineRule()
			item("导出正文", props.OnExportBody)
		})
	})
}

func bookmarkRow(c *ui.Context, props Props, bm models.ReaderBookmark) {
	label := bm.Label
	if label == "" {
		label = fmt.Sprintf("位置 %d", bm.Offset)
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(design.Space1),
		style.Align(style.Center),
	).Children(func() {
		jump := kit.Clickable().Label(label).FocusRing(false).Style(
			style.Grow(1),
			style.MinWidth(0),
			style.Height(28),
			style.Padding(0, design.Space1),
			style.Radius(design.RadiusTight),
			style.Align(style.Center),
			kit.DeskStyle(c, func(p design.Palette) style.Attr {
				return style.Hover(style.Background(p.Hover))
			}),
		)
		jump.Children(func() {
			ui.Text(label).Style(
				style.FontSize(design.TypeSmallSize),
				style.MaxLines(1),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
			)
		})
		jump.OnClick(func() {
			props.MoreOpen.Set(false)
			if props.OnJumpBookmarkItem != nil {
				props.OnJumpBookmarkItem(bm)
			}
		})
		del := kit.DangerAction("删除").Label("删除书签 "+label).Style(
			style.FontSize(design.TypeCaptionSize),
			style.NoShrink(true),
		)
		del.OnClick(func() {
			if props.OnDeleteBookmarkItem != nil {
				props.OnDeleteBookmarkItem(bm)
			}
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
			searchStatusRow(c, props)
		})
	})
}

func searchStatusRow(c *ui.Context, props Props) {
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
				ui.For(fontChoicePairs, func(pair []models.ReaderFontChoice) string {
					return string(pair[0])
				}, func(pair []models.ReaderFontChoice) {
					fontChoiceRow(props, current, pair)
				})
			})
		})
		typographySliders(props, typography)
		kit.HairlineRule()
		darkPageToggleRow(props)
		if props.TranslationMode {
			toggleRow("译文首行缩进排版", props.TranslationTypeset, props.OnTranslationTypesetChange)
			toggleRow("中文弯引号转换", props.TranslationChineseQuotes, props.OnTranslationChineseQuotesChange)
		}
	})
}

func fontChoiceRow(props Props, current Typography, choices []models.ReaderFontChoice) {
	type fontItem struct {
		choice models.ReaderFontChoice
		active bool
	}
	items := make([]fontItem, len(choices))
	for i, choice := range choices {
		active := current.Font == choice ||
			(current.Font == "" && choice == models.ReaderFontSystemDefault)
		items[i] = fontItem{choice: choice, active: active}
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		ui.For(items, func(item fontItem) string { return string(item.choice) }, func(item fontItem) {
			fontChoiceButton(props, item.choice, item.active)
		})
	})
}

var fontChoicePairs = slices.Collect(slices.Chunk(models.AllReaderFontChoices(), 2))

func fontChoiceButton(props Props, choice models.ReaderFontChoice, active bool) ui.Element {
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
	toggleRow("护眼深色纸张", props.DarkPage, props.OnDarkPageChange)
}

func toggleRow(label string, initial bool, onChange func(bool)) {
	c := ui.Current()
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
		ui.Text(label).Style(
			style.FontSize(design.TypeSmallSize),
			style.Grow(1),
			style.MinWidth(0),
			style.MaxLines(1),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
		)
		value := initial
		kit.Switch(&value, label).OnChange(func() {
			if onChange != nil {
				onChange(value)
			}
		})
	})
}

func typographySliders(props Props, typography Typography) {
	size := ui.NewSignal(typography.FontSize)
	lineHeight := ui.NewSignal(typography.LineHeight)
	gap := ui.NewSignal(typography.ParagraphGap)
	lastSize, lastLineHeight, lastGap := typography.FontSize, typography.LineHeight, typography.ParagraphGap
	changed := func() {
		sizeValue, lineValue, gapValue := size.Peek(), lineHeight.Peek(), gap.Peek()
		if sizeValue == lastSize && lineValue == lastLineHeight && gapValue == lastGap {
			return
		}
		lastSize, lastLineHeight, lastGap = sizeValue, lineValue, gapValue
		if props.OnDisplayTypography != nil {
			props.OnDisplayTypography(sizeValue, lineValue, gapValue)
		}
	}
	sliderBlock(sliderSpec{
		signal: size, label: "阅读字号",
		format:   func(value float64) string { return fmt.Sprintf("%.0f pt", value) },
		minValue: models.MinBodyFontSize, maxValue: models.MaxBodyFontSize, step: 1,
		onChange: changed,
	})
	sliderBlock(sliderSpec{
		signal: lineHeight, label: "阅读行距",
		format:   func(value float64) string { return fmt.Sprintf("%.1f 倍", value) },
		minValue: models.MinReaderLineHeight, maxValue: models.MaxReaderLineHeight, step: 0.1,
		onChange: changed,
	})
	sliderBlock(sliderSpec{
		signal: gap, label: "阅读段距",
		format:   func(value float64) string { return fmt.Sprintf("%.0f pt", value) },
		minValue: 0, maxValue: 24, step: 2,
		onChange: changed,
	})
}

type sliderSpec struct {
	signal             *ui.Signal[float64]
	label              string
	format             func(float64) string
	minValue, maxValue float64
	step               float64
	onChange           func()
}

func sliderBlock(props sliderSpec) {
	c := ui.Current()
	ui.Column().Style(style.Gap(design.Space1)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(props.label).Style(
				style.FontSize(design.TypeSmallSize),
				style.FontWeight(500),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				style.Grow(1),
			)
			ui.Text(func() string { return props.format(props.signal.Get()) }).Style(
				style.FontSize(design.TypeCaptionSize),
				style.FontWeight(400),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				style.FontFeatures("tnum"),
			)
		})
		kit.SliderSignal(props.signal, kit.SliderOptions{
			Lo: props.minValue, Hi: props.maxValue, Step: props.step, Height: 36, TrackHeight: 2, Ticks: true,
		}, props.onChange)
	})
}
