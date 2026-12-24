// Package readerview renders the reading surface: workbench toolbar, chapter
// drawer, virtualized original or translated paragraphs, search/display/more
// popovers and the running footer.
package readerview

import (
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
	OnEdit              func()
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
	props = withDefaults(props)

	root := ui.Column().Style(kit.FillAreaStyle).TabStop(false).FocusRing(false).AutoFocus(ui.FocusOptions{NoRing: true})
	root.OnShortcut(0, ui.KeyBracketLeft, func() {
		if props.TranslationMode || props.OnPreviousChapter == nil {
			return
		}
		props.OnPreviousChapter()
	})
	root.OnShortcut(0, ui.KeyBracketRight, func() {
		if props.TranslationMode || props.OnNextChapter == nil {
			return
		}
		props.OnNextChapter()
	})
	root.OnShortcut(ui.Cmd, ui.KeyF, func() {
		toggleSearch(props)
	})
	root.OnShortcut(0, ui.KeyEscape, func() {
		if closePopovers(props) {
			return
		}
		if props.OnBack != nil {
			props.OnBack()
		}
	})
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

func withDefaults(props Props) Props {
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
	return props
}

func toggleSearch(props Props) {
	if props.TranslationMode || props.SearchOpen == nil {
		return
	}
	open := !props.SearchOpen.Peek()
	if open {
		if props.DisplayOpen != nil {
			props.DisplayOpen.Set(false)
		}
		if props.MoreOpen != nil {
			props.MoreOpen.Set(false)
		}
	}
	props.SearchOpen.Set(open)
}

func closePopovers(props Props) bool {
	closed := false
	for _, sig := range []*ui.Signal[bool]{props.SearchOpen, props.DisplayOpen, props.MoreOpen} {
		if sig != nil && sig.Peek() {
			sig.Set(false)
			closed = true
		}
	}
	return closed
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
			edit := kit.QuietButton("编辑本章").Tooltip("在此编辑当前章节")
			if props.OnEdit != nil {
				edit.OnClick(props.OnEdit)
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
			label      string
			translated bool
		}{
			{label: "原文", translated: false},
			{label: "译文", translated: true},
		} {
			active := props.TranslationMode == item.translated
			button := underlineTab(item.label, active)
			button.OnClick(func() {
				if active || props.OnSelectSource == nil {
					return
				}
				props.OnSelectSource(item.translated)
			})
		}
	})
}

func footer(props Props) {
	c := ui.Current()
	ui.Column().Style(
		style.Width(props.ReaderBandWidth),
		style.AlignSelf(style.Center),
		style.Padding(design.Space2, 0, 0, 0),
	).Children(func() {
		if !props.TranslationMode {
			readingProgressTrack(props.ReaderBandWidth, props.ProgressPercent)
		}
		footerRow(c, props)
	})
}

func readingProgressTrack(bandWidth float32, progressPercent int) {
	trackWidth := max(bandWidth-design.Space5*2, 80)
	progress := float32(progressPercent) / 100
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
			if x <= caretX && progressPercent > 0 {
				color = palette.Accent.Alpha(0.7)
			}
			painter.Fill(ui.Rect{X: x, Y: rect.Y + (rect.H-height)/2, W: 1, H: height}, color, 0.5)
		}
		if progressPercent > 0 {
			painter.Fill(ui.Rect{X: caretX, Y: rect.Y, W: 2, H: rect.H}, palette.Accent, 1)
		}
	})
}

func footerRow(c *ui.Context, props Props) {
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
			style.MinWidth(0),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
		)
		if !props.TranslationMode {
			ui.Textf("%d%%", props.ProgressPercent).Style(
				style.FontSize(design.TypeCaptionSize),
				style.FontFeatures("tnum"),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
			)
			if minutes := remainingReadingMinutes(props.WordCount, props.ProgressPercent); minutes > 0 {
				ui.Textf("约 %d 分钟", minutes).Style(
					style.FontSize(design.TypeCaptionSize),
					style.FontFeatures("tnum"),
					style.NoShrink(true),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
				)
			}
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
}

const charactersPerMinute = 400

func remainingReadingMinutes(wordCount, progressPercent int) int {
	if wordCount <= 0 {
		return 0
	}
	progress := min(max(progressPercent, 0), 100)
	remaining := wordCount * (100 - progress) / 100
	if remaining <= 0 {
		return 0
	}
	return (remaining + charactersPerMinute - 1) / charactersPerMinute
}
