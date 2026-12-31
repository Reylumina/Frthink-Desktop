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

// Typography is the shared prose typography for the active book.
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

	CurrentChapterID         string
	ChapterLabel             string
	CanPreviousChapter       bool
	CanNextChapter           bool
	Progress                 float64
	WordCount                int
	TranslationMode          bool
	TranslationTypeset       bool
	TranslationChineseQuotes bool
	ReaderShowChapters       bool
	DarkPage                 bool
	ReaderBandWidth          float32

	BodyRev     *ui.Signal[uint64]
	FontRev     *ui.Signal[uint64]
	Query       *ui.Signal[string]
	SearchOpen  *ui.Signal[bool]
	DisplayOpen *ui.Signal[bool]
	MoreOpen    *ui.Signal[bool]

	Typography            func() Typography
	TextWidth             func() float32
	ParagraphCount        func() int
	ParagraphAt           func(int) (models.Paragraph, bool)
	ParagraphUTF16        func(int) int
	TranslatedParagraphs  func() []models.Paragraph
	ChapterAt             func(int) *models.Chapter
	MatchCount            func() int
	MatchPosition         func() int
	MatchAt               func(int) int
	HasBookmark           func() bool
	Bookmarks             func() []models.ReaderBookmark
	HasContinuationAnchor bool

	PendingJumpRow int
	OnListReady    func(*ui.ListElement[int, int])
	OnJumpConsumed func()

	OnTranslate                      func()
	OnBack                           func()
	OnEdit                           func()
	OnToggleChapters                 func()
	OnSelectSource                   func(bool)
	OnSearchQueryChange              func(string)
	OnPreviousMatch                  func()
	OnNextMatch                      func()
	OnPreviousParagraph              func()
	OnNextParagraph                  func()
	OnJumpContinuationAnchor         func()
	OnPreviousChapter                func()
	OnNextChapter                    func()
	OnSelectChapter                  func(models.Chapter)
	OnSetBookmark                    func()
	OnJumpBookmark                   func()
	OnJumpBookmarkItem               func(models.ReaderBookmark)
	OnDeleteBookmarkItem             func(models.ReaderBookmark)
	OnClearBookmark                  func()
	OnExportBody                     func()
	OnGoTranslate                    func()
	OnSelectReaderFont               func(models.ReaderFontChoice)
	OnDisplayTypography              func(size, lineHeight, gap float64)
	OnDarkPageChange                 func(bool)
	OnTranslationTypesetChange       func(bool)
	OnTranslationChineseQuotesChange func(bool)
}

// Render draws the reading desk.
func Render(props Props) {
	root := ui.Column().Style(kit.FillAreaStyle).TabStop(false).FocusRing(false).AutoFocus(ui.FocusOptions{NoRing: true})
	root.OnShortcut(0, ui.KeyBracketLeft, func() {
		props.OnPreviousChapter()
	})
	root.OnShortcut(0, ui.KeyBracketRight, func() {
		props.OnNextChapter()
	})
	root.OnShortcut(ui.Cmd, ui.KeyF, func() {
		toggleSearch(props)
	})
	root.OnShortcut(0, ui.KeyEscape, func() {
		if closePopovers(props) {
			return
		}
		props.OnBack()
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

func toggleSearch(props Props) {
	open := !props.SearchOpen.Peek()
	if open {
		props.DisplayOpen.Set(false)
		props.MoreOpen.Set(false)
	}
	props.SearchOpen.Set(open)
}

func closePopovers(props Props) bool {
	closed := false
	for _, sig := range []*ui.Signal[bool]{props.SearchOpen, props.DisplayOpen, props.MoreOpen} {
		if sig.Peek() {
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
					props.OnToggleChapters()
				})
			}
			kit.PopoverIconButton(
				kit.IconSearch, "搜索正文", props.SearchOpen,
				func(panel ui.Element) { searchPopover(props, panel) },
				kit.PopoverIconButtonConfig{
					Active: func() bool {
						return props.SearchOpen.Get() || props.Query.Get() != ""
					},
				},
			)
			kit.PopoverIconButton(
				kit.IconSliders, "阅读显示", props.DisplayOpen,
				func(panel ui.Element) { displayPopover(props, panel) },
			)
			kit.PopoverIconButton(
				kit.IconMore, "更多阅读操作", props.MoreOpen,
				func(panel ui.Element) { morePanel(props, panel) },
			)
			kit.QuietButton("翻译").OnClick(props.OnTranslate)
			kit.QuietButton("编辑本章").Tooltip("在此编辑当前章节").OnClick(props.OnEdit)
			kit.QuietButton("返回创作").OnClick(props.OnBack)
		})
	})
}

func sourceToggle(props Props) {
	type sourceChoice struct {
		key        string
		label      string
		translated bool
		active     bool
	}
	choices := []sourceChoice{
		{key: "original", label: "原文", translated: false, active: !props.TranslationMode},
		{key: "translated", label: "译文", translated: true, active: props.TranslationMode},
	}
	ui.Row().Style(style.Gap(design.Space3), style.Align(style.Center)).Children(func() {
		ui.For(choices, func(item sourceChoice) string { return item.key }, func(item sourceChoice) {
			button := underlineTab(item.label, item.active)
			button.OnClick(func() {
				if item.active {
					return
				}
				props.OnSelectSource(item.translated)
			})
		})
	})
}

func footer(props Props) {
	c := ui.Current()
	ui.Row().Style(
		style.Width(props.ReaderBandWidth),
		style.AlignSelf(style.Center),
		style.Height(design.ControlHeight),
		style.Padding(0, design.Space5),
		style.Gap(design.Space3),
		style.Align(style.Center),
	).Children(func() {
		ui.Text(props.ChapterLabel).Style(
			style.FontSize(design.TypeCaptionSize),
			style.MaxLines(1),
			style.NoShrink(true),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
		)
		if props.TranslationMode {
			ui.Spacer().Style(style.Grow(1))
			if len(props.TranslatedParagraphs()) > 0 {
				kit.QuietButton("上一段").OnClick(props.OnPreviousParagraph)
				kit.QuietButton("下一段").OnClick(props.OnNextParagraph)
			}
			return
		}
		ui.ProgressBar(props.Progress/100).Label("阅读进度").Style(
			style.Grow(1),
			style.Height(4),
			style.Radius(design.RadiusPill),
			kit.DeskStyle(c, func(p design.Palette) style.Attr {
				return style.Of(
					style.Background(p.Rule),
					style.TextColor(p.Accent),
				)
			}),
		)
		ui.Textf("%.1f%%", props.Progress).Style(
			style.FontSize(design.TypeCaptionSize),
			style.FontFeatures("tnum"),
			style.NoShrink(true),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
		)
		if props.HasContinuationAnchor {
			kit.QuietButton("跳到续写锚点").OnClick(props.OnJumpContinuationAnchor)
		}
		if props.ParagraphCount() > 0 {
			kit.QuietButton("上一段").OnClick(props.OnPreviousParagraph)
			kit.QuietButton("下一段").OnClick(props.OnNextParagraph)
		}
		if len(props.Chapters) > 0 {
			prev := kit.QuietButton("上一章").Disabled(!props.CanPreviousChapter)
			if props.CanPreviousChapter {
				prev.OnClick(props.OnPreviousChapter)
			}
			next := kit.QuietButton("下一章").Disabled(!props.CanNextChapter)
			if props.CanNextChapter {
				next.OnClick(props.OnNextChapter)
			}
		}
	})
}
