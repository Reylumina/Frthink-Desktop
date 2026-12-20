package app

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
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

// buildReaderPrefixIndex scans the pages before the editor window once and
// records only paragraph offsets and page spans. The text of earlier pages is
// dropped page by page instead of staying resident for the whole book.
func (s *Session) buildReaderPrefixIndex() error {
	window := s.BodyWindow
	if window == nil || window.StartPage <= 0 {
		s.readerPrefixRefs = nil
		s.readerPrefixPages = nil
		s.readerPrefixEndsNL = false
		s.readerBoundaryMerged = false
		s.readerPrefixStartPage = 0
		s.readerPrefixReady = false
		return nil
	}
	if s.readerStore == nil {
		return fmt.Errorf("读取正文分页失败：存储未初始化")
	}
	refs := make([]readerParagraphRef, 0)
	pageStarts := make([]int, window.StartPage)
	pageStart := 0
	lineStart := 0
	lineStartPage := 0
	lineEndPage := 0
	lineHasContent := false
	endsNL := false
	for pageIndex := 0; pageIndex < window.StartPage; pageIndex++ {
		page, exists, err := s.readerStore.LoadBodyPage(s.Project.ID, pageIndex)
		if err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("正文第 %d 页缺失", pageIndex)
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
	s.readerPrefixRefs = refs
	s.readerPrefixPages = pageStarts
	s.readerPrefixEndsNL = endsNL
	s.readerPrefixStartPage = window.StartPage
	s.readerPrefixReady = true
	s.readerBoundaryMerged = false
	s.resetReaderPageCache()
	return nil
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
	var builder strings.Builder
	for page := ref.startPage; page <= ref.endPage; page++ {
		entry, ok := s.readerPageLoad(page)
		if !ok {
			return "", false
		}
		builder.WriteString(entry.text)
	}
	local := ref.utf16 - s.readerPrefixPages[ref.startPage]
	return readerParagraphTextAt(models.SplitParagraphs(builder.String()), local)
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
		text, ok := s.readerParagraphTextForRef(ref)
		if !ok {
			return models.Paragraph{}, false
		}
		if index == n-1 && s.readerBoundaryMerged && len(s.ReaderParagraphs) > 0 {
			text += s.ReaderParagraphs[0].Text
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
	s.ReaderParagraphs = nil
	s.readerPrefixRefs = nil
	s.readerPrefixPages = nil
	s.readerBoundaryMerged = false
	s.resetReaderPageCache()
	s.translatedCache = nil
	s.translatedCacheValid = false
	s.ReaderMatches = nil
	s.ReaderPrepared = false
	s.readerPrefixReady = false
	s.readerPrefixEndsNL = false
	s.readerPrefixStartPage = 0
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
		if s.BodyWindow != nil && s.BodyWindow.StartPage > 0 {
			if !s.readerPrefixReady || s.readerPrefixStartPage != s.BodyWindow.StartPage {
				if err := s.buildReaderPrefixIndex(); err != nil {
					a.Toast("正文分页读取失败：" + err.Error())
					s.readerPrefixRefs = nil
					s.readerPrefixPages = nil
					s.readerPrefixEndsNL = false
					s.readerPrefixStartPage = 0
					s.readerPrefixReady = false
					s.resetReaderPageCache()
				}
			}
			if s.readerPrefixReady {
				offset := s.BodyWindow.StartUTF16
				for i := range winParagraphs {
					winParagraphs[i].UTF16 += offset
				}
				s.readerBoundaryMerged = len(s.readerPrefixRefs) > 0 && len(winParagraphs) > 0 &&
					!s.readerPrefixEndsNL && !strings.HasPrefix(winText, "\n")
			} else {
				s.readerBoundaryMerged = false
			}
		} else {
			s.readerPrefixRefs = nil
			s.readerPrefixPages = nil
			s.readerPrefixReady = false
			s.readerPrefixEndsNL = false
			s.readerPrefixStartPage = 0
			s.readerBoundaryMerged = false
		}
		s.ReaderParagraphs = winParagraphs
		s.ReaderVersion = version
		if !s.ReaderPrepared {
			s.ReaderPrepared = true
			if index := s.readerIndexForOffset(s.Payload.ReaderOffset); index >= 0 {
				s.ReaderList.ScrollTo(index, ui.Start)
				s.readerJumpPending = true
			}
		}
		s.refreshReaderMatches()
	}
	if s.readerJumpPending {
		s.readerJumpPending = false
	} else if first, _ := s.ReaderList.Visible(); first >= 0 && first < s.readerParagraphCount() {
		s.Payload.ReaderOffset = s.readerParagraphUTF16(first)
	}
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
	s.refreshReaderMatches()
	if len(s.ReaderMatches) > 0 {
		s.ReaderList.ScrollTo(s.ReaderMatches[0], ui.Center)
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
	if first, _ := s.ReaderList.Visible(); first >= 0 && first < s.readerParagraphCount() {
		return s.readerParagraphUTF16(first)
	}
	return s.Payload.ReaderOffset
}

// JumpReaderToOffset scrolls the reader so the paragraph at offset sits at the
// top.
func (s *Session) JumpReaderToOffset(offset int) {
	if index := s.readerIndexForOffset(offset); index >= 0 {
		s.ReaderList.ScrollTo(index, ui.Start)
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
}

// JumpReaderBookmark returns to the recorded bookmark, if there is one.
func (s *Session) JumpReaderBookmark() {
	if s.Payload.ReaderBookmarkOffset > 0 {
		s.JumpReaderToOffset(s.Payload.ReaderBookmarkOffset)
	}
}

// ClearReaderBookmark drops the bookmark and saves the payload.
func (s *Session) ClearReaderBookmark(a *App) {
	s.Payload.ReaderBookmarkOffset = 0
	s.scheduleSave(a)
	if a.window != nil {
		a.Toast("已清除阅读书签")
	}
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
	s.ReaderList.ScrollTo(s.ReaderMatches[s.ReaderMatch], ui.Center)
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
