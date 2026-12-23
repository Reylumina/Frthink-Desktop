package app

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/style"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

const readerPageCacheEntries = 6

type readerParagraphRef struct {
	utf16     int
	startPage int
	endPage   int
}

type readerPageEntry struct {
	text       string
	paragraphs []models.Paragraph
}

func (s *Session) resetReaderPageCache() {
	s.readerPageCache = nil
	s.readerPageOrder = nil
}

func (s *Session) touchReaderPageOrder(page int) {
	for i, existing := range s.readerPageOrder {
		if existing == page {
			copy(s.readerPageOrder[i:], s.readerPageOrder[i+1:])
			s.readerPageOrder[len(s.readerPageOrder)-1] = page
			return
		}
	}
}

func (s *Session) readerPageLoad(page int) (readerPageEntry, bool) {
	if entry, ok := s.readerPageCache[page]; ok {
		s.touchReaderPageOrder(page)
		return entry, true
	}
	if s.readerStore == nil || s.BodyWindow == nil || page < 0 || page >= s.BodyWindow.StartPage {
		return readerPageEntry{}, false
	}
	text, exists, err := s.readerStore.LoadBodyPage(s.Project.ID, page)
	if err != nil || !exists {
		return readerPageEntry{}, false
	}
	entry := readerPageEntry{text: text, paragraphs: models.SplitParagraphs(text)}
	if s.readerPageCache == nil {
		s.readerPageCache = map[int]readerPageEntry{}
	}
	for len(s.readerPageOrder) >= readerPageCacheEntries {
		oldest := s.readerPageOrder[0]
		s.readerPageOrder = s.readerPageOrder[1:]
		delete(s.readerPageCache, oldest)
	}
	s.readerPageCache[page] = entry
	s.readerPageOrder = append(s.readerPageOrder, page)
	return entry, true
}

type readerPrefixIndex struct {
	refs       []readerParagraphRef
	pageStarts []int
	endsNL     bool
}

// scanReaderPrefix reads the pages before the editor window once and records
// only paragraph offsets and page spans. The work touches only the store and
// its captures, so it can run off the UI thread.
func scanReaderPrefix(st *store.Store, projectID string, startPage int) (readerPrefixIndex, error) {
	refs := make([]readerParagraphRef, 0)
	pageStarts := make([]int, startPage)
	pageStart := 0
	lineStart := 0
	lineStartPage := 0
	lineEndPage := 0
	lineHasContent := false
	endsNL := false
	for pageIndex := range startPage {
		page, exists, err := st.LoadBodyPage(projectID, pageIndex)
		if err != nil {
			return readerPrefixIndex{}, err
		}
		if !exists {
			return readerPrefixIndex{}, fmt.Errorf("正文第 %d 页缺失", pageIndex)
		}
		pageStarts[pageIndex] = pageStart
		units := 0
		for _, r := range page {
			width := 1
			if r > 0xFFFF {
				width = 2
			}
			if r == '\n' {
				if lineHasContent {
					refs = append(refs, readerParagraphRef{
						utf16: lineStart, startPage: lineStartPage, endPage: lineEndPage,
					})
				}
				units += width
				lineStart = pageStart + units
				lineStartPage = pageIndex
				lineEndPage = pageIndex
				lineHasContent = false
				continue
			}
			if !unicode.IsSpace(r) {
				if !lineHasContent {
					lineHasContent = true
					if lineStart == pageStart {
						lineStartPage = pageIndex
					}
				}
				lineEndPage = pageIndex
			}
			units += width
		}
		pageStart += units
		endsNL = strings.HasSuffix(page, "\n")
	}
	if lineHasContent {
		refs = append(refs, readerParagraphRef{
			utf16: lineStart, startPage: lineStartPage, endPage: lineEndPage,
		})
	}
	return readerPrefixIndex{refs: refs, pageStarts: pageStarts, endsNL: endsNL}, nil
}

func (s *Session) clearReaderPrefix() {
	s.readerPrefixRefs = nil
	s.readerPrefixPages = nil
	s.readerPrefixEndsNL = false
	s.readerBoundaryMerged = false
	s.readerPrefixStartPage = 0
	s.readerPrefixReady = false
	s.readerBoundaryText = nil
	s.readerMergedText = ""
	s.readerMergedValid = false
}

func (s *Session) applyReaderPrefix(index readerPrefixIndex, startPage int) {
	s.readerPrefixRefs = index.refs
	s.readerPrefixPages = index.pageStarts
	s.readerPrefixEndsNL = index.endsNL
	s.readerPrefixStartPage = startPage
	s.readerPrefixReady = true
	s.readerBoundaryMerged = false
	s.readerBoundaryText = nil
	s.readerMergedText = ""
	s.readerMergedValid = false
	s.resetReaderPageCache()
}

// buildReaderPrefixIndex is the synchronous fallback for headless sessions.
// Windowed sessions use startReaderPrefixLoad instead.
func (s *Session) buildReaderPrefixIndex() error {
	window := s.BodyWindow
	if window == nil || window.StartPage <= 0 {
		s.clearReaderPrefix()
		return nil
	}
	if s.readerStore == nil {
		return fmt.Errorf("读取正文分页失败：存储未初始化")
	}
	index, err := scanReaderPrefix(s.readerStore, s.Project.ID, window.StartPage)
	if err != nil {
		return err
	}
	s.applyReaderPrefix(index, window.StartPage)
	return nil
}

func (s *Session) startReaderPrefixLoad(a *App) {
	window := s.BodyWindow
	if window == nil || window.StartPage <= 0 || s.readerStore == nil {
		return
	}
	if s.readerPrefixLoading && s.readerPrefixLoadingFor == window.StartPage {
		return
	}
	startPage := window.StartPage
	projectID := s.Project.ID
	st := s.readerStore
	s.readerPrefixRun++
	run := s.readerPrefixRun
	s.readerPrefixLoading = true
	s.readerPrefixLoadingFor = startPage
	go func() {
		index, err := scanReaderPrefix(st, projectID, startPage)
		a.runOnUI(func() {
			if run != s.readerPrefixRun || a.session != s {
				return
			}
			s.readerPrefixLoading = false
			s.readerPrefixLoadingFor = 0
			if err != nil {
				a.Toast("正文分页读取失败：" + err.Error())
				s.clearReaderPrefix()
				s.resetReaderPageCache()
				a.Invalidate()
				return
			}
			s.applyReaderPrefix(index, startPage)
			if s.BodyWindow != nil && s.BodyWindow.StartPage == startPage && s.ReaderPrepared {
				s.shiftReaderWindowParagraphs()
				s.applyReaderBoundary()
				if idx := s.readerIndexForOffset(s.Payload.ReaderOffset); idx >= 0 {
					s.scrollReaderTo(idx, style.Start)
					s.readerJumpRow = idx + 1
					s.readerJumpPending = true
				}
				s.requestReaderSearch(a, 0)
			}
			a.Invalidate()
		})
	}()
}

func (s *Session) shiftReaderWindowParagraphs() {
	if s.BodyWindow == nil || s.BodyWindow.StartPage <= 0 || !s.readerPrefixReady || s.readerWindowShifted {
		return
	}
	offset := s.BodyWindow.StartUTF16
	for i := range s.ReaderParagraphs {
		s.ReaderParagraphs[i].UTF16 += offset
	}
	s.readerWindowShifted = true
}

func (s *Session) applyReaderBoundary() {
	s.readerMergedText = ""
	s.readerMergedValid = false
	if s.BodyWindow != nil && s.BodyWindow.StartPage > 0 && s.readerPrefixReady {
		s.readerBoundaryMerged = len(s.readerPrefixRefs) > 0 && len(s.ReaderParagraphs) > 0 &&
			!s.readerPrefixEndsNL && !s.readerWindowStartsNL
	} else {
		s.readerBoundaryMerged = false
	}
}

func (s *Session) readerParagraphTextForRef(ref readerParagraphRef) (string, bool) {
	if !s.readerPrefixReady || s.BodyWindow == nil ||
		ref.startPage < 0 || ref.endPage < ref.startPage ||
		ref.endPage >= len(s.readerPrefixPages) {
		return "", false
	}
	if ref.startPage == ref.endPage {
		entry, ok := s.readerPageLoad(ref.startPage)
		if !ok {
			return "", false
		}
		local := ref.utf16 - s.readerPrefixPages[ref.startPage]
		return readerParagraphTextAt(entry.paragraphs, local)
	}
	if text, ok := s.readerBoundaryText[ref]; ok {
		return text, true
	}
	var builder strings.Builder
	for page := ref.startPage; page <= ref.endPage; page++ {
		entry, ok := s.readerPageLoad(page)
		if !ok {
			return "", false
		}
		builder.WriteString(entry.text)
	}
	local := ref.utf16 - s.readerPrefixPages[ref.startPage]
	text, ok := readerParagraphTextAt(models.SplitParagraphs(builder.String()), local)
	if ok {
		if s.readerBoundaryText == nil {
			s.readerBoundaryText = map[readerParagraphRef]string{}
		}
		s.readerBoundaryText[ref] = text
	}
	return text, ok
}

func readerParagraphTextAt(paragraphs []models.Paragraph, utf16 int) (string, bool) {
	index := sort.Search(len(paragraphs), func(i int) bool {
		return paragraphs[i].UTF16 >= utf16
	})
	if index < len(paragraphs) && paragraphs[index].UTF16 == utf16 {
		return paragraphs[index].Text, true
	}
	return "", false
}

func (s *Session) readerParagraphCount() int {
	n := len(s.readerPrefixRefs)
	if n == 0 {
		return len(s.ReaderParagraphs)
	}
	count := n + len(s.ReaderParagraphs)
	if s.readerBoundaryMerged && len(s.ReaderParagraphs) > 0 {
		count--
	}
	return count
}

func (s *Session) readerParagraphUTF16(index int) int {
	if index < 0 {
		return 0
	}
	n := len(s.readerPrefixRefs)
	if n == 0 {
		if index < len(s.ReaderParagraphs) {
			return s.ReaderParagraphs[index].UTF16
		}
		return 0
	}
	if index < n {
		return s.readerPrefixRefs[index].utf16
	}
	winIndex := index - n
	if s.readerBoundaryMerged {
		winIndex++
	}
	if winIndex >= 0 && winIndex < len(s.ReaderParagraphs) {
		return s.ReaderParagraphs[winIndex].UTF16
	}
	return 0
}

func (s *Session) readerParagraphAt(index int) (models.Paragraph, bool) {
	if index < 0 {
		return models.Paragraph{}, false
	}
	n := len(s.readerPrefixRefs)
	if n == 0 {
		if index < len(s.ReaderParagraphs) {
			return s.ReaderParagraphs[index], true
		}
		return models.Paragraph{}, false
	}
	if index < n {
		ref := s.readerPrefixRefs[index]
		if index == n-1 && s.readerBoundaryMerged && len(s.ReaderParagraphs) > 0 {
			if s.readerMergedValid {
				return models.Paragraph{Text: s.readerMergedText, UTF16: ref.utf16}, true
			}
			text, ok := s.readerParagraphTextForRef(ref)
			if !ok {
				return models.Paragraph{}, false
			}
			merged := text + s.ReaderParagraphs[0].Text
			s.readerMergedText = merged
			s.readerMergedValid = true
			return models.Paragraph{Text: merged, UTF16: ref.utf16}, true
		}
		text, ok := s.readerParagraphTextForRef(ref)
		if !ok {
			return models.Paragraph{}, false
		}
		return models.Paragraph{Text: text, UTF16: ref.utf16}, true
	}
	winIndex := index - n
	if s.readerBoundaryMerged {
		winIndex++
	}
	if winIndex >= 0 && winIndex < len(s.ReaderParagraphs) {
		return s.ReaderParagraphs[winIndex], true
	}
	return models.Paragraph{}, false
}

// releaseReaderCache drops parsed paragraph slices when the user leaves the
// reader so long paged manuscripts do not stay duplicated in memory.
func (s *Session) releaseReaderCache() {
	if s == nil || (!s.ReaderPrepared && s.ReaderParagraphs == nil && s.readerPrefixRefs == nil && s.readerPageCache == nil) {
		return
	}
	s.stopReaderBackgroundWork()
	s.ReaderParagraphs = nil
	s.clearReaderPrefix()
	s.resetReaderPageCache()
	s.readerWindowShifted = false
	s.readerWindowStartsNL = false
	s.translatedCache = nil
	s.translatedCacheValid = false
	s.ReaderMatches = nil
	s.ReaderPrepared = false
}

// stopReaderBackgroundWork cancels the debounced search and invalidates any
// in-flight prefix index so a closed or switched book cannot touch UI state.
func (s *Session) stopReaderBackgroundWork() {
	if s == nil {
		return
	}
	s.cancelReaderSearch()
	s.readerPrefixRun++
	s.readerPrefixLoading = false
	s.readerPrefixLoadingFor = 0
	s.readerBoundaryText = nil
}

// SyncReader keeps the reader index and the saved scroll offset in step with
// the editor. Paragraph splitting only runs when the editor version changes.
func (s *Session) SyncReader(a *App) {
	if a != nil && a.store != nil {
		s.readerStore = a.store
	}
	version := s.Editor.Version()
	if !s.ReaderPrepared || version != s.ReaderVersion {
		winText := s.Editor.String()
		winParagraphs := models.SplitParagraphs(winText)
		s.readerWindowStartsNL = strings.HasPrefix(winText, "\n")
		s.readerWindowShifted = false
		s.readerMergedText = ""
		s.readerMergedValid = false
		if s.BodyWindow != nil && s.BodyWindow.StartPage > 0 {
			if s.readerPrefixReady && s.readerPrefixStartPage != s.BodyWindow.StartPage {
				s.clearReaderPrefix()
				s.resetReaderPageCache()
			}
			if !s.readerPrefixReady || s.readerPrefixStartPage != s.BodyWindow.StartPage {
				if a != nil && a.window != nil && s.readerStore != nil {
					s.startReaderPrefixLoad(a)
				} else {
					if err := s.buildReaderPrefixIndex(); err != nil {
						if a != nil {
							a.Toast("正文分页读取失败：" + err.Error())
						}
						s.clearReaderPrefix()
						s.resetReaderPageCache()
					}
				}
			}
		} else {
			s.clearReaderPrefix()
		}
		s.ReaderParagraphs = winParagraphs
		if s.readerPrefixReady {
			s.shiftReaderWindowParagraphs()
		}
		s.applyReaderBoundary()
		s.ReaderVersion = version
		if !s.ReaderPrepared {
			s.ReaderPrepared = true
			if index := s.readerIndexForOffset(s.Payload.ReaderOffset); index >= 0 {
				s.scrollReaderTo(index, style.Start)
				s.readerJumpRow = index + 1
				s.readerJumpPending = true
			}
		}
		if s.readerPrefixLoading {
			s.ReaderMatches = s.ReaderMatches[:0]
			s.ReaderMatch = 0
		} else {
			s.requestReaderSearch(a, 0)
		}
	}
	if s.readerJumpPending {
		s.readerJumpPending = false
	} else if !s.readerPrefixLoading {
		if s.ReaderList != nil {
			if first, _ := s.ReaderList.Visible(); first >= 0 && first < s.readerParagraphCount() {
				s.Payload.ReaderOffset = s.readerParagraphUTF16(first)
			}
		}
	}
}

func (s *Session) cancelReaderSearch() {
	if s.readerSearchTimer != nil {
		s.readerSearchTimer.Stop()
		s.readerSearchTimer = nil
	}
	if s.readerSearchCancel != nil {
		s.readerSearchCancel()
		s.readerSearchCancel = nil
	}
	s.readerSearchRun++
}

// SearchReader refreshes the current query. With a window attached the scan is
// debounced and runs off the UI thread; a headless session stays synchronous.
func (s *Session) SearchReader(a *App) {
	s.requestReaderSearch(a, readerSearchDebounce)
}

func (s *Session) requestReaderSearch(a *App, delay time.Duration) {
	if a == nil || a.window == nil {
		s.refreshReaderMatches()
		return
	}
	s.readerSearchRun++
	run := s.readerSearchRun
	if s.readerSearchTimer != nil {
		s.readerSearchTimer.Stop()
		s.readerSearchTimer = nil
	}
	if s.readerSearchCancel != nil {
		s.readerSearchCancel()
		s.readerSearchCancel = nil
	}
	query := strings.ToLower(strings.TrimSpace(s.ReaderQuery))
	if query == "" {
		if len(s.ReaderMatches) > 0 || s.ReaderMatch != 0 {
			s.ReaderMatches = nil
			s.ReaderMatch = 0
		}
		return
	}
	if s.readerPrefixLoading {
		s.ReaderMatches = s.ReaderMatches[:0]
		s.ReaderMatch = 0
		return
	}
	if delay <= 0 {
		s.startReaderSearch(a, run, query)
		return
	}
	s.readerSearchTimer = time.AfterFunc(delay, func() {
		a.Update(func() {
			if run != s.readerSearchRun || a.session != s {
				return
			}
			s.readerSearchTimer = nil
			s.startReaderSearch(a, run, query)
		})
	})
}

func (s *Session) startReaderSearch(a *App, run int, query string) {
	if s.readerStore == nil {
		s.refreshReaderMatches()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.readerSearchCancel = cancel
	projectID := s.Project.ID
	st := s.readerStore
	refs := slices.Clone(s.readerPrefixRefs)
	prefixPages := slices.Clone(s.readerPrefixPages)
	winParagraphs := slices.Clone(s.ReaderParagraphs)
	boundaryMerged := s.readerBoundaryMerged
	version := s.ReaderVersion
	go func() {
		matches := searchReaderParagraphs(ctx, st, projectID, refs, prefixPages, winParagraphs, boundaryMerged, query)
		a.runOnUI(func() {
			if run != s.readerSearchRun || a.session != s || s.ReaderVersion != version {
				return
			}
			if ctx.Err() != nil || strings.ToLower(strings.TrimSpace(s.ReaderQuery)) != query {
				return
			}
			s.readerSearchCancel = nil
			if len(matches) == 0 {
				s.ReaderMatches = nil
				s.ReaderMatch = 0
			} else {
				s.ReaderMatches = append(s.ReaderMatches[:0], matches...)
				if s.ReaderMatch >= len(s.ReaderMatches) {
					s.ReaderMatch = 0
				}
			}
			if len(s.ReaderMatches) > 0 {
				s.readerJumpRow = s.ReaderMatches[0] + 1
			} else if top := s.readerIndexForOffset(s.readerTopOffset()); top >= 0 {
				s.readerJumpRow = top + 1
			}
			s.bumpReaderBody()
			if len(s.ReaderMatches) > 0 {
				s.scrollReaderTo(s.ReaderMatches[0], style.Center)
			}
		})
	}()
}

type readerSearchPages struct {
	st        *store.Store
	projectID string
	cache     map[int]readerPageEntry
	order     []int
}

func (p *readerSearchPages) load(page int) (readerPageEntry, bool) {
	if p.st == nil || page < 0 {
		return readerPageEntry{}, false
	}
	if entry, ok := p.cache[page]; ok {
		return entry, true
	}
	text, exists, err := p.st.LoadBodyPage(p.projectID, page)
	if err != nil || !exists {
		return readerPageEntry{}, false
	}
	entry := readerPageEntry{text: text, paragraphs: models.SplitParagraphs(text)}
	if p.cache == nil {
		p.cache = map[int]readerPageEntry{}
	}
	const limit = 4
	for len(p.order) >= limit {
		oldest := p.order[0]
		p.order = p.order[1:]
		delete(p.cache, oldest)
	}
	p.cache[page] = entry
	p.order = append(p.order, page)
	return entry, true
}

func (p *readerSearchPages) refText(ref readerParagraphRef, prefixPages []int) (string, bool) {
	if ref.startPage < 0 || ref.endPage < ref.startPage || ref.endPage >= len(prefixPages) {
		return "", false
	}
	if ref.startPage == ref.endPage {
		entry, ok := p.load(ref.startPage)
		if !ok {
			return "", false
		}
		local := ref.utf16 - prefixPages[ref.startPage]
		return readerParagraphTextAt(entry.paragraphs, local)
	}
	var builder strings.Builder
	for page := ref.startPage; page <= ref.endPage; page++ {
		entry, ok := p.load(page)
		if !ok {
			return "", false
		}
		builder.WriteString(entry.text)
	}
	local := ref.utf16 - prefixPages[ref.startPage]
	return readerParagraphTextAt(models.SplitParagraphs(builder.String()), local)
}

func searchReaderParagraphs(ctx context.Context, st *store.Store, projectID string, refs []readerParagraphRef, prefixPages []int, winParagraphs []models.Paragraph, boundaryMerged bool, query string) []int {
	matches := make([]int, 0, 8)
	n := len(refs)
	merged := boundaryMerged && n > 0 && len(winParagraphs) > 0
	total := n + len(winParagraphs)
	if merged {
		total--
	}
	pages := readerSearchPages{st: st, projectID: projectID}
	hasMatch := func(index int, text string) bool {
		if !strings.Contains(strings.ToLower(text), query) {
			return false
		}
		matches = append(matches, index)
		return len(matches) >= 200
	}
	for i := range total {
		if i&31 == 0 && ctx.Err() != nil {
			return nil
		}
		if i < n {
			text, ok := pages.refText(refs[i], prefixPages)
			if !ok {
				continue
			}
			if merged && i == n-1 {
				text += winParagraphs[0].Text
			}
			if hasMatch(i, text) {
				break
			}
			continue
		}
		winIndex := i - n
		if boundaryMerged {
			winIndex++
		}
		if winIndex >= 0 && winIndex < len(winParagraphs) && hasMatch(i, winParagraphs[winIndex].Text) {
			break
		}
	}
	return matches
}

func (s *Session) refreshReaderMatches() {
	s.ReaderMatches = s.ReaderMatches[:0]
	query := strings.ToLower(strings.TrimSpace(s.ReaderQuery))
	if query == "" {
		s.ReaderMatch = 0
		return
	}
	count := s.readerParagraphCount()
	for i := range count {
		paragraph, ok := s.readerParagraphAt(i)
		if ok && strings.Contains(strings.ToLower(paragraph.Text), query) {
			s.ReaderMatches = append(s.ReaderMatches, i)
			if len(s.ReaderMatches) >= 200 {
				break
			}
		}
	}
	if s.ReaderMatch >= len(s.ReaderMatches) {
		s.ReaderMatch = 0
	}
}

// SetReaderQuery filters the reader to the paragraphs containing query and
// jumps to the first match.
func (s *Session) SetReaderQuery(query string) {
	if query == s.ReaderQuery {
		return
	}
	s.ReaderQuery = query
	s.readerQuerySignal().Set(query)
	s.refreshReaderMatches()
	if len(s.ReaderMatches) > 0 {
		s.scrollReaderTo(s.ReaderMatches[0], style.Center)
	}
}

func (s *Session) readerIndexForOffset(offset int) int {
	count := s.readerParagraphCount()
	if count == 0 {
		return -1
	}
	index := max(sort.Search(count, func(i int) bool {
		return s.readerParagraphUTF16(i) > offset
	})-1, 0)
	return index
}

func (s *Session) readerTopOffset() int {
	if s.ReaderList != nil {
		if first, _ := s.ReaderList.Visible(); first >= 0 && first < s.readerParagraphCount() {
			return s.readerParagraphUTF16(first)
		}
	}
	return s.Payload.ReaderOffset
}

func (s *Session) scrollReaderTo(index int, align style.Alignment) {
	if s.ReaderList != nil {
		s.ReaderList.ScrollTo(index, align)
	}
}

// JumpReaderToOffset scrolls the reader so the paragraph at offset sits at the
// top.
func (s *Session) JumpReaderToOffset(offset int) {
	if index := s.readerIndexForOffset(offset); index >= 0 {
		s.Payload.ReaderOffset = offset
		s.readerJumpRow = index + 1
		s.scrollReaderTo(index, style.Start)
		s.readerJumpPending = true
	}
}

// JumpReaderChapter jumps to the first paragraph of chapter.
func (s *Session) JumpReaderChapter(chapter models.Chapter) {
	s.JumpReaderToOffset(chapter.Location)
}

// SetReaderBookmark records the paragraph at the top of the reader and saves.
func (s *Session) SetReaderBookmark(a *App) {
	s.Payload.ReaderBookmarkOffset = s.readerTopOffset()
	s.scheduleSave(a)
	if a.window != nil {
		a.Toast("已记录阅读书签")
	}
	s.bumpReaderBody()
}

// JumpReaderBookmark returns to the recorded bookmark, if there is one.
func (s *Session) JumpReaderBookmark() {
	if s.Payload.ReaderBookmarkOffset > 0 {
		s.JumpReaderToOffset(s.Payload.ReaderBookmarkOffset)
		s.bumpReaderBody()
	}
}

// ClearReaderBookmark drops the bookmark and saves the payload.
func (s *Session) ClearReaderBookmark(a *App) {
	s.Payload.ReaderBookmarkOffset = 0
	s.scheduleSave(a)
	if a.window != nil {
		a.Toast("已清除阅读书签")
	}
	s.bumpReaderBody()
}

// StepReaderChapter moves delta chapters from the one containing top.
func (s *Session) StepReaderChapter(delta, top int) {
	if len(s.Payload.Chapters) == 0 {
		return
	}
	current := s.ReaderChapterAt(top)
	index := 0
	if current != nil {
		for i, ch := range s.Payload.Chapters {
			if ch.ID == current.ID {
				index = i
				break
			}
		}
	} else if delta > 0 {
		index = -1
	}
	next := max(index+delta, 0)
	if next >= len(s.Payload.Chapters) {
		next = len(s.Payload.Chapters) - 1
	}
	s.JumpReaderChapter(s.Payload.Chapters[next])
}

// TranslatedParagraphs returns the translated segments as reader paragraphs.
func (s *Session) TranslatedParagraphs() []models.Paragraph {
	if s.translatedCacheValid && s.translatedCacheVersion == s.translationCacheVersion {
		return s.translatedCache
	}
	if len(s.TranslationPlan) == 0 {
		s.translatedCache = nil
		s.translatedCacheValid = true
		s.translatedCacheVersion = s.translationCacheVersion
		return nil
	}
	var parts []string
	for _, item := range s.TranslationPlan {
		if text, ok := s.translationText(item.Hash); ok && strings.TrimSpace(text) != "" {
			parts = append(parts, strings.TrimSpace(text))
		}
	}
	if len(parts) == 0 {
		s.translatedCache = nil
		s.translatedCacheValid = true
		s.translatedCacheVersion = s.translationCacheVersion
		return nil
	}
	s.translatedCache = models.SplitParagraphs(strings.Join(parts, "\n\n"))
	s.translatedCacheValid = true
	s.translatedCacheVersion = s.translationCacheVersion
	return s.translatedCache
}

// ReaderProgressPercent reports how far offset sits through the book, 0 to 100.
func (s *Session) ReaderProgressPercent(top int) int {
	total := 0
	if s.BodyWindow != nil && s.BodyWindow.TotalUTF16 > 0 {
		total = s.BodyWindow.TotalUTF16
	} else if n := len(s.ReaderParagraphs); n > 0 {
		last := s.ReaderParagraphs[n-1]
		total = last.UTF16 + utf16Length(last.Text)
	}
	if total <= 0 {
		return 0
	}
	pct := (top * 100) / total
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

// NextReaderMatch moves the selection delta matches and scrolls to it.
func (s *Session) NextReaderMatch(delta int) {
	if len(s.ReaderMatches) == 0 {
		return
	}
	s.ReaderMatch = (s.ReaderMatch + delta + len(s.ReaderMatches)) % len(s.ReaderMatches)
	target := s.ReaderMatches[s.ReaderMatch]
	s.readerJumpRow = target + 1
	s.bumpReaderBody()
	s.scrollReaderTo(target, style.Center)
}

// ReaderChapterAt returns the chapter containing offset, or nil.
func (s *Session) ReaderChapterAt(offset int) *models.Chapter {
	if len(s.Payload.Chapters) == 0 {
		return nil
	}
	index := sort.Search(len(s.Payload.Chapters), func(i int) bool {
		return s.Payload.Chapters[i].Location > offset
	}) - 1
	if index < 0 {
		return nil
	}
	return &s.Payload.Chapters[index]
}
