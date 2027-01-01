package app

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/style"

	"frthink/internal/core/models"
	"frthink/internal/engine/workspace"
	"frthink/internal/textutil"
)

func (r *sessionReader) readerPageCache() *workspace.BodyPageCache {
	return r.readerPages.Configure(r.readerWS, r.session.Project.ID, workspace.PageCacheEntries)
}

func (r *sessionReader) ParagraphCount() int {
	n := len(r.readerPrefixRefs)
	if n == 0 {
		return len(r.ReaderParagraphs)
	}
	count := n + len(r.ReaderParagraphs)
	if r.readerBoundaryMerged && len(r.ReaderParagraphs) > 0 {
		count--
	}
	return count
}

func (r *sessionReader) ParagraphUTF16(index int) int {
	if index < 0 {
		return 0
	}
	if n := len(r.readerPrefixRefs); index < n {
		return r.readerPrefixRefs[index].UTF16
	}
	if winIndex, ok := r.resolveReaderWindowIndex(index); ok {
		return r.ReaderParagraphs[winIndex].UTF16
	}
	return 0
}

// resolveReaderWindowIndex maps a logical paragraph index onto the editor
// window, skipping the prefix. A merged boundary paragraph consumes the
// window's first paragraph, so window indices shift by one.
func (r *sessionReader) resolveReaderWindowIndex(index int) (int, bool) {
	prefixCount := len(r.readerPrefixRefs)
	if prefixCount == 0 {
		return index, index >= 0 && index < len(r.ReaderParagraphs)
	}
	if index < prefixCount {
		return 0, false
	}
	winIndex := index - prefixCount
	if r.readerBoundaryMerged {
		winIndex++
	}
	return winIndex, winIndex >= 0 && winIndex < len(r.ReaderParagraphs)
}

func (r *sessionReader) ParagraphAt(index int) (models.Paragraph, bool) {
	if index < 0 {
		return models.Paragraph{}, false
	}
	if n := len(r.readerPrefixRefs); index < n {
		ref := r.readerPrefixRefs[index]
		if index == n-1 && r.readerBoundaryMerged && len(r.ReaderParagraphs) > 0 {
			return r.mergedBoundaryParagraph(ref)
		}
		text, ok := r.readerParagraphTextForRef(ref)
		if !ok {
			return models.Paragraph{}, false
		}
		return models.Paragraph{Text: text, UTF16: ref.UTF16}, true
	}
	if winIndex, ok := r.resolveReaderWindowIndex(index); ok {
		return r.ReaderParagraphs[winIndex], true
	}
	return models.Paragraph{}, false
}

func (r *sessionReader) mergedBoundaryParagraph(ref workspace.ReaderParagraphRef) (models.Paragraph, bool) {
	if r.readerMergedValid {
		return models.Paragraph{Text: r.readerMergedText, UTF16: ref.UTF16}, true
	}
	text, ok := r.readerParagraphTextForRef(ref)
	if !ok {
		return models.Paragraph{}, false
	}
	merged := text + r.ReaderParagraphs[0].Text
	r.readerMergedText = merged
	r.readerMergedValid = true
	return models.Paragraph{Text: merged, UTF16: ref.UTF16}, true
}

// releaseReaderCache drops parsed paragraph slices when the user leaves the
// reader so long paged manuscripts do not stay duplicated in memory.
func (r *sessionReader) releaseReaderCache() {
	if r == nil || (!r.ReaderPrepared && r.ReaderParagraphs == nil && r.readerPrefixRefs == nil && r.readerPages.Len() == 0) {
		return
	}
	r.stopReaderBackgroundWork()
	r.ReaderParagraphs = nil
	r.discardReaderPrefix()
	r.readerWindowShifted = false
	r.readerWindowStartsNL = false
	r.translatedCache = nil
	r.translatedCacheValid = false
	r.ReaderMatches = nil
	r.ReaderPrepared = false
}

// stopReaderBackgroundWork cancels the debounced search and invalidates any
// in-flight prefix index so a closed or switched book cannot touch UI state.
func (r *sessionReader) stopReaderBackgroundWork() {
	if r == nil {
		return
	}
	r.cancelReaderSearch()
	r.readerPrefixRun++
	r.readerPrefixLoading = false
	r.readerPrefixLoadingFor = 0
	r.readerBoundaryText = nil
}

// SyncReader keeps the reader index and the saved scroll offset in step with
// the editor. Paragraph splitting only runs when the editor version changes.
func (r *sessionReader) SyncReader() {
	s := r.session
	if host := r.host; host != nil && host.Workspace() != nil {
		r.readerWS = host.Workspace()
	}
	version := s.Body.Version()
	if !r.ReaderPrepared || version != r.ReaderVersion {
		winText := s.Body.String()
		winParagraphs := models.SplitParagraphs(winText)
		r.readerWindowStartsNL = strings.HasPrefix(winText, "\n")
		r.readerWindowShifted = false
		r.readerMergedText = ""
		r.readerMergedValid = false
		r.syncReaderPrefix()
		r.ReaderParagraphs = winParagraphs
		if r.readerPrefixReady {
			r.shiftReaderWindowParagraphs()
		}
		r.applyReaderBoundary()
		r.ReaderVersion = version
		if !r.ReaderPrepared {
			r.ReaderPrepared = true
			r.scrollReaderToReaderOffset(s.Payload.ReaderOffset)
		}
		if r.readerPrefixLoading {
			r.ReaderMatches = r.ReaderMatches[:0]
			r.ReaderMatch = 0
		} else {
			r.requestReaderSearch(0)
		}
	}
	if r.readerJumpPending {
		r.readerJumpPending = false
	} else if !r.readerPrefixLoading && r.ReaderList != nil {
		if first, _ := r.ReaderList.Visible(); first >= 0 && first < r.ParagraphCount() {
			s.Payload.ReaderOffset = r.ParagraphUTF16(first)
		}
	}
}

func (r *sessionReader) cancelReaderSearch() {
	if r.readerSearchTimer != nil {
		r.readerSearchTimer.Stop()
		r.readerSearchTimer = nil
	}
	if r.readerSearchCancel != nil {
		r.readerSearchCancel()
		r.readerSearchCancel = nil
	}
	r.readerSearchRun++
}

// SearchReader refreshes the current query. With a window attached the scan is
// debounced and runs off the UI thread; a headless session stays synchronous.
func (r *sessionReader) SearchReader() {
	r.requestReaderSearch(readerSearchDebounce)
}

func (r *sessionReader) requestReaderSearch(delay time.Duration) {
	if r.ReaderTranslationMode {
		r.searchTranslatedNow()
		return
	}
	if r.host == nil || r.host.Window() == nil {
		r.refreshReaderMatches()
		return
	}
	host := r.host
	r.cancelReaderSearch()
	run := r.readerSearchRun
	query := strings.ToLower(strings.TrimSpace(r.readerQuerySignal().Peek()))
	if query == "" {
		if len(r.ReaderMatches) > 0 || r.ReaderMatch != 0 {
			r.ReaderMatches = nil
			r.ReaderMatch = 0
		}
		return
	}
	if r.readerPrefixLoading {
		r.ReaderMatches = r.ReaderMatches[:0]
		r.ReaderMatch = 0
		return
	}
	if delay <= 0 {
		r.startReaderSearch(run, query)
		return
	}
	r.readerSearchTimer = time.AfterFunc(delay, func() {
		host.Update(func() {
			if run != r.readerSearchRun || host.Session() != r.session {
				return
			}
			r.readerSearchTimer = nil
			r.startReaderSearch(run, query)
		})
	})
}

func (r *sessionReader) startReaderSearch(run int, query string) {
	if r.readerWS == nil {
		r.refreshReaderMatches()
		return
	}
	host := r.host
	ctx, cancel := context.WithCancel(context.Background())
	r.readerSearchCancel = cancel
	projectID := r.session.Project.ID
	ws := r.readerWS
	refs := slices.Clone(r.readerPrefixRefs)
	prefixPages := slices.Clone(r.readerPrefixPages)
	winParagraphs := slices.Clone(r.ReaderParagraphs)
	boundaryMerged := r.readerBoundaryMerged
	version := r.ReaderVersion
	go func() {
		matches := searchReaderParagraphs(readerSearch{
			ctx:            ctx,
			ws:             ws,
			projectID:      projectID,
			refs:           refs,
			prefixPages:    prefixPages,
			window:         winParagraphs,
			boundaryMerged: boundaryMerged,
			query:          query,
		})
		if host != nil {
			host.runOnUI(func() {
				r.finishReaderSearch(ctx, run, version, query, matches)
			})
			return
		}
		r.finishReaderSearch(ctx, run, version, query, matches)
	}()
}

func (r *sessionReader) finishReaderSearch(ctx context.Context, run int, version uint64, query string, matches []int) {
	if run != r.readerSearchRun || r.host == nil || r.host.Session() != r.session || r.ReaderVersion != version {
		return
	}
	if ctx.Err() != nil || strings.ToLower(strings.TrimSpace(r.readerQuerySignal().Peek())) != query {
		return
	}
	r.readerSearchCancel = nil
	if len(matches) == 0 {
		r.ReaderMatches = nil
		r.ReaderMatch = 0
	} else {
		r.ReaderMatches = append(r.ReaderMatches[:0], matches...)
		if r.ReaderMatch >= len(r.ReaderMatches) {
			r.ReaderMatch = 0
		}
	}
	if len(r.ReaderMatches) > 0 {
		r.readerJumpRow = r.ReaderMatches[0] + 1
	} else if top := r.readerIndexForOffset(r.readerTopOffset()); top >= 0 {
		r.readerJumpRow = top + 1
	}
	r.bumpReaderBody()
	if len(r.ReaderMatches) > 0 {
		r.scrollReaderTo(r.ReaderMatches[0], style.Center)
	}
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
	matchAt := func(index int) bool {
		var text string
		if index < n {
			resolved, ok := pages.RefText(search.refs[index], search.prefixPages)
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

func (r *sessionReader) refreshReaderMatches() {
	if r.ReaderTranslationMode {
		r.refreshTranslatedMatches()
		return
	}
	r.ReaderMatches = r.ReaderMatches[:0]
	query := strings.ToLower(strings.TrimSpace(r.readerQuerySignal().Peek()))
	if query == "" {
		r.ReaderMatch = 0
		return
	}
	count := r.ParagraphCount()
	for i := range count {
		paragraph, ok := r.ParagraphAt(i)
		if ok && strings.Contains(strings.ToLower(paragraph.Text), query) {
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

// SetReaderQuery filters the reader to the paragraphs containing query and
// jumps to the first match.
func (r *sessionReader) SetReaderQuery(query string) {
	sig := r.readerQuerySignal()
	if query == sig.Peek() {
		return
	}
	sig.Set(query)
	r.refreshReaderMatches()
	if len(r.ReaderMatches) > 0 {
		r.scrollReaderTo(r.ReaderMatches[0], style.Center)
	}
}

func (r *sessionReader) readerIndexForOffset(offset int) int {
	count := r.ParagraphCount()
	if count == 0 {
		return -1
	}
	index := max(sort.Search(count, func(i int) bool {
		return r.ParagraphUTF16(i) > offset
	})-1, 0)
	return index
}

func (r *sessionReader) readerTopOffset() int {
	if r.ReaderList != nil {
		if first, _ := r.ReaderList.Visible(); first >= 0 && first < r.ParagraphCount() {
			return r.ParagraphUTF16(first)
		}
	}
	return r.session.Payload.ReaderOffset
}

func (r *sessionReader) scrollReaderTo(index int, align style.Alignment) {
	if r.ReaderList != nil {
		r.ReaderList.ScrollTo(index, align)
	}
}

func (r *sessionReader) scrollReaderToReaderOffset(offset int) {
	index := r.readerIndexForOffset(offset)
	if index < 0 {
		return
	}
	r.scrollReaderTo(index, style.Start)
	r.readerJumpRow = index + 1
	r.readerJumpPending = true
}

// JumpReaderToOffset scrolls the reader so the paragraph at offset sits at the
// top.
func (r *sessionReader) JumpReaderToOffset(offset int) {
	if index := r.readerIndexForOffset(offset); index >= 0 {
		r.session.Payload.ReaderOffset = offset
		r.readerJumpRow = index + 1
		r.scrollReaderTo(index, style.Start)
		r.readerJumpPending = true
	}
}

// JumpReaderChapter jumps to the first paragraph of chapter.
func (r *sessionReader) JumpReaderChapter(chapter models.Chapter) {
	r.JumpReaderToOffset(chapter.Location)
}

// FilterChapters returns chapter indexes matching the directory query.
func (r *sessionReader) FilterChapters(query string) []int {
	chapters := r.session.Payload.Chapters
	if r.chapterFiltered != nil && r.chapterFilterQuery == query && r.chapterFilterCount == len(chapters) {
		return r.chapterFiltered
	}
	filtered := make([]int, 0, len(chapters))
	for i, chapter := range chapters {
		if query == "" || strings.Contains(strings.ToLower(chapter.Title), query) {
			filtered = append(filtered, i)
		}
	}
	r.chapterFilterQuery = query
	r.chapterFilterCount = len(chapters)
	r.chapterFiltered = filtered
	return filtered
}

func (r *sessionReader) readerBookmarks() []models.ReaderBookmark {
	if len(r.session.Payload.ReaderBookmarks) > 0 {
		return r.session.Payload.ReaderBookmarks
	}
	if r.session.Payload.ReaderBookmarkOffset > 0 {
		offset := r.session.Payload.ReaderBookmarkOffset
		return []models.ReaderBookmark{{
			ID:     "legacy",
			Offset: offset,
			Label:  r.readerBookmarkLabel(offset),
		}}
	}
	return nil
}

func (r *sessionReader) hasReaderBookmarks() bool {
	return len(r.session.Payload.ReaderBookmarks) > 0 || r.session.Payload.ReaderBookmarkOffset > 0
}

func (r *sessionReader) readerBookmarkLabel(offset int) string {
	if ch := r.ReaderChapterAt(offset); ch != nil {
		if title := strings.TrimSpace(ch.Title); title != "" {
			return title
		}
	}
	if idx := r.readerIndexForOffset(offset); idx >= 0 {
		if p, ok := r.ParagraphAt(idx); ok {
			if text := strings.TrimSpace(p.Text); text != "" {
				return textutil.TruncateRunes(text, 18)
			}
		}
	}
	return fmt.Sprintf("位置 %d", offset)
}

func (r *sessionReader) syncLegacyBookmarkOffset() {
	list := r.session.Payload.ReaderBookmarks
	if len(list) == 0 {
		r.session.Payload.ReaderBookmarkOffset = 0
		return
	}
	r.session.Payload.ReaderBookmarkOffset = list[len(list)-1].Offset
}

// SetReaderBookmark records the paragraph at the top of the reader and saves.
func (r *sessionReader) SetReaderBookmark() {
	offset := r.readerTopOffset()
	label := r.readerBookmarkLabel(offset)
	if len(r.session.Payload.ReaderBookmarks) == 0 && r.session.Payload.ReaderBookmarkOffset > 0 {
		legacyOffset := r.session.Payload.ReaderBookmarkOffset
		r.session.Payload.ReaderBookmarks = []models.ReaderBookmark{{
			ID:     models.NewID(),
			Offset: legacyOffset,
			Label:  r.readerBookmarkLabel(legacyOffset),
		}}
	}
	if idx := slices.IndexFunc(r.session.Payload.ReaderBookmarks, func(b models.ReaderBookmark) bool {
		return b.Offset == offset
	}); idx >= 0 {
		bm := r.session.Payload.ReaderBookmarks[idx]
		bm.Label = label
		bm.CreatedAt = models.Now()
		r.session.Payload.ReaderBookmarks = append(slices.Delete(r.session.Payload.ReaderBookmarks, idx, idx+1), bm)
	} else {
		r.session.Payload.ReaderBookmarks = append(r.session.Payload.ReaderBookmarks, models.ReaderBookmark{
			ID:        models.NewID(),
			Offset:    offset,
			Label:     label,
			CreatedAt: models.Now(),
		})
	}
	r.syncLegacyBookmarkOffset()
	if r.host != nil {
		r.session.scheduleSave(r.host)
		if r.host.Window() != nil {
			r.host.Toast("已记录阅读书签")
		}
	}
	r.bumpReaderBody()
}

// JumpReaderBookmark returns to the latest recorded bookmark, if there is one.
func (r *sessionReader) JumpReaderBookmark() {
	list := r.readerBookmarks()
	if len(list) == 0 {
		return
	}
	r.JumpReaderToOffset(list[len(list)-1].Offset)
	r.bumpReaderBody()
}

// JumpReaderBookmarkByID jumps to the bookmark with the given id.
func (r *sessionReader) JumpReaderBookmarkByID(id string) {
	for _, bm := range r.readerBookmarks() {
		if bm.ID == id {
			r.JumpReaderToOffset(bm.Offset)
			r.bumpReaderBody()
			return
		}
	}
}

// DeleteReaderBookmark removes a single bookmark and saves the payload.
func (r *sessionReader) DeleteReaderBookmark(id string) {
	if id == "legacy" && len(r.session.Payload.ReaderBookmarks) == 0 {
		r.session.Payload.ReaderBookmarkOffset = 0
	} else {
		r.session.Payload.ReaderBookmarks = slices.DeleteFunc(r.session.Payload.ReaderBookmarks, func(b models.ReaderBookmark) bool {
			return b.ID == id
		})
		r.syncLegacyBookmarkOffset()
	}
	if r.host != nil {
		r.session.scheduleSave(r.host)
		if r.host.Window() != nil {
			r.host.Toast("已删除阅读书签")
		}
	}
	r.bumpReaderBody()
}

// ClearReaderBookmark drops all bookmarks and saves the payload.
func (r *sessionReader) ClearReaderBookmark() {
	r.session.Payload.ReaderBookmarks = nil
	r.session.Payload.ReaderBookmarkOffset = 0
	if r.host != nil {
		r.session.scheduleSave(r.host)
		if r.host.Window() != nil {
			r.host.Toast("已清除阅读书签")
		}
	}
	r.bumpReaderBody()
}

// StepReaderParagraph moves the reader viewport by delta paragraphs.
func (r *sessionReader) StepReaderParagraph(delta int) {
	if r.ReaderTranslationMode {
		r.stepTranslatedParagraph(delta)
		return
	}
	count := r.ParagraphCount()
	if count == 0 {
		return
	}
	current := max(r.readerIndexForOffset(r.readerTopOffset()), 0)
	next := max(0, min(count-1, current+delta))
	r.session.Payload.ReaderOffset = r.ParagraphUTF16(next)
	r.readerJumpRow = next + 1
	r.scrollReaderTo(next, style.Start)
	r.readerJumpPending = true
}

// StepReaderChapter moves delta chapters from the one containing top.
func (r *sessionReader) StepReaderChapter(delta, top int) {
	chapters := r.session.Payload.Chapters
	if len(chapters) == 0 {
		return
	}
	current := r.ReaderChapterAt(top)
	index := 0
	if current != nil {
		if i := slices.IndexFunc(chapters, func(ch models.Chapter) bool {
			return ch.ID == current.ID
		}); i >= 0 {
			index = i
		}
	} else if delta > 0 {
		index = -1
	}
	next := max(index+delta, 0)
	if next >= len(chapters) {
		next = len(chapters) - 1
	}
	r.JumpReaderChapter(chapters[next])
}

// TranslatedParagraphs returns the translated segments as reader paragraphs.
func (r *sessionReader) TranslatedParagraphs() []models.Paragraph {
	t := r.session.translator
	if r.translatedCacheValid && r.translatedCacheVersion == t.translationCacheVersion {
		return r.translatedCache
	}
	if len(t.TranslationPlan) == 0 {
		r.translatedCache = nil
		r.translatedCacheValid = true
		r.translatedCacheVersion = t.translationCacheVersion
		return nil
	}
	var parts []string
	for _, item := range t.TranslationPlan {
		if text, ok := activeTranslationText(t, item.Hash); ok && strings.TrimSpace(text) != "" {
			parts = append(parts, strings.TrimSpace(text))
		}
	}
	if len(parts) == 0 {
		r.translatedCache = nil
		r.translatedCacheValid = true
		r.translatedCacheVersion = t.translationCacheVersion
		return nil
	}
	r.translatedCache = models.SplitParagraphs(strings.Join(parts, "\n"))
	r.translatedCacheValid = true
	r.translatedCacheVersion = t.translationCacheVersion
	return r.translatedCache
}

// ReaderProgress returns the reading position across the full manuscript in [0, 100].
func (r *sessionReader) ReaderProgress(top int) float64 {
	total := 0
	if r.session != nil && r.session.BodyWindow != nil && r.session.BodyWindow.TotalUTF16 > 0 {
		total = r.session.BodyWindow.TotalUTF16
	} else if n := len(r.ReaderParagraphs); n > 0 {
		last := r.ReaderParagraphs[n-1]
		total = last.UTF16 + models.UTF16Length(last.Text)
	}
	if total <= 0 {
		return 0
	}
	return min(max(float64(top)*100/float64(total), 0), 100)
}

// ReaderProgressPercent returns ReaderProgress truncated to an integer percentage.
func (r *sessionReader) ReaderProgressPercent(top int) int {
	return int(r.ReaderProgress(top))
}

// NextReaderMatch moves the selection delta matches and scrolls to it.
func (r *sessionReader) NextReaderMatch(delta int) {
	if len(r.ReaderMatches) == 0 {
		return
	}
	r.ReaderMatch = (r.ReaderMatch + delta + len(r.ReaderMatches)) % len(r.ReaderMatches)
	target := r.ReaderMatches[r.ReaderMatch]
	r.readerJumpRow = target + 1
	r.bumpReaderBody()
	r.scrollReaderTo(target, style.Center)
}

// ReaderChapterAt returns the chapter containing offset, or nil.
func (r *sessionReader) ReaderChapterAt(offset int) *models.Chapter {
	chapters := r.session.Payload.Chapters
	if len(chapters) == 0 {
		return nil
	}
	index := sort.Search(len(chapters), func(i int) bool {
		return chapters[i].Location > offset
	}) - 1
	if index < 0 {
		return nil
	}
	return &chapters[index]
}
