package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/egoist/mygo/style"

	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
	"frthink/internal/textutil"
)

type readerPrefixIndex struct {
	refs       []workspace.ReaderParagraphRef
	pageStarts []int
	endsNL     bool
}

type lineSpanScanner struct {
	refs          []workspace.ReaderParagraphRef
	pageStarts    []int
	pageStart     int
	lineStart     int
	lineStartPage int
	lineEndPage   int
	hasContent    bool
	endsNL        bool
}

func newLineSpanScanner(pageCount int) *lineSpanScanner {
	return &lineSpanScanner{
		refs:       make([]workspace.ReaderParagraphRef, 0),
		pageStarts: make([]int, pageCount),
	}
}

// scanReaderPrefix reads the pages before the manuscript window once and records
// only paragraph offsets and page spans. The work touches only the store and
// its captures, so it can run off the UI thread.
func scanReaderPrefix(ws *workspace.Service, projectID string, startPage int) (readerPrefixIndex, error) {
	scanner := newLineSpanScanner(startPage)
	for pageIndex := range startPage {
		page, exists, err := ws.LoadBodyPage(projectID, pageIndex)
		if err != nil {
			return readerPrefixIndex{}, err
		}
		if !exists {
			return readerPrefixIndex{}, fmt.Errorf("正文第 %d 页缺失", pageIndex)
		}
		scanner.feed(pageIndex, page)
	}
	return scanner.finish(), nil
}

func (sc *lineSpanScanner) feed(pageIndex int, page string) {
	sc.pageStarts[pageIndex] = sc.pageStart
	offset := sc.pageStart
	for _, r := range page {
		width := utf16.RuneLen(r)
		if r == '\n' {
			sc.finishLine()
			offset += width
			sc.lineStart = offset
			sc.lineStartPage = pageIndex
			sc.lineEndPage = pageIndex
			continue
		}
		if !unicode.IsSpace(r) {
			sc.markContent(pageIndex)
		}
		offset += width
	}
	sc.pageStart = offset
	sc.endsNL = strings.HasSuffix(page, "\n")
}

func (sc *lineSpanScanner) markContent(pageIndex int) {
	if !sc.hasContent {
		sc.hasContent = true
		if sc.lineStart == sc.pageStart {
			sc.lineStartPage = pageIndex
		}
	}
	sc.lineEndPage = pageIndex
}

func (sc *lineSpanScanner) finishLine() {
	if sc.hasContent {
		sc.refs = append(sc.refs, workspace.ReaderParagraphRef{
			UTF16: sc.lineStart, StartPage: sc.lineStartPage, EndPage: sc.lineEndPage,
		})
	}
	sc.hasContent = false
}

func (sc *lineSpanScanner) finish() readerPrefixIndex {
	sc.finishLine()
	return readerPrefixIndex{refs: sc.refs, pageStarts: sc.pageStarts, endsNL: sc.endsNL}
}

func (r *sessionReader) clearReaderPrefix() {
	r.readerPrefixRefs = nil
	r.readerPrefixPages = nil
	r.readerPrefixEndsNL = false
	r.readerPrefixStartPage = 0
	r.readerPrefixReady = false
	r.clearReaderBoundary()
}

func (r *sessionReader) clearReaderBoundary() {
	r.readerBoundaryMerged = false
	r.readerBoundaryText = nil
	r.readerMergedText = ""
	r.readerMergedValid = false
}

func (r *sessionReader) discardReaderPrefix() {
	r.clearReaderPrefix()
	r.readerPages.Reset()
}

func (r *sessionReader) applyReaderPrefix(index readerPrefixIndex, startPage int) {
	r.readerPrefixRefs = index.refs
	r.readerPrefixPages = index.pageStarts
	r.readerPrefixEndsNL = index.endsNL
	r.readerPrefixStartPage = startPage
	r.readerPrefixReady = true
	r.clearReaderBoundary()
	r.readerPages.Reset()
}

// buildReaderPrefixIndex is the synchronous fallback for headless sessions.
// Windowed sessions use startReaderPrefixLoad instead.
func (r *sessionReader) buildReaderPrefixIndex() error {
	window := r.session.BodyWindow
	if window == nil || window.StartPage <= 0 {
		r.clearReaderPrefix()
		return nil
	}
	if r.readerWS == nil {
		return fmt.Errorf("读取正文分页失败：存储未初始化")
	}
	index, err := scanReaderPrefix(r.readerWS, r.session.Project.ID, window.StartPage)
	if err != nil {
		return err
	}
	r.applyReaderPrefix(index, window.StartPage)
	return nil
}

func (r *sessionReader) startReaderPrefixLoad() {
	window := r.session.BodyWindow
	if window == nil || window.StartPage <= 0 || r.readerWS == nil {
		return
	}
	if r.readerPrefixLoading && r.readerPrefixLoadingFor == window.StartPage {
		return
	}
	startPage := window.StartPage
	projectID := r.session.Project.ID
	ws := r.readerWS
	host := r.host
	r.readerPrefixRun++
	run := r.readerPrefixRun
	r.readerPrefixLoading = true
	r.readerPrefixLoadingFor = startPage
	go func() {
		index, err := scanReaderPrefix(ws, projectID, startPage)
		if host != nil {
			host.runOnUI(func() {
				if run != r.readerPrefixRun || host.Session() != r.session {
					return
				}
				r.finishReaderPrefixLoad(startPage, index, err)
			})
			return
		}
		if run != r.readerPrefixRun {
			return
		}
		r.finishReaderPrefixLoad(startPage, index, err)
	}()
}

func (r *sessionReader) finishReaderPrefixLoad(startPage int, index readerPrefixIndex, loadErr error) {
	r.readerPrefixLoading = false
	r.readerPrefixLoadingFor = 0
	if loadErr != nil {
		if r.host != nil {
			r.host.Toast("正文分页读取失败：" + loadErr.Error())
		}
		r.discardReaderPrefix()
		r.bumpReaderBodyHost()
		return
	}
	r.applyReaderPrefix(index, startPage)
	if r.session.BodyWindow != nil && r.session.BodyWindow.StartPage == startPage && r.ReaderPrepared {
		r.shiftReaderWindowParagraphs()
		r.applyReaderBoundary()
		r.scrollReaderToReaderOffset(r.session.Payload.ReaderOffset)
		r.requestReaderSearch(0)
	}
	r.bumpReaderBodyHost()
}

func (r *sessionReader) bumpReaderBodyHost() {
	if r.host != nil {
		r.host.bumpSignal(r.readerBodySignal())
		return
	}
	r.bumpReaderBody()
}

type readerSearch struct {
	ctx            context.Context
	ws             *workspace.Service
	projectID      string
	refs           []workspace.ReaderParagraphRef
	prefixPages    []int
	window         []models.Paragraph
	boundaryMerged bool
	query          string
}

func searchReaderParagraphs(search readerSearch) []int {
	matches := make([]int, 0, 8)
	n := len(search.refs)
	merged := search.boundaryMerged && n > 0 && len(search.window) > 0
	total := n + len(search.window)
	if merged {
		total--
	}
	pages := workspace.BodyPageCache{}
	pages.Configure(search.ws, search.projectID, workspace.SearchPageCacheEntries)
	for i := range total {
		if i&31 == 0 && search.ctx.Err() != nil {
			return nil
		}
		if searchReaderMatchAt(&search, &pages, i) {
			matches = append(matches, i)
			if len(matches) >= 200 {
				break
			}
		}
	}
	return matches
}

func searchReaderMatchAt(search *readerSearch, pages *workspace.BodyPageCache, index int) bool {
	text, ok := searchReaderText(search, pages, index)
	return ok && strings.Contains(strings.ToLower(text), search.query)
}

func searchReaderText(search *readerSearch, pages *workspace.BodyPageCache, index int) (string, bool) {
	n := len(search.refs)
	if index < n {
		resolved, ok := pages.RefText(search.refs[index], search.prefixPages)
		if !ok {
			return "", false
		}
		if search.boundaryMerged && index == n-1 {
			return resolved + search.window[0].Text, true
		}
		return resolved, true
	}
	winIndex := index - n
	if search.boundaryMerged {
		winIndex++
	}
	if winIndex < 0 || winIndex >= len(search.window) {
		return "", false
	}
	return search.window[winIndex].Text, true
}

func (r *sessionReader) shiftReaderWindowParagraphs() {
	window := r.session.BodyWindow
	if window == nil || window.StartPage <= 0 || !r.readerPrefixReady || r.readerWindowShifted {
		return
	}
	offset := window.StartUTF16
	for i := range r.ReaderParagraphs {
		r.ReaderParagraphs[i].UTF16 += offset
	}
	r.readerWindowShifted = true
}

func (r *sessionReader) applyReaderBoundary() {
	r.readerMergedText = ""
	r.readerMergedValid = false
	window := r.session.BodyWindow
	prefixActive := window != nil && window.StartPage > 0 && r.readerPrefixReady
	r.readerBoundaryMerged = prefixActive && len(r.readerPrefixRefs) > 0 && len(r.ReaderParagraphs) > 0 &&
		!r.readerPrefixEndsNL && !r.readerWindowStartsNL
}

func (r *sessionReader) readerParagraphTextForRef(ref workspace.ReaderParagraphRef) (string, bool) {
	if !r.readerPrefixReady || r.session.BodyWindow == nil ||
		ref.StartPage < 0 || ref.EndPage < ref.StartPage ||
		ref.EndPage >= len(r.readerPrefixPages) {
		return "", false
	}
	if ref.StartPage != ref.EndPage {
		if text, ok := r.readerBoundaryText[ref]; ok {
			return text, true
		}
	}
	text, ok := r.readerPageCache().RefText(ref, r.readerPrefixPages)
	if !ok {
		return "", false
	}
	if ref.StartPage != ref.EndPage {
		if r.readerBoundaryText == nil {
			r.readerBoundaryText = map[workspace.ReaderParagraphRef]string{}
		}
		r.readerBoundaryText[ref] = text
	}
	return text, true
}

func (r *sessionReader) syncReaderPrefix() {
	window := r.session.BodyWindow
	if window == nil || window.StartPage <= 0 {
		r.clearReaderPrefix()
		return
	}
	startPage := window.StartPage
	if r.readerPrefixReady {
		if r.readerPrefixStartPage == startPage {
			return
		}
		r.discardReaderPrefix()
	}
	if r.host != nil && r.host.Window() != nil && r.readerWS != nil {
		r.startReaderPrefixLoad()
		return
	}
	if err := r.buildReaderPrefixIndex(); err != nil {
		if r.host != nil {
			r.host.Toast("正文分页读取失败：" + err.Error())
		}
		r.discardReaderPrefix()
	}
}

func (r *sessionReader) refreshTranslatedMatches() {
	r.ReaderMatches = r.ReaderMatches[:0]
	query := strings.ToLower(strings.TrimSpace(r.readerQuerySignal().Peek()))
	if query == "" {
		r.ReaderMatch = 0
		return
	}
	translated := r.TranslatedParagraphs()
	for i, paragraph := range translated {
		if strings.Contains(strings.ToLower(paragraph.Text), query) {
			r.ReaderMatches = append(r.ReaderMatches, i)
			if len(r.ReaderMatches) >= 200 {
				break
			}
		}
	}
	if r.ReaderMatch >= len(r.ReaderMatches) {
		r.ReaderMatch = 0
	}
}

func (r *sessionReader) stepTranslatedParagraph(delta int) {
	translated := r.TranslatedParagraphs()
	if len(translated) == 0 {
		return
	}
	current := 0
	if r.ReaderList != nil {
		if first, _ := r.ReaderList.Visible(); first >= 0 && first < len(translated) {
			current = first
		}
	}
	next := max(0, min(len(translated)-1, current+delta))
	r.readerJumpRow = next + 1
	r.scrollReaderTo(next, style.Start)
	r.readerJumpPending = true
}

func (r *sessionReader) searchTranslatedNow() {
	r.refreshTranslatedMatches()
	if len(r.ReaderMatches) > 0 {
		r.readerJumpRow = r.ReaderMatches[0] + 1
		r.scrollReaderTo(r.ReaderMatches[0], style.Center)
	}
	r.bumpReaderBody()
}

const (
	legacyTranslationModeTarget     = "body:mode"
	legacyTranslationOptionsTarget  = "body:opts"
	legacyTranslationBookmarkTarget = "body:bookmark"
	legacyTranslationModeSourceHash = "__mode__"
	legacyTranslationOptsSourceHash = "__opts__"
	legacyTranslationBookmarkHash   = "__bookmark__"
)

type translationTypographyOpts struct {
	BodyTypeset       bool `json:"bodyTypeset"`
	BodyChineseQuotes bool `json:"bodyChineseQuotes"`
}

func defaultTranslationTypographyOpts() translationTypographyOpts {
	return translationTypographyOpts{BodyTypeset: true, BodyChineseQuotes: false}
}

func isLegacyTranslationMetaTarget(target string) bool {
	switch target {
	case legacyTranslationModeTarget, legacyTranslationOptionsTarget, legacyTranslationBookmarkTarget:
		return true
	default:
		return false
	}
}

// migrateLegacyTranslationMeta moves reader translation settings out of the
// fake metadata rows and into the project payload, then drops the rows.
func migrateLegacyTranslationMeta(t *sessionTranslator) bool {
	if t == nil || t.session == nil {
		return false
	}
	projectID := t.session.Project.ID
	var meta legacyTranslationMetaState
	for _, seg := range slices.Backward(t.Translations) {
		if seg.Project != projectID {
			continue
		}
		meta.apply(&t.session.Payload, seg)
	}
	cleaned := slices.DeleteFunc(t.Translations, func(seg models.TranslationSegment) bool {
		return seg.Project == projectID && isLegacyTranslationMetaTarget(seg.Target)
	})
	if len(cleaned) == len(t.Translations) {
		return false
	}
	t.Translations = cleaned
	return true
}

type legacyTranslationMetaState struct {
	modeFound     bool
	optsFound     bool
	bookmarkFound bool
}

func (m *legacyTranslationMetaState) apply(payload *models.ProjectPayload, seg models.TranslationSegment) {
	switch seg.Target {
	case legacyTranslationModeTarget:
		m.applyMode(payload, seg)
	case legacyTranslationOptionsTarget:
		m.applyOptions(payload, seg)
	case legacyTranslationBookmarkTarget:
		m.applyBookmark(payload, seg)
	}
}

func (m *legacyTranslationMetaState) applyMode(payload *models.ProjectPayload, seg models.TranslationSegment) {
	if m.modeFound || seg.SourceHash != legacyTranslationModeSourceHash {
		return
	}
	m.modeFound = true
	payload.TranslationManualMode = strings.TrimSpace(seg.Payload) == "manual"
}

func (m *legacyTranslationMetaState) applyOptions(payload *models.ProjectPayload, seg models.TranslationSegment) {
	if m.optsFound || seg.SourceHash != legacyTranslationOptsSourceHash {
		return
	}
	m.optsFound = true
	var opts translationTypographyOpts
	if err := json.Unmarshal([]byte(seg.Payload), &opts); err != nil {
		return
	}
	typeset := opts.BodyTypeset
	payload.TranslationTypeset = &typeset
	payload.TranslationChineseQuotes = opts.BodyChineseQuotes
}

func (m *legacyTranslationMetaState) applyBookmark(payload *models.ProjectPayload, seg models.TranslationSegment) {
	if m.bookmarkFound || seg.SourceHash != legacyTranslationBookmarkHash {
		return
	}
	m.bookmarkFound = true
	if row, err := strconv.Atoi(strings.TrimSpace(seg.Payload)); err == nil && row >= 0 {
		payload.TranslationBookmarkRow = &row
	}
}

func loadTranslationTypographyOpts(t *sessionTranslator) translationTypographyOpts {
	opts := defaultTranslationTypographyOpts()
	if t == nil || t.session == nil {
		return opts
	}
	opts.BodyTypeset = t.session.Payload.EffectiveTranslationTypeset()
	opts.BodyChineseQuotes = t.session.Payload.TranslationChineseQuotes
	return opts
}

func (r *sessionReader) setTranslationTypographyOpts(opts translationTypographyOpts) {
	s := r.session
	if s == nil || s.translator == nil {
		return
	}
	typeset := opts.BodyTypeset
	if s.Payload.TranslationTypeset == nil || *s.Payload.TranslationTypeset != typeset ||
		s.Payload.TranslationChineseQuotes != opts.BodyChineseQuotes {
		s.Payload.TranslationTypeset = &typeset
		s.Payload.TranslationChineseQuotes = opts.BodyChineseQuotes
		if r.host != nil {
			s.scheduleSave(r.host)
		}
	}
	r.bumpReaderBody()
	r.bumpChrome()
}

func (r *sessionReader) translationBookmarkRow() (int, bool) {
	if r == nil || r.session == nil {
		return 0, false
	}
	row := r.session.Payload.TranslationBookmarkRow
	if row == nil || *row < 0 {
		return 0, false
	}
	return *row, true
}

func (r *sessionReader) hasTranslationBookmark() bool {
	_, ok := r.translationBookmarkRow()
	return ok
}

func (r *sessionReader) translationBookmarks() []models.ReaderBookmark {
	row, ok := r.translationBookmarkRow()
	if !ok {
		return nil
	}
	label := fmt.Sprintf("译文第 %d 段", row+1)
	if translated := r.TranslatedParagraphs(); row >= 0 && row < len(translated) {
		if text := strings.TrimSpace(translated[row].Text); text != "" {
			label = textutil.TruncateRunes(text, 18)
		}
	}
	return []models.ReaderBookmark{{
		ID:     "translation-bookmark",
		Offset: row,
		Label:  label,
	}}
}

func (r *sessionReader) setTranslationBookmark() {
	row := 0
	if r.ReaderList != nil {
		if first, _ := r.ReaderList.Visible(); first >= 0 {
			row = first
		}
	}
	r.session.Payload.TranslationBookmarkRow = &row
	if r.host != nil {
		r.session.scheduleSave(r.host)
		if r.host.Window() != nil {
			r.host.Toast("已记录译文书签")
		}
	}
	r.bumpReaderBody()
}

func (r *sessionReader) jumpTranslationBookmark() {
	row, ok := r.translationBookmarkRow()
	if !ok {
		return
	}
	translated := r.TranslatedParagraphs()
	if len(translated) == 0 {
		return
	}
	if row >= len(translated) {
		row = len(translated) - 1
	}
	r.readerJumpRow = row + 1
	r.scrollReaderTo(row, style.Start)
	r.readerJumpPending = true
	r.bumpReaderBody()
}

func (r *sessionReader) clearTranslationBookmark() {
	if r.session == nil {
		return
	}
	r.session.Payload.TranslationBookmarkRow = nil
	if r.host != nil {
		r.session.scheduleSave(r.host)
		if r.host.Window() != nil {
			r.host.Toast("已清除译文书签")
		}
	}
	r.bumpReaderBody()
}
