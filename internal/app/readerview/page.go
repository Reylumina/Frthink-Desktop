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

// LayoutSource resolves the reader's current prose typography and measure.
type LayoutSource interface {
	BodyTypography() Typography
	TextWidth() float32
}

// ContentSource exposes the reader's visible paragraphs, search matches and bookmarks.
type ContentSource interface {
	ParagraphCount() int
	ParagraphAt(int) (models.Paragraph, bool)
	ParagraphUTF16(int) int
	TranslatedParagraphs() []models.Paragraph
	ReaderChapterAt(int) *models.Chapter
	MatchCount() int
	MatchPosition() int
	MatchAt(int) int
	HasBookmark() bool
	Bookmarks() []models.ReaderBookmark
}

// NavigationActions handles reader navigation and chapter movement.
type NavigationActions interface {
	Translate()
	Back()
	Edit()
	ToggleChapters()
	SelectSource(bool)
	GoTranslate()
	PreviousChapter()
	NextChapter()
	SelectChapter(models.Chapter)
	JumpContinuationAnchor()
}

// SearchActions handles reader search queries and match movement.
type SearchActions interface {
	SearchQueryChange(string)
	PreviousMatch()
	NextMatch()
}

// ReadingActions handles reader list lifecycle and paragraph stepping.
type ReadingActions interface {
	ListReady(*ui.ListElement[int, int])
	JumpConsumed()
	PreviousParagraph()
	NextParagraph()
}

// BookmarkActions handles bookmark and export actions.
type BookmarkActions interface {
	SetBookmark()
	JumpBookmark()
	JumpBookmarkItem(models.ReaderBookmark)
	DeleteBookmarkItem(models.ReaderBookmark)
	ClearBookmark()
	ExportBody()
}

// DisplayActions handles reader and translation display preferences.
type DisplayActions interface {
	SelectReaderFont(models.ReaderFontChoice)
	DisplayTypography(size, lineHeight, gap float64)
	DarkPageChange(bool)
	TranslationTypesetChange(bool)
	TranslationChineseQuotesChange(bool)
}

// Props describes everything the reading surface needs from its owner.
type Props struct {
	Title          string
	Meta           string
	UIFont         *ui.Signal[string]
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

	HasContinuationAnchor bool

	PendingJumpRow int

	Layout     LayoutSource
	Content    ContentSource
	Navigation NavigationActions
	Search     SearchActions
	Reading    ReadingActions
	Bookmarks  BookmarkActions
	Display    DisplayActions
}

// Render draws the reading desk.
func Render(props Props) {
	root := ui.Column().Style(kit.FillAreaStyle).TabStop(false).FocusRing(false).AutoFocus(ui.FocusOptions{NoRing: true})
	root.OnShortcut(0, ui.KeyBracketLeft, func() {
		props.Navigation.PreviousChapter()
	})
	root.OnShortcut(0, ui.KeyBracketRight, func() {
		props.Navigation.NextChapter()
	})
	root.OnShortcut(ui.Cmd, ui.KeyF, func() {
		toggleSearch(props)
	})
	root.OnShortcut(0, ui.KeyEscape, func() {
		if closePopovers(props) {
			return
		}
		props.Navigation.Back()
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
					props.Navigation.ToggleChapters()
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
			kit.QuietButton("翻译").OnClick(props.Navigation.Translate)
			kit.QuietButton("编辑本章").Tooltip("在此编辑当前章节").OnClick(props.Navigation.Edit)
			kit.QuietButton("返回创作").OnClick(props.Navigation.Back)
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
				props.Navigation.SelectSource(item.translated)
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
			if len(props.Content.TranslatedParagraphs()) > 0 {
				paragraphNavButtons(props)
			}
			return
		}
		readingProgress(props, c)
		if props.HasContinuationAnchor {
			kit.QuietButton("跳到续写锚点").OnClick(props.Navigation.JumpContinuationAnchor)
		}
		if props.Content.ParagraphCount() > 0 {
			paragraphNavButtons(props)
		}
		if len(props.Chapters) > 0 {
			chapterNavButtons(props)
		}
	})
}

func readingProgress(props Props, c *ui.Context) {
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
}

func paragraphNavButtons(props Props) {
	kit.QuietButton("上一段").OnClick(props.Reading.PreviousParagraph)
	kit.QuietButton("下一段").OnClick(props.Reading.NextParagraph)
}

func chapterNavButtons(props Props) {
	prev := kit.QuietButton("上一章").Disabled(!props.CanPreviousChapter)
	if props.CanPreviousChapter {
		prev.OnClick(props.Navigation.PreviousChapter)
	}
	next := kit.QuietButton("下一章").Disabled(!props.CanNextChapter)
	if props.CanNextChapter {
		next.OnClick(props.Navigation.NextChapter)
	}
}
