package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/readerview"
	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// readerPage is the calm, distraction-free reading surface: a 44 DIP workbench
// top bar, optional chapter drawer, search and display popovers, and a minimal
// running footer over the selected paper tone.
func (a *App) readerPage(id string) {
	c := ui.Current()
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column().Style(kit.CenterFillStyle).Children(func() {
			ui.Text("正在打开正文…").Style(
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	s.SyncReader(a)
	props := a.readerPageProps(s, id)
	if s.ReaderDarkPage {
		sheet := ui.Themed(func() *ui.Theme {
			return a.readerDarkTheme(c.Theme())
		}).Style(kit.FillAreaStyle, style.Background(design.ReaderDarkPaper))
		if !a.railHidden.Peek() && !isNarrow() {
			sheet.Style(style.Radius(RadiusSheet), style.Overflow(style.Clip))
		}
		sheet.Children(func() { readerview.Render(props) })
		return
	}
	readerview.Render(props)
}

func (a *App) readerPageProps(s *Session, id string) readerview.Props {
	top := s.readerTopOffset()
	narrow := isNarrow() || a.pageWidth() < 760
	toolbarNarrow := isNarrow()
	meta := ""
	if !toolbarNarrow {
		meta = a.readerMetaLine(s, top)
	}
	chapter := s.ReaderChapterAt(top)
	chapterLabel := s.Project.Title
	chapterID := ""
	if chapter != nil {
		if chapter.Title != "" {
			chapterLabel = chapter.Title
		}
		chapterID = chapter.ID
	}
	return readerview.Props{
		Title:                s.Project.Title,
		Meta:                 meta,
		UIFont:               a.uiFontFamily(),
		Narrow:               narrow,
		ShowTOCButton:        toolbarNarrow,
		InlineChapters:       isNarrow() && s.ReaderShowChapters,
		Chapters:             s.Payload.Chapters,
		CurrentChapterID:     chapterID,
		ChapterLabel:         chapterLabel,
		ProgressPercent:      s.ReaderProgressPercent(top),
		WordCount:            s.WordCount,
		TranslationMode:      s.ReaderTranslationMode,
		ReaderShowChapters:   s.ReaderShowChapters,
		DarkPage:             s.ReaderDarkPage,
		ReaderBandWidth:      a.readerBandWidth(narrow),
		BodyRev:              s.readerBodySignal(),
		FontRev:              s.readerFontSignal(),
		Query:                s.readerQuerySignal(),
		SearchOpen:           s.readerShowSearchSignal(),
		DisplayOpen:          s.readerShowDisplaySignal(),
		MoreOpen:             s.readerShowMoreSignal(),
		Typography:           a.readerTypography,
		TextWidth:            func() float32 { return a.readerTextWidth(narrow) },
		ParagraphCount:       s.readerParagraphCount,
		ParagraphAt:          s.readerParagraphAt,
		ParagraphUTF16:       s.readerParagraphUTF16,
		TranslatedParagraphs: s.TranslatedParagraphs,
		ChapterAt:            s.ReaderChapterAt,
		MatchCount:           func() int { return len(s.ReaderMatches) },
		MatchPosition:        func() int { return s.ReaderMatch },
		MatchAt: func(index int) int {
			if index < 0 || index >= len(s.ReaderMatches) {
				return -1
			}
			return s.ReaderMatches[index]
		},
		HasBookmark:    func() bool { return s.Payload.ReaderBookmarkOffset > 0 },
		PendingJumpRow: s.readerJumpRow,
		OnListReady:    func(list *ui.ListElement[int, int]) { s.ReaderList = list },
		OnJumpConsumed: func() { s.readerJumpRow = 0 },
		OnTranslate:    func() { a.leaveReader(s, id, top, routeTranslate(id)) },
		OnBack:         func() { a.leaveReader(s, id, top, routeWrite(id)) },
		OnToggleChapters: func() {
			s.ReaderShowChapters = !s.ReaderShowChapters
			a.Invalidate()
		},
		OnSelectSource: func(translation bool) {
			if s.ReaderTranslationMode == translation {
				return
			}
			s.ReaderTranslationMode = translation
			a.Invalidate()
		},
		OnSearchQueryChange: func(query string) {
			s.readerQuerySignal().Set(query)
			s.SearchReader(a)
			s.bumpReaderBody()
		},
		OnPreviousMatch: func() { s.NextReaderMatch(-1) },
		OnNextMatch:     func() { s.NextReaderMatch(1) },
		OnPreviousChapter: func() {
			s.StepReaderChapter(-1, top)
			a.Invalidate()
		},
		OnNextChapter: func() {
			s.StepReaderChapter(1, top)
			a.Invalidate()
		},
		OnSelectChapter: func(chapter models.Chapter) {
			s.JumpReaderChapter(chapter)
			a.Invalidate()
		},
		OnSetBookmark:   func() { s.SetReaderBookmark(a) },
		OnJumpBookmark:  func() { s.JumpReaderBookmark() },
		OnClearBookmark: func() { s.ClearReaderBookmark(a) },
		OnExportBody:    func() { a.exportProjectBody(s.Project) },
		OnGoTranslate:   func() { a.pushPage(routeTranslate(s.Project.ID)) },
		OnSelectReaderFont: func(choice models.ReaderFontChoice) {
			a.settings.ReaderFont = choice
			a.scheduleSettingsSave()
			s.bumpReaderBody()
			s.bumpReaderFont()
		},
		OnDisplayTypography: func(size, lineHeight, gap float64) {
			a.settings.ReaderDisplayFontSize = size
			a.settings.ReaderDisplayLineHeight = lineHeight
			a.settings.ReaderDisplayParagraphGap = gap
			a.scheduleSettingsSave()
			s.bumpReaderBody()
		},
		OnDarkPageChange: func(enabled bool) {
			s.ReaderDarkPage = enabled
			a.Invalidate()
		},
	}
}

func (a *App) leaveReader(s *Session, id string, top int, route string) {
	s.Payload.ReaderOffset = top
	s.SaveNow(a)
	if route == routeWrite(id) {
		a.goBack(route)
		return
	}
	a.pushPage(route)
}

func (a *App) readerTypography() readerview.Typography {
	return readerview.Typography{
		Font:         a.settings.ReaderFont,
		FontFamily:   a.readerFontFamily(),
		FontSize:     a.settings.EffectiveReaderFontSize(),
		LineHeight:   a.settings.EffectiveReaderLineHeight(),
		ParagraphGap: a.settings.EffectiveReaderParagraphGap(),
	}
}

func (a *App) readerMetaLine(s *Session, top int) string {
	meta := make([]string, 0, 2)
	if chapter := s.ReaderChapterAt(top); chapter != nil {
		meta = append(meta, chapter.Title)
	}
	meta = append(meta, formatCount(s.WordCount)+" 字")
	return strings.Join(meta, " · ")
}

func (a *App) readerDarkTheme(t *ui.Theme) *ui.Theme {
	key := readerDarkThemeKey{dark: t.Dark, themeName: a.settings.ThemeName, uiFont: a.settings.UIFont}
	if a.cachedReaderDarkTheme != nil && a.cachedReaderDarkKey == key {
		return a.cachedReaderDarkTheme
	}
	a.cachedReaderDarkKey = key
	a.cachedReaderDarkTheme = readerview.DarkTheme(t)
	return a.cachedReaderDarkTheme
}

func (a *App) readerTextWidth(narrow bool) float32 {
	return readerview.TextWidth(a.pageWidth(), narrow, a.settings.EffectiveReaderFontSize())
}

func (a *App) readerBandWidth(narrow bool) float32 {
	return readerview.BandWidth(a.pageWidth(), narrow, a.settings.EffectiveReaderFontSize())
}

func (a *App) readerInk() style.Color {
	return readerview.Ink(ui.Current().Theme())
}

func readerDarkTheme(t *ui.Theme) *ui.Theme {
	return readerview.DarkTheme(t)
}

func readerIndent(text string) string {
	return readerview.Indent(text)
}
