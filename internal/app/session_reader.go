package app

import (
	"cmp"
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/style"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func (s *Session) resetReaderPageCache() {
	s.readerPages.reset()
}

func (s *Session) readerPageCache() *bodyPageCache {
	return s.readerPages.configure(s.readerStore, s.Project.ID, pageCacheEntries)
}

func readerParagraphTextAt(paragraphs []models.Paragraph, utf16 int) (string, bool) {
	index, found := slices.BinarySearchFunc(paragraphs, utf16, func(p models.Paragraph, target int) int {
		return cmp.Compare(p.UTF16, target)
	})
	if found {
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
	if n := len(s.readerPrefixRefs); index < n {
		return s.readerPrefixRefs[index].utf16
	}
	if winIndex, ok := s.resolveReaderWindowIndex(index); ok {
		return s.ReaderParagraphs[winIndex].UTF16
	}
	return 0
}

// resolveReaderWindowIndex maps a logical paragraph index onto the editor
// window, skipping the prefix. A merged boundary paragraph consumes the
// window's first paragraph, so window indices shift by one.
func (s *Session) resolveReaderWindowIndex(index int) (int, bool) {
	prefixCount := len(s.readerPrefixRefs)
	if prefixCount == 0 {
		return index, index >= 0 && index < len(s.ReaderParagraphs)
	}
	if index < prefixCount {
		return 0, false
	}
	winIndex := index - prefixCount
	if s.readerBoundaryMerged {
		winIndex++
	}
	return winIndex, winIndex >= 0 && winIndex < len(s.ReaderParagraphs)
}

func (s *Session) readerParagraphAt(index int) (models.Paragraph, bool) {
	if index < 0 {
		return models.Paragraph{}, false
	}
	if n := len(s.readerPrefixRefs); index < n {
		ref := s.readerPrefixRefs[index]
		if index == n-1 && s.readerBoundaryMerged && len(s.ReaderParagraphs) > 0 {
			return s.mergedBoundaryParagraph(ref)
		}
		text, ok := s.readerParagraphTextForRef(ref)
		if !ok {
			return models.Paragraph{}, false
		}
		return models.Paragraph{Text: text, UTF16: ref.utf16}, true
	}
	if winIndex, ok := s.resolveReaderWindowIndex(index); ok {
		return s.ReaderParagraphs[winIndex], true
	}
	return models.Paragraph{}, false
}

func (s *Session) mergedBoundaryParagraph(ref readerParagraphRef) (models.Paragraph, bool) {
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

// releaseReaderCache drops parsed paragraph slices when the user leaves the
// reader so long paged manuscripts do not stay duplicated in memory.
func (s *Session) releaseReaderCache() {
	if s == nil || (!s.ReaderPrepared && s.ReaderParagraphs == nil && s.readerPrefixRefs == nil && s.readerPages.entries == nil) {
		return
	}
	s.stopReaderBackgroundWork()
	s.ReaderParagraphs = nil
	s.discardReaderPrefix()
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
		s.syncReaderPrefix(a)
		s.ReaderParagraphs = winParagraphs
		if s.readerPrefixReady {
			s.shiftReaderWindowParagraphs()
		}
		s.applyReaderBoundary()
		s.ReaderVersion = version
		if !s.ReaderPrepared {
			s.ReaderPrepared = true
			s.scrollReaderToReaderOffset(s.Payload.ReaderOffset)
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
	} else if !s.readerPrefixLoading && s.ReaderList != nil {
		if first, _ := s.ReaderList.Visible(); first >= 0 && first < s.readerParagraphCount() {
			s.Payload.ReaderOffset = s.readerParagraphUTF16(first)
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
	s.cancelReaderSearch()
	run := s.readerSearchRun
	query := strings.ToLower(strings.TrimSpace(s.readerQuerySignal().Peek()))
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
		matches := searchReaderParagraphs(readerSearch{
			ctx:            ctx,
			store:          st,
			projectID:      projectID,
			refs:           refs,
			prefixPages:    prefixPages,
			window:         winParagraphs,
			boundaryMerged: boundaryMerged,
			query:          query,
		})
		a.runOnUI(func() {
			s.finishReaderSearch(ctx, a, run, version, query, matches)
		})
	}()
}

func (s *Session) finishReaderSearch(ctx context.Context, a *App, run int, version uint64, query string, matches []int) {
	if run != s.readerSearchRun || a.session != s || s.ReaderVersion != version {
		return
	}
	if ctx.Err() != nil || strings.ToLower(strings.TrimSpace(s.readerQuerySignal().Peek())) != query {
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
}

type readerSearch struct {
	ctx            context.Context
	store          *store.Store
	projectID      string
	refs           []readerParagraphRef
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
	pages := bodyPageCache{
		store:     search.store,
		projectID: search.projectID,
		limit:     searchPageCacheEntries,
	}
	matchAt := func(index int) bool {
		var text string
		if index < n {
			resolved, ok := pages.refText(search.refs[index], search.prefixPages)
			if !ok {
				return false
			}
			text = resolved
			if merged && index == n-1 {
				text += search.window[0].Text
			}
		} else {
			winIndex := index - n
			if search.boundaryMerged {
				winIndex++
			}
			if winIndex < 0 || winIndex >= len(search.window) {
				return false
			}
			text = search.window[winIndex].Text
		}
		if !strings.Contains(strings.ToLower(text), search.query) {
			return false
		}
		matches = append(matches, index)
		return len(matches) >= 200
	}
	for i := range total {
		if i&31 == 0 && search.ctx.Err() != nil {
			return nil
		}
		if matchAt(i) {
			break
		}
	}
	return matches
}

func (s *Session) refreshReaderMatches() {
	s.ReaderMatches = s.ReaderMatches[:0]
	query := strings.ToLower(strings.TrimSpace(s.readerQuerySignal().Peek()))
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
	sig := s.readerQuerySignal()
	if query == sig.Peek() {
		return
	}
	sig.Set(query)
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

func (s *Session) scrollReaderToReaderOffset(offset int) {
	index := s.readerIndexForOffset(offset)
	if index < 0 {
		return
	}
	s.scrollReaderTo(index, style.Start)
	s.readerJumpRow = index + 1
	s.readerJumpPending = true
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
// ReaderProgress returns the reading position across the full manuscript in [0, 100].
func (s *Session) ReaderProgress(top int) float64 {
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
	return min(max(float64(top)*100/float64(total), 0), 100)
}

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
