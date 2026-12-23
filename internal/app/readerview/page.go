// Package readerview renders the reading surface: workbench toolbar, chapter
// drawer, virtualized original or translated paragraphs, search/display/more
// popovers and the running footer.
package readerview

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// Typography is the reader's effective display typography for the active book.
type Typography struct {
	Font         models.ReaderFontChoice
	FontFamily   string
	FontSize     float64
	LineHeight   float64
	ParagraphGap float64
}

// Props describes everything the reading surface needs from its owner.
type Props struct {
	Title          string
	Meta           string
	UIFont         string
	Narrow         bool
	ShowTOCButton  bool
	InlineChapters bool
	Chapters       []models.Chapter

	CurrentChapterID   string
	ChapterLabel       string
	ProgressPercent    int
	WordCount          int
	TranslationMode    bool
	ReaderShowChapters bool
	DarkPage           bool
	ReaderBandWidth    float32

	BodyRev     *ui.Signal[uint64]
	FontRev     *ui.Signal[uint64]
	Query       *ui.Signal[string]
	SearchOpen  *ui.Signal[bool]
	DisplayOpen *ui.Signal[bool]
	MoreOpen    *ui.Signal[bool]

	Typography           func() Typography
	TextWidth            func() float32
	ParagraphCount       func() int
	ParagraphAt          func(int) (models.Paragraph, bool)
	ParagraphUTF16       func(int) int
	TranslatedParagraphs func() []models.Paragraph
	ChapterAt            func(int) *models.Chapter
	MatchCount           func() int
	MatchPosition        func() int
	MatchAt              func(int) int
	HasBookmark          func() bool

	PendingJumpRow int
	OnListReady    func(*ui.ListElement[int, int])
	OnJumpConsumed func()

	OnTranslate         func()
	OnBack              func()
	OnToggleChapters    func()
	OnSelectSource      func(bool)
	OnSearchQueryChange func(string)
	OnPreviousMatch     func()
	OnNextMatch         func()
	OnPreviousChapter   func()
	OnNextChapter       func()
	OnSelectChapter     func(models.Chapter)
	OnSetBookmark       func()
	OnJumpBookmark      func()
	OnClearBookmark     func()
	OnExportBody        func()
	OnGoTranslate       func()
	OnSelectReaderFont  func(models.ReaderFontChoice)
	OnDisplayTypography func(size, lineHeight, gap float64)
	OnDarkPageChange    func(bool)
}

// Render draws the reading desk.
func Render(props Props) {
	if props.UIFont == "" {
		props.UIFont = design.FontFamily
	}
	if props.Query == nil {
		props.Query = ui.NewSignal("")
	}
	if props.SearchOpen == nil {
		props.SearchOpen = ui.NewSignal(false)
	}
	if props.DisplayOpen == nil {
		props.DisplayOpen = ui.NewSignal(false)
	}
	if props.MoreOpen == nil {
		props.MoreOpen = ui.NewSignal(false)
	}
	if props.BodyRev == nil {
		props.BodyRev = ui.NewSignal[uint64](0)
	}
	if props.FontRev == nil {
		props.FontRev = ui.NewSignal[uint64](0)
	}

	root := ui.Column().Style(kit.FillAreaStyle)
	root.Children(func() {
		toolbar(props)
		if props.InlineChapters {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(design.Space2, design.Space4, 0, design.Space4),
			).Children(func() {
				chapters(props, true)
			})
		}
		ui.Row().Style(
			style.Grow(1),
			style.Width(style.Fill),
			style.Padding(design.Space3, design.Space4, 0, design.Space4),
			style.Gap(design.Space5),
			style.Align(style.Stretch),
		).Children(func() {
			ui.Column().Style(
				style.Grow(1),
				style.MinWidth(0),
				style.Height(style.Fill),
			).Children(func() {
				textArea(props)
			})
		})
		footer(props)
	})
}

func toolbar(props Props) {
	c := ui.Current()
	kit.WorkbenchTopBar(func() {
		kit.WorkbenchHeading(props.UIFont, props.Title, props.Meta)
		kit.WorkbenchActions(func() {
			sourceToggle(props)
			if props.ShowTOCButton {
				toc := kit.HeaderIconButton(kit.IconBookPages, "目录")
				toc.Style(kit.DeskStyle(c, func(p design.Palette) style.Attr {
					if props.ReaderShowChapters {
						return style.Background(p.Selected)
					}
					return style.Attr{}
				}))
				toc.OnClick(func() {
					if props.OnToggleChapters != nil {
						props.OnToggleChapters()
					}
				})
			}
			if !props.TranslationMode {
				kit.PopoverIconButton(
					kit.IconSearch, "搜索正文", props.SearchOpen,
					func(panel ui.Element) { searchPopover(props, panel) },
					kit.PopoverIconButtonConfig{
						Active: func() bool {
							return props.SearchOpen.Get() || props.Query.Get() != ""
						},
					},
				)
			}
			kit.PopoverIconButton(
				kit.IconSliders, "阅读显示", props.DisplayOpen,
				func(panel ui.Element) { displayPopover(props, panel) },
			)
			kit.PopoverIconButton(
				kit.IconMore, "更多阅读操作", props.MoreOpen,
				func(panel ui.Element) { morePanel(props, panel) },
			)
			translate := kit.QuietButton("翻译")
			if props.OnTranslate != nil {
				translate.OnClick(props.OnTranslate)
			}
			back := kit.QuietButton("返回创作")
			if props.OnBack != nil {
				back.OnClick(props.OnBack)
			}
		})
	})
}

func sourceToggle(props Props) {
	ui.Row().Style(style.Gap(design.Space3), style.Align(style.Center)).Children(func() {
		for _, item := range []struct {
			label string
			trans bool
		}{
			{label: "原文", trans: false},
			{label: "译文", trans: true},
		} {
			active := props.TranslationMode == item.trans
			button := underlineTab(item.label, active)
			button.OnClick(func() {
				if active || props.OnSelectSource == nil {
					return
				}
				props.OnSelectSource(item.trans)
			})
		}
	})
}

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
				choices := models.AllReaderFontChoices()
				for i := 0; i < len(choices); i += 2 {
					ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
						for j := i; j < i+2 && j < len(choices); j++ {
							choice := choices[j]
							active := current.Font == choice ||
								(current.Font == "" && choice == models.ReaderFontSystemDefault)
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
						}
					})
				}
			})
		})
		typographySliders(props, typography)
		kit.HairlineRule()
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

func footer(props Props) {
	c := ui.Current()
	bandWidth := props.ReaderBandWidth
	ui.Column().Style(
		style.Width(bandWidth),
		style.AlignSelf(style.Center),
		style.Padding(design.Space2, 0, 0, 0),
	).Children(func() {
		if !props.TranslationMode {
			trackWidth := bandWidth - design.Space5*2
			if trackWidth < 80 {
				trackWidth = 80
			}
			progress := float32(props.ProgressPercent) / 100
			ui.Box().Style(
				style.Width(trackWidth),
				style.Height(10),
				style.AlignSelf(style.Center),
			).Draw(func(painter *ui.Painter, rect ui.Rect) {
				palette := design.For(painter.Theme())
				const ticks = 48
				step := (rect.W - 2) / float32(ticks-1)
				caretX := rect.X + (rect.W-2)*progress
				for i := range ticks {
					x := rect.X + float32(i)*step
					height := float32(4)
					if i%8 == 0 || i == ticks-1 {
						height = 7
					}
					color := palette.RuleStrong
					if x <= caretX && props.ProgressPercent > 0 {
						color = palette.Accent.Alpha(0.7)
					}
					painter.Fill(ui.Rect{X: x, Y: rect.Y + (rect.H-height)/2, W: 1, H: height}, color, 0.5)
				}
				if props.ProgressPercent > 0 {
					painter.Fill(ui.Rect{X: caretX, Y: rect.Y, W: 2, H: rect.H}, palette.Accent, 1)
				}
			})
		}
		ui.Row().Style(
			style.Width(style.Fill),
			style.Height(design.ControlHeight),
			style.Padding(0, design.Space5),
			style.Gap(design.Space3),
			style.Align(style.Center),
		).Children(func() {
			ui.Text(props.ChapterLabel).Style(
				style.FontSize(design.TypeCaptionSize),
				style.MaxLines(1),
				style.Grow(1),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
			)
			if !props.TranslationMode {
				ui.Textf("%d%%", props.ProgressPercent).Style(
					style.FontSize(design.TypeCaptionSize),
					style.FontFeatures("tnum"),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
				)
			}
			if len(props.Chapters) > 0 && !props.TranslationMode {
				previous := kit.TextAction("上一章")
				if props.OnPreviousChapter != nil {
					previous.OnClick(props.OnPreviousChapter)
				}
				next := kit.TextAction("下一章")
				if props.OnNextChapter != nil {
					next.OnClick(props.OnNextChapter)
				}
			}
		})
	})
}

func chapters(props Props, compact bool) {
	c := ui.Current()
	column := ui.Column().Style(
		style.Gap(design.Space2),
		style.Padding(design.Space3),
		style.Radius(design.RadiusSheet),
		kit.MotionOverlay,
		kit.DeskCardStyle(c),
	)
	if compact {
		column.Style(style.Width(style.Fill), style.Height(170))
	} else {
		column.Style(style.Width(240), style.Height(style.Fill))
	}
	column.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text("目录").Style(
				style.FontSize(design.TypeSmallSize),
				style.FontWeight(600),
				style.Grow(1),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
			)
			ui.Textf("%d 章", len(props.Chapters)).Style(
				style.FontSize(design.TypeCaptionSize),
				style.FontFeatures("tnum"),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
			)
		})
		if len(props.Chapters) == 0 {
			ui.Column().Style(
				style.Grow(1),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Padding(design.Space4),
				style.Gap(design.Space1),
			).Children(func() {
				ui.Text("暂无章节").Style(
					style.FontSize(design.TypeSmallSize),
					style.FontWeight(600),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				)
				ui.Text("添加章节标题后自动生成目录。").Style(
					style.FontSize(design.TypeCaptionSize),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
				)
			})
			return
		}
		ui.List(props.Chapters, func(chapter models.Chapter) string { return chapter.ID }, func(chapter models.Chapter, _ ui.ListRow) {
			current := chapter.ID == props.CurrentChapterID
			rowStyle := []style.Attr{
				style.Width(style.Fill),
				style.Padding(design.Space1, design.Space2),
				style.Radius(design.RadiusTight),
				kit.MotionSurface,
			}
			rowStyle = append(rowStyle, kit.DeskStyle(c, func(p design.Palette) style.Attr {
				if current {
					return style.Background(p.Selected)
				}
				return style.Hover(style.Background(p.Hover))
			}))
			row := kit.Clickable().Label(chapter.Title).Style(rowStyle...).FocusRing(false).AccessSelected(current)
			row.Children(func() {
				weight := 400
				if current {
					weight = 600
				}
				ui.Text(chapter.Title).Style(
					style.FontSize(design.TypeSmallSize),
					style.LineHeight(design.TypeSmallLine),
					style.FontWeight(style.Weight(weight)),
					style.MaxLines(1),
					kit.DeskStyle(c, func(p design.Palette) style.Attr {
						color := p.InkMuted
						if current {
							color = p.Ink
						}
						return style.TextColor(color)
					}),
				)
			})
			row.OnClick(func() {
				if props.OnSelectChapter != nil {
					props.OnSelectChapter(chapter)
				}
			})
		}).RowLabel(func(chapter models.Chapter) string { return chapter.Title }).Scrollbars(false).Style(style.Grow(1))
	})
}

func textArea(props Props) {
	modeKey := "read"
	if props.TranslationMode {
		modeKey = "translate"
	}
	ui.Column().Key("reader-mode:"+modeKey).Style(
		style.Grow(1),
		style.Height(style.Fill),
		style.MinHeight(0),
		kit.MotionTabSwap,
	).Children(func() {
		ui.Dynamic(func() {
			props.BodyRev.Get()
			textBody(props)
		})
	})
}

func textBody(props Props) {
	c := ui.Current()
	typography := currentTypography(props)
	width := float32(640)
	if props.TextWidth != nil {
		width = props.TextWidth()
	}
	if props.TranslationMode {
		var translated []models.Paragraph
		if props.TranslatedParagraphs != nil {
			translated = props.TranslatedParagraphs()
		}
		if len(translated) == 0 {
			ui.Column().Style(
				style.Grow(1),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Padding(design.Space6),
			).Children(func() {
				kit.EmptyState(kit.IconTranslate, "暂无译文", "先在翻译工作台完成翻译。", "前往翻译工作台", props.OnGoTranslate)
			})
			return
		}
		ui.List(translated, func(paragraph models.Paragraph) int { return paragraph.UTF16 }, func(paragraph models.Paragraph, _ ui.ListRow) {
			ui.Row().Style(
				style.Justify(style.Center),
				style.Padding(0, 0, float32(typography.ParagraphGap), 0),
			).Children(func() {
				ui.Column().Style(style.Width(width)).Children(func() {
					ui.Text(Indent(paragraph.Text)).Style(
						style.Font(typography.FontFamily),
						style.FontSize(float32(typography.FontSize)),
						style.LineHeight(float32(typography.LineHeight)),
						style.TextColor(style.Palette.Text),
						style.Width(style.Fill),
					)
				})
			})
		}).RowLabel(func(paragraph models.Paragraph) string {
			return previewText(paragraph.Text, 40)
		}).Scrollbars(false).Style(style.Padding(design.Space6, 0, design.Space6, 0), style.Grow(1))
		return
	}

	count := 0
	if props.ParagraphCount != nil {
		count = props.ParagraphCount()
	}
	if count == 0 {
		ui.Column().Style(
			style.Grow(1),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Padding(design.Space6),
		).Children(func() {
			kit.EmptyState(kit.IconRead, "暂无正文", "写作内容会自动在此排版显示。", "", nil)
		})
		return
	}
	indexes := make([]int, count)
	for i := range indexes {
		indexes[i] = i
	}
	keyFor := func(index int) int { return index }
	if props.ParagraphUTF16 != nil {
		keyFor = props.ParagraphUTF16
	}
	list := ui.List(indexes, keyFor, func(index int, _ ui.ListRow) {
		if props.ParagraphAt == nil {
			return
		}
		paragraph, _ := props.ParagraphAt(index)
		currentMatch := isCurrentMatch(props, index)
		ui.Row().Style(
			style.Justify(style.Center),
			style.Padding(0, 0, float32(typography.ParagraphGap), 0),
		).Children(func() {
			ui.Column().Style(style.Width(width)).Children(func() {
				if index == 0 {
					ui.Column().Style(
						style.Width(style.Fill),
						style.Padding(design.Space6, 0, design.Space4, 0),
						style.Gap(design.Space2),
					).Children(func() {
						ui.Text(props.Title).Style(
							style.Font(typography.FontFamily),
							style.FontSize(design.TypeTitleSize),
							style.FontWeight(600),
							style.LineHeight(design.TypeTitleLine),
							style.TextColor(style.Palette.Text),
						)
						ui.Textf("%d 章 · %s 字", len(props.Chapters), formatCount(props.WordCount)).Style(
							style.FontSize(design.TypeCaptionSize),
							style.FontFeatures("tnum"),
							style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
						)
						ui.Box().Style(
							style.Width(28),
							style.Height(2),
							style.Radius(design.RadiusPill),
							style.Background(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Accent.Alpha(0.55) })),
						)
					})
				}
				var chapter *models.Chapter
				if props.ChapterAt != nil {
					chapter = props.ChapterAt(paragraph.UTF16)
				}
				if chapter != nil && chapter.Location == paragraph.UTF16 {
					ui.Text(chapter.Title).Style(
						style.Font(typography.FontFamily),
						style.FontSize(design.TypeSubtitleSize),
						style.FontWeight(600),
						style.LineHeight(design.TypeSubtitleLine),
						style.Padding(design.Space8, 0, design.Space4, 0),
						style.TextColor(style.Palette.Text),
					)
					return
				}
				bodyStyle := []style.Attr{
					style.Font(typography.FontFamily),
					style.FontSize(float32(typography.FontSize)),
					style.LineHeight(float32(typography.LineHeight)),
					style.Width(style.Fill),
				}
				if currentMatch {
					bodyStyle = append(bodyStyle, style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Accent })))
				} else {
					bodyStyle = append(bodyStyle, style.TextColor(style.Palette.Text))
				}
				ui.Text(Indent(paragraph.Text)).Style(bodyStyle...)
			})
		})
	}).RowLabel(func(index int) string {
		if props.ParagraphAt == nil {
			return ""
		}
		paragraph, _ := props.ParagraphAt(index)
		return previewText(paragraph.Text, 40)
	})
	list.Style(style.Padding(design.Space4, 0, design.Space8, 0), style.Grow(1)).Scrollbars(false)
	if props.OnListReady != nil {
		props.OnListReady(list)
	}
	if props.PendingJumpRow > 0 && props.PendingJumpRow <= count {
		list.ScrollTo(props.PendingJumpRow-1, style.Start)
		if props.OnJumpConsumed != nil {
			props.OnJumpConsumed()
		}
	}
}

func isCurrentMatch(props Props, index int) bool {
	if props.MatchAt == nil || props.MatchCount == nil {
		return false
	}
	total := props.MatchCount()
	if total <= 0 {
		return false
	}
	position := 0
	if props.MatchPosition != nil {
		position = props.MatchPosition()
	}
	return position >= 0 && position < total && props.MatchAt(position) == index
}

func currentTypography(props Props) Typography {
	typography := Typography{
		FontFamily:   design.FontFamily,
		FontSize:     float64(design.TypeBodySize),
		LineHeight:   float64(design.TypeBodyLine),
		ParagraphGap: float64(design.Space2),
	}
	if props.Typography != nil {
		typography = props.Typography()
	}
	if typography.FontFamily == "" {
		typography.FontFamily = fontFamilyFor(typography.Font)
	}
	if typography.FontFamily == "" {
		typography.FontFamily = design.FontFamily
	}
	return typography
}

func fontFamilyFor(choice models.ReaderFontChoice) string {
	switch choice {
	case models.ReaderFontWenkai:
		return "LXGW WenKai, LXGW WenKai Screen, LXGW WenKai GB, 霞鹜文楷, KaiTi, STKaiti, Kaiti SC, BiauKai, " + design.FontFamily
	case models.ReaderFontSerif:
		return "Noto Serif SC, Source Han Serif SC, 思源宋体, Songti SC, STSong, SimSun, NSimSun, Georgia, serif"
	case models.ReaderFontSans:
		return "PingFang SC, Microsoft YaHei UI, Noto Sans SC, Segoe UI, system-ui, sans-serif"
	default:
		return design.FontFamily
	}
}

func underlineTab(label string, active bool) ui.Element {
	c := ui.Current()
	tab := kit.Clickable().Label(label).Role(ui.RoleTab).AccessSelected(active).FocusRing(false).Style(
		style.Height(design.ControlHeightSmall),
		style.Padding(0, design.Space1),
		style.Radius(0),
		style.Background(style.Transparent),
		style.Pressed(style.Scale(0.97)),
		kit.MotionPress,
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			attrs := style.Of(
				style.Hover(style.Background(p.Hover)),
				style.Focused(style.Background(p.Hover)),
			)
			if active {
				return style.Of(
					attrs,
					style.BorderWidth(0, 0, 2, 0),
					style.BorderColor(p.Accent),
				)
			}
			return style.Of(
				attrs,
				style.BorderWidth(0),
				style.BorderColor(style.Transparent),
			)
		}),
	)
	tab.Children(func() {
		ui.Text(label).Style(
			style.FontSize(design.TypeSmallSize),
			style.MaxLines(1),
			kit.DeskStyle(c, func(p design.Palette) style.Attr {
				weight := 400
				color := p.InkMuted
				if active {
					weight = 600
					color = p.Ink
				}
				return style.Of(
					style.FontWeight(style.Weight(weight)),
					style.TextColor(color),
					style.GroupHover(style.TextColor(p.Ink)),
				)
			}),
		)
	})
	return tab
}

func previewText(text string, limit int) string {
	if limit < 0 {
		limit = 0
	}
	if !strings.ContainsAny(text, "\r\n") {
		count := 0
		for offset := 0; offset < len(text); {
			if count == limit {
				return text[:offset] + "…"
			}
			_, size := utf8.DecodeRuneInString(text[offset:])
			if size == 0 {
				break
			}
			offset += size
			count++
		}
		return text
	}
	var builder strings.Builder
	builder.Grow(min(len(text), limit*3+3))
	runes := 0
	truncated := false
	writePart := func(part string) bool {
		for offset := 0; offset < len(part); {
			if runes >= limit {
				truncated = true
				return false
			}
			r, size := utf8.DecodeRuneInString(part[offset:])
			if size == 0 {
				break
			}
			builder.WriteRune(r)
			offset += size
			runes++
		}
		return true
	}
	first := true
	start := 0
	for i := 0; i <= len(text); i++ {
		if i < len(text) && text[i] != '\r' && text[i] != '\n' {
			continue
		}
		part := strings.TrimSpace(text[start:i])
		start = i + 1
		if part == "" {
			continue
		}
		if !first && !writePart("；") {
			break
		}
		first = false
		if !writePart(part) {
			break
		}
	}
	if truncated {
		builder.WriteString("…")
	}
	return builder.String()
}

func formatCount(count int) string {
	if count >= 10000 {
		return fmt.Sprintf("%.1f 万", float64(count)/10000)
	}
	return fmt.Sprintf("%d", count)
}

// TextWidth returns the reader's prose measure for a page width and font size.
func TextWidth(pageWidth float32, narrow bool, fontSize float64) float32 {
	width := pageWidth - 56
	if !narrow {
		width = pageWidth - 120
	}
	if fontSize <= 0 {
		fontSize = 17
	}
	measure := float32(fontSize * 36)
	if limit := measure * 46 / 36; width > limit {
		width = limit
	}
	if width < 260 {
		width = 260
	}
	return width
}

// BandWidth returns the footer band width, including its horizontal inset.
func BandWidth(pageWidth float32, narrow bool, fontSize float64) float32 {
	return TextWidth(pageWidth, narrow, fontSize) + design.Space6*2
}

// DarkTheme swaps the frame to the active family's dark palette while the
// reader's night paper is open.
func DarkTheme(theme *ui.Theme) *ui.Theme {
	if theme == nil {
		return nil
	}
	dark := *theme
	dark.Dark = true
	design.ApplyTheme(&dark, design.For(&dark))
	dark.Background = design.ReaderDarkPaper
	dark.Text = design.ReaderDarkInk
	return &dark
}

// Ink returns the current theme ink, falling back to the desk palette.
func Ink(theme *ui.Theme) style.Color {
	if theme != nil {
		return theme.Text
	}
	return design.For(nil).Ink
}

// Indent adds classic Chinese two-em first-line indentation ("\u3000\u3000")
// to every body paragraph line, normalizing existing leading spaces/tabs and
// skipping empty lines and Markdown structural lines.
func Indent(text string) string {
	if text == "" {
		return text
	}
	unchanged := true
	for start := 0; ; {
		end := strings.IndexByte(text[start:], '\n')
		line := text[start:]
		if end >= 0 {
			line = text[start : start+end]
		}
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !isMarkdownBlockLine(trimmed) {
			if len(line) != len(trimmed)+6 || !strings.HasPrefix(line, "\u3000\u3000") || line[6:] != trimmed {
				unchanged = false
				break
			}
		} else if line != trimmed {
			unchanged = false
			break
		}
		if end < 0 {
			break
		}
		start += end + 1
	}
	if unchanged {
		return text
	}
	var builder strings.Builder
	builder.Grow(len(text) + 6)
	start := 0
	first := true
	for {
		if !first {
			builder.WriteByte('\n')
		}
		first = false
		end := strings.IndexByte(text[start:], '\n')
		line := text[start:]
		if end >= 0 {
			line = text[start : start+end]
		}
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !isMarkdownBlockLine(trimmed) {
			builder.WriteString("\u3000\u3000")
		}
		builder.WriteString(trimmed)
		if end < 0 {
			break
		}
		start += end + 1
	}
	return builder.String()
}

func isMarkdownBlockLine(trimmed string) bool {
	if strings.HasPrefix(trimmed, "#") ||
		strings.HasPrefix(trimmed, ">") ||
		strings.HasPrefix(trimmed, "```") ||
		strings.HasPrefix(trimmed, "- ") ||
		strings.HasPrefix(trimmed, "* ") ||
		strings.HasPrefix(trimmed, "+ ") ||
		strings.HasPrefix(trimmed, "---") ||
		strings.HasPrefix(trimmed, "***") ||
		strings.HasPrefix(trimmed, "___") {
		return true
	}
	i := 0
	for i < len(trimmed) && trimmed[i] >= '0' && trimmed[i] <= '9' {
		i++
	}
	return i > 0 && i+1 < len(trimmed) && (trimmed[i] == '.' || trimmed[i] == ')') && trimmed[i+1] == ' '
}
