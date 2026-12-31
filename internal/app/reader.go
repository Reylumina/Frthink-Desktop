package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/readerview"
	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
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
	r := s.reader
	r.SyncReader(a)
	a.applyPendingReaderOffset(s)
	ui.Dynamic(func() {
		r.readerChromeSignal().Get()
		props := a.readerProps(s, id)
		if r.ReaderDarkPage {
			sheet := ui.Themed(func() *ui.Theme {
				return a.ensureReaderDarkTheme(c.Theme())
			}).Style(kit.FillAreaStyle, style.Background(design.ReaderDarkPaper))
			if !a.railHidden.Peek() && !isNarrow() {
				sheet.Style(style.Radius(RadiusSheet), style.Overflow(style.Clip))
			}
			sheet.Children(func() { readerview.Render(props) })
			return
		}
		readerview.Render(props)
	})
}

func (a *App) applyPendingReaderOffset(s *Session) {
	r := s.reader
	state := findStateFor(s)
	target := state.pendingReaderOffset
	if target < 0 {
		return
	}
	if readerListStartsAtOffset(r, target) {
		state.pendingReaderOffset = -1
		r.readerJumpPending = false
		return
	}
	s.Payload.ReaderOffset = target
	if index := r.readerIndexForOffset(target); index >= 0 {
		r.readerJumpRow = index + 1
		r.readerJumpPending = true
		r.scrollReaderTo(index, style.Start)
	}
}

func readerListStartsAtOffset(r *sessionReader, offset int) bool {
	if r.ReaderList == nil || !r.ReaderList.Valid() || !r.ReaderPrepared {
		return false
	}
	first, _ := r.ReaderList.Visible()
	return first >= 0 && first < r.readerParagraphCount() &&
		r.readerParagraphUTF16(first) == offset
}

func (a *App) readerProps(s *Session, id string) readerview.Props {
	r := s.reader
	top := r.readerTopOffset()
	narrow := isNarrow() || a.pageWidth() < 760
	toolbarNarrow := isNarrow()
	meta := ""
	if !toolbarNarrow {
		meta = a.readerMetaLine(s, top)
	}
	chapter := r.ReaderChapterAt(top)
	chapterLabel := s.Project.Title
	chapterID := ""
	chapterIndex := -1
	if chapter != nil {
		if chapter.Title != "" {
			chapterLabel = chapter.Title
		}
		chapterID = chapter.ID
		for i := range s.Payload.Chapters {
			if s.Payload.Chapters[i].ID == chapterID {
				chapterIndex = i
				break
			}
		}
	}
	canPrevChapter := len(s.Payload.Chapters) > 0 && chapterIndex > 0
	canNextChapter := len(s.Payload.Chapters) > 0 && chapterIndex < len(s.Payload.Chapters)-1
	transOpts := loadTranslationTypographyOpts(s.translator)
	return readerview.Props{
		Title:                    s.Project.Title,
		Meta:                     meta,
		UIFont:                   a.uiFontFamily(),
		Narrow:                   narrow,
		ShowTOCButton:            toolbarNarrow,
		InlineChapters:           isNarrow() && r.ReaderShowChapters,
		Chapters:                 s.Payload.Chapters,
		CurrentChapterID:         chapterID,
		ChapterLabel:             chapterLabel,
		CanPreviousChapter:       canPrevChapter,
		CanNextChapter:           canNextChapter,
		Progress:                 r.ReaderProgress(top),
		WordCount:                s.WordCount,
		TranslationMode:          r.ReaderTranslationMode,
		TranslationTypeset:       transOpts.BodyTypeset,
		TranslationChineseQuotes: transOpts.BodyChineseQuotes,
		ReaderShowChapters:       r.ReaderShowChapters,
		DarkPage:                 r.ReaderDarkPage,
		ReaderBandWidth:          a.readerBandWidth(narrow),
		BodyRev:                  r.readerBodySignal(),
		FontRev:                  r.readerFontSignal(),
		Query:                    r.readerQuerySignal(),
		SearchOpen:               r.readerShowSearchSignal(),
		DisplayOpen:              r.readerShowDisplaySignal(),
		MoreOpen:                 r.readerShowMoreSignal(),
		Typography:               a.bodyTypography,
		TextWidth:                func() float32 { return a.readerTextWidth(narrow) },
		ParagraphCount:           r.readerParagraphCount,
		ParagraphAt:              r.readerParagraphAt,
		ParagraphUTF16:           r.readerParagraphUTF16,
		TranslatedParagraphs:     r.TranslatedParagraphs,
		ChapterAt:                r.ReaderChapterAt,
		MatchCount:               func() int { return len(r.ReaderMatches) },
		MatchPosition:            func() int { return r.ReaderMatch },
		MatchAt: func(index int) int {
			if index < 0 || index >= len(r.ReaderMatches) {
				return -1
			}
			return r.ReaderMatches[index]
		},
		HasBookmark: func() bool {
			if r.ReaderTranslationMode {
				return r.hasTranslationBookmark()
			}
			return r.hasReaderBookmarks()
		},
		Bookmarks: func() []models.ReaderBookmark {
			if r.ReaderTranslationMode {
				return r.translationBookmarks()
			}
			return r.readerBookmarks()
		},
		HasContinuationAnchor: s.Payload.ContinuationAnchor != nil,
		PendingJumpRow:        r.readerJumpRow,
		OnListReady: func(list *ui.ListElement[int, int]) {
			r.ReaderList = list
			a.scrollReaderToPendingOffset(s, list)
		},
		OnJumpConsumed: func() { r.readerJumpRow = 0 },
		OnTranslate: func() {
			a.leaveReader(s, id, r.readerTopOffset(), routeTranslate(id))
		},
		OnBack: func() {
			a.leaveReader(s, id, r.readerTopOffset(), routeWrite(id))
		},
		OnEdit: func() {
			a.editReaderChapter(s, id)
		},
		OnToggleChapters: func() {
			r.ReaderShowChapters = !r.ReaderShowChapters
			r.bumpChrome(a)
		},
		OnSelectSource: func(translation bool) {
			if r.ReaderTranslationMode == translation {
				return
			}
			r.ReaderTranslationMode = translation
			r.ReaderMatches = nil
			r.ReaderMatch = 0
			r.readerJumpRow = 0
			if strings.TrimSpace(r.readerQuerySignal().Peek()) != "" {
				r.SearchReader(a)
			}
			r.bumpChrome(a)
		},
		OnSearchQueryChange: func(query string) {
			r.readerQuerySignal().Set(query)
			r.SearchReader(a)
			r.bumpReaderBody()
		},
		OnPreviousMatch: func() { r.NextReaderMatch(-1) },
		OnNextMatch:     func() { r.NextReaderMatch(1) },
		OnPreviousParagraph: func() {
			r.StepReaderParagraph(-1)
			r.bumpChrome(a)
		},
		OnNextParagraph: func() {
			r.StepReaderParagraph(1)
			r.bumpChrome(a)
		},
		OnJumpContinuationAnchor: func() {
			if s.Payload.ContinuationAnchor == nil {
				return
			}
			r.JumpReaderToOffset(*s.Payload.ContinuationAnchor)
			r.bumpChrome(a)
		},
		OnPreviousChapter: func() {
			r.StepReaderChapter(-1, r.readerTopOffset())
			r.bumpChrome(a)
		},
		OnNextChapter: func() {
			r.StepReaderChapter(1, r.readerTopOffset())
			r.bumpChrome(a)
		},
		OnSelectChapter: func(chapter models.Chapter) {
			r.JumpReaderChapter(chapter)
			r.bumpChrome(a)
		},
		OnSetBookmark: func() {
			if r.ReaderTranslationMode {
				r.setTranslationBookmark(a)
				return
			}
			r.SetReaderBookmark(a)
		},
		OnJumpBookmark: func() {
			if r.ReaderTranslationMode {
				r.jumpTranslationBookmark()
				return
			}
			r.JumpReaderBookmark()
		},
		OnJumpBookmarkItem: func(bm models.ReaderBookmark) {
			if r.ReaderTranslationMode {
				r.jumpTranslationBookmark()
				return
			}
			r.JumpReaderBookmarkByID(bm.ID)
		},
		OnDeleteBookmarkItem: func(bm models.ReaderBookmark) {
			if r.ReaderTranslationMode {
				r.clearTranslationBookmark(a)
				return
			}
			r.DeleteReaderBookmark(a, bm.ID)
		},
		OnClearBookmark: func() {
			if r.ReaderTranslationMode {
				r.clearTranslationBookmark(a)
				return
			}
			r.ClearReaderBookmark(a)
		},
		OnExportBody:  func() { a.exportProjectBody(s.Project) },
		OnGoTranslate: func() { a.pushPage(routeTranslate(s.Project.ID)) },
		OnTranslationTypesetChange: func(enabled bool) {
			next := loadTranslationTypographyOpts(s.translator)
			next.BodyTypeset = enabled
			setTranslationTypographyOpts(a, s, next)
		},
		OnTranslationChineseQuotesChange: func(enabled bool) {
			next := loadTranslationTypographyOpts(s.translator)
			next.BodyChineseQuotes = enabled
			setTranslationTypographyOpts(a, s, next)
		},
		OnSelectReaderFont: func(choice models.ReaderFontChoice) {
			a.settings.ReaderFont = choice
			a.scheduleSettingsSave()
			r.bumpReaderBody()
			r.bumpReaderFont()
		},
		OnDisplayTypography: func(size, lineHeight, gap float64) {
			a.settings.ReaderDisplayFontSize = size
			a.settings.ReaderDisplayLineHeight = lineHeight
			a.settings.ReaderDisplayParagraphGap = gap
			a.scheduleSettingsSave()
			r.bumpReaderBody()
		},
		OnDarkPageChange: func(enabled bool) {
			r.ReaderDarkPage = enabled
			r.bumpChrome(a)
		},
	}
}

func (a *App) scrollReaderToPendingOffset(s *Session, list *ui.ListElement[int, int]) {
	r := s.reader
	state := findStateFor(s)
	target := state.pendingReaderOffset
	if target < 0 {
		return
	}
	index := r.readerIndexForOffset(target)
	if index < 0 {
		return
	}
	list.ScrollTo(index, style.Start)
	// A virtualized list may settle its row metrics one frame later, so
	// reapply the jump before clearing the pending target.
	ui.AfterFrame(func() {
		if state.pendingReaderOffset != target || !list.Valid() {
			return
		}
		list.ScrollTo(index, style.Start)
		ui.AfterFrame(func() {
			if state.pendingReaderOffset == target && list.Valid() {
				state.pendingReaderOffset = -1
				r.readerJumpPending = false
			}
		})
	})
}

func (a *App) leaveReader(s *Session, id string, top int, route string) {
	findStateFor(s).pendingReaderOffset = -1
	s.Payload.ReaderOffset = top
	s.SaveNow(a)
	if route == routeWrite(id) {
		a.goBack(route)
		return
	}
	a.pushPage(route)
}

func (a *App) editReaderChapter(s *Session, id string) {
	findStateFor(s).pendingReaderOffset = -1
	top := s.reader.readerTopOffset()
	s.Payload.ReaderOffset = top
	target := top
	if chapter := s.reader.ReaderChapterAt(top); chapter != nil {
		target = chapter.Location
	}
	s.SaveNow(a)
	s.navigateManuscriptToLocation(a, target)
	a.pushPage(routeManuscript(id))
}

func (a *App) readerMetaLine(s *Session, top int) string {
	meta := make([]string, 0, 2)
	if chapter := s.reader.ReaderChapterAt(top); chapter != nil {
		meta = append(meta, chapter.Title)
	}
	meta = append(meta, textutil.FormatCount(s.WordCount)+" 字")
	return strings.Join(meta, "  ")
}

func (a *App) ensureReaderDarkTheme(t *ui.Theme) *ui.Theme {
	key := readerDarkThemeKey{dark: t.Dark, themeName: a.settings.ThemeName, uiFont: a.settings.UIFont}
	if a.themes.cachedReaderDarkTheme != nil && a.themes.cachedReaderDarkKey == key {
		return a.themes.cachedReaderDarkTheme
	}
	a.themes.cachedReaderDarkKey = key
	a.themes.cachedReaderDarkTheme = readerview.DarkTheme(t)
	return a.themes.cachedReaderDarkTheme
}

func (a *App) readerTextWidth(narrow bool) float32 {
	return readerview.TextWidth(a.pageWidth(), narrow, a.bodyTypography().FontSize)
}

func (a *App) readerBandWidth(narrow bool) float32 {
	return readerview.BandWidth(a.pageWidth(), narrow, a.bodyTypography().FontSize)
}
