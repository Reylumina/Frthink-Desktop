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

// readerController owns the reading page: route entry, props assembly, and
// reader-specific theme caching.
type readerController struct {
	app *appRuntime
}

func newReaderController(app *appRuntime) *readerController {
	return &readerController{app: app}
}

// page is the calm, distraction-free reading surface: a 44 DIP workbench
// top bar, optional chapter drawer, search and display popovers, and a minimal
// running footer over the selected paper tone.
func (rc *readerController) page(id string) {
	c := ui.Current()
	s := rc.app.Session()
	if s == nil || s.Project.ID != id {
		ui.Column().Style(kit.CenterFillStyle).Children(func() {
			ui.Text("正在打开正文…").Style(
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	r := s.reader
	r.SyncReader()
	applyPendingReaderOffset(s)
	ui.Dynamic(func() {
		r.readerChromeSignal().Get()
		props := rc.props(s)
		if r.ReaderDarkPage {
			sheet := ui.Themed(func() *ui.Theme {
				return rc.darkTheme(c.Theme())
			}).Style(kit.FillAreaStyle, style.Background(design.ReaderDarkPaper))
			if !rc.app.railHidden.Peek() && !isNarrow() {
				sheet.Style(style.Radius(RadiusSheet), style.Overflow(style.Clip))
			}
			sheet.Children(func() { readerview.Render(props) })
			return
		}
		readerview.Render(props)
	})
}

func applyPendingReaderOffset(s *Session) {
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
	return first >= 0 && first < r.ParagraphCount() &&
		r.ParagraphUTF16(first) == offset
}

func (rc *readerController) props(s *Session) readerview.Props {
	r := s.reader
	top := r.readerTopOffset()
	narrow := isNarrow() || rc.app.pageWidth() < 760
	toolbarNarrow := isNarrow()
	meta := ""
	if !toolbarNarrow {
		meta = readerMetaLine(s, top)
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
		UIFont:                   rc.app.uiFontSignal(),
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
		ReaderBandWidth:          readerview.BandWidth(rc.app.pageWidth(), narrow, rc.app.BodyTypography().FontSize),
		BodyRev:                  r.readerBodySignal(),
		FontRev:                  r.readerFontSignal(),
		Query:                    r.readerQuerySignal(),
		SearchOpen:               r.readerShowSearchSignal(),
		DisplayOpen:              r.readerShowDisplaySignal(),
		MoreOpen:                 r.readerShowMoreSignal(),
		HasContinuationAnchor:    s.Payload.ContinuationAnchor != nil,
		PendingJumpRow:           r.readerJumpRow,
		Layout:                   rc.app,
		Content:                  r,
		Navigation:               r,
		Search:                   r,
		Reading:                  r,
		Bookmarks:                r,
		Display:                  r,
	}
}

func (r *sessionReader) ListReady(list *ui.ListElement[int, int]) {
	r.ReaderList = list
	r.scrollToPendingOffset(list)
}

func (r *sessionReader) JumpConsumed() {
	r.readerJumpRow = 0
}

func (r *sessionReader) MatchCount() int {
	return len(r.ReaderMatches)
}

func (r *sessionReader) MatchPosition() int {
	return r.ReaderMatch
}

func (r *sessionReader) MatchAt(index int) int {
	if index < 0 || index >= len(r.ReaderMatches) {
		return -1
	}
	return r.ReaderMatches[index]
}

func (r *sessionReader) HasBookmark() bool {
	if r.ReaderTranslationMode {
		return r.hasTranslationBookmark()
	}
	return r.hasReaderBookmarks()
}

func (r *sessionReader) Bookmarks() []models.ReaderBookmark {
	if r.ReaderTranslationMode {
		return r.translationBookmarks()
	}
	return r.readerBookmarks()
}

func (r *sessionReader) Translate() {
	r.leave(routeTranslate(r.session.Project.ID))
}

func (r *sessionReader) Back() {
	r.leave(routeWrite(r.session.Project.ID))
}

func (r *sessionReader) Edit() {
	findStateFor(r.session).pendingReaderOffset = -1
	top := r.readerTopOffset()
	r.session.Payload.ReaderOffset = top
	target := top
	if chapter := r.ReaderChapterAt(top); chapter != nil {
		target = chapter.Location
	}
	r.session.SaveNow(r.host)
	r.session.navigateManuscriptToLocation(r.host, target)
	r.host.pushPage(routeManuscript(r.session.Project.ID))
}

func (r *sessionReader) ToggleChapters() {
	r.ReaderShowChapters = !r.ReaderShowChapters
	r.bumpChrome()
}

func (r *sessionReader) SelectSource(translation bool) {
	if r.ReaderTranslationMode == translation {
		return
	}
	r.ReaderTranslationMode = translation
	r.ReaderMatches = nil
	r.ReaderMatch = 0
	r.readerJumpRow = 0
	if strings.TrimSpace(r.readerQuerySignal().Peek()) != "" {
		r.SearchReader()
	}
	r.bumpChrome()
}

func (r *sessionReader) SearchQueryChange(query string) {
	r.readerQuerySignal().Set(query)
	r.SearchReader()
	r.bumpReaderBody()
}

func (r *sessionReader) PreviousMatch() {
	r.NextReaderMatch(-1)
}

func (r *sessionReader) NextMatch() {
	r.NextReaderMatch(1)
}

func (r *sessionReader) PreviousParagraph() {
	r.StepReaderParagraph(-1)
	r.bumpChrome()
}

func (r *sessionReader) NextParagraph() {
	r.StepReaderParagraph(1)
	r.bumpChrome()
}

func (r *sessionReader) JumpContinuationAnchor() {
	if r.session.Payload.ContinuationAnchor == nil {
		return
	}
	r.JumpReaderToOffset(*r.session.Payload.ContinuationAnchor)
	r.bumpChrome()
}

func (r *sessionReader) PreviousChapter() {
	r.StepReaderChapter(-1, r.readerTopOffset())
	r.bumpChrome()
}

func (r *sessionReader) NextChapter() {
	r.StepReaderChapter(1, r.readerTopOffset())
	r.bumpChrome()
}

func (r *sessionReader) SelectChapter(chapter models.Chapter) {
	r.JumpReaderChapter(chapter)
	r.bumpChrome()
}

func (r *sessionReader) SetBookmark() {
	if r.ReaderTranslationMode {
		r.setTranslationBookmark()
		return
	}
	r.SetReaderBookmark()
}

func (r *sessionReader) JumpBookmark() {
	if r.ReaderTranslationMode {
		r.jumpTranslationBookmark()
		return
	}
	r.JumpReaderBookmark()
}

func (r *sessionReader) JumpBookmarkItem(bookmark models.ReaderBookmark) {
	if r.ReaderTranslationMode {
		r.jumpTranslationBookmark()
		return
	}
	r.JumpReaderBookmarkByID(bookmark.ID)
}

func (r *sessionReader) DeleteBookmarkItem(bookmark models.ReaderBookmark) {
	if r.ReaderTranslationMode {
		r.clearTranslationBookmark()
		return
	}
	r.DeleteReaderBookmark(bookmark.ID)
}

func (r *sessionReader) ClearBookmark() {
	if r.ReaderTranslationMode {
		r.clearTranslationBookmark()
		return
	}
	r.ClearReaderBookmark()
}

func (r *sessionReader) ExportBody() {
	r.host.exportProjectBody(r.session.Project)
}

func (r *sessionReader) GoTranslate() {
	r.host.pushPage(routeTranslate(r.session.Project.ID))
}

func (r *sessionReader) TranslationTypesetChange(enabled bool) {
	next := loadTranslationTypographyOpts(r.session.translator)
	next.BodyTypeset = enabled
	r.setTranslationTypographyOpts(next)
}

func (r *sessionReader) TranslationChineseQuotesChange(enabled bool) {
	next := loadTranslationTypographyOpts(r.session.translator)
	next.BodyChineseQuotes = enabled
	r.setTranslationTypographyOpts(next)
}

func (r *sessionReader) SelectReaderFont(choice models.ReaderFontChoice) {
	r.host.setReaderFont(choice)
	r.host.scheduleSettingsSave()
	r.bumpReaderBody()
	r.bumpReaderFont()
}

func (r *sessionReader) DisplayTypography(size, lineHeight, gap float64) {
	r.host.setReaderDisplayTypography(size, lineHeight, gap)
	r.host.scheduleSettingsSave()
	r.bumpReaderBody()
}

func (r *sessionReader) DarkPageChange(enabled bool) {
	r.ReaderDarkPage = enabled
	r.bumpChrome()
}

func (r *sessionReader) scrollToPendingOffset(list *ui.ListElement[int, int]) {
	state := findStateFor(r.session)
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

func (r *sessionReader) leave(route string) {
	findStateFor(r.session).pendingReaderOffset = -1
	r.session.Payload.ReaderOffset = r.readerTopOffset()
	r.session.SaveNow(r.host)
	if route == routeWrite(r.session.Project.ID) {
		r.host.goBack(route)
		return
	}
	r.host.pushPage(route)
}

func readerMetaLine(s *Session, top int) string {
	meta := make([]string, 0, 2)
	if chapter := s.reader.ReaderChapterAt(top); chapter != nil {
		meta = append(meta, chapter.Title)
	}
	meta = append(meta, textutil.FormatCount(s.WordCount)+" 字")
	return strings.Join(meta, "  ")
}

func (rc *readerController) darkTheme(t *ui.Theme) *ui.Theme {
	key := readerDarkThemeKey{dark: t.Dark, themeName: rc.app.settings.ThemeName, uiFont: rc.app.settings.UIFont}
	if rc.app.themes.cachedReaderDarkTheme != nil && rc.app.themes.cachedReaderDarkKey == key {
		return rc.app.themes.cachedReaderDarkTheme
	}
	rc.app.themes.cachedReaderDarkKey = key
	rc.app.themes.cachedReaderDarkTheme = readerview.DarkTheme(t)
	return rc.app.themes.cachedReaderDarkTheme
}
