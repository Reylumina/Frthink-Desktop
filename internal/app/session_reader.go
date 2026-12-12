package app

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// releaseReaderCache drops parsed paragraph slices when the user leaves the
// reader so long paged manuscripts do not stay duplicated in memory.
func (s *Session) releaseReaderCache() {
	if s == nil || (!s.ReaderPrepared && s.ReaderParagraphs == nil && s.readerPrefixParagraphs == nil) {
		return
	}
	s.ReaderParagraphs = nil
	s.readerPrefixParagraphs = nil
	s.ReaderMatches = nil
	s.ReaderPrepared = false
	s.readerPrefixReady = false
	s.readerPrefixStartPage = 0
}

// SyncReader keeps the reader index and the saved scroll offset in step with
// the editor. Paragraph splitting only runs when the editor version changes.
func (s *Session) SyncReader(a *App) {
	version := s.Editor.Version()
	if !s.ReaderPrepared || version != s.ReaderVersion {
		if s.BodyWindow != nil && s.BodyWindow.StartPage > 0 {
			if !s.readerPrefixReady || s.readerPrefixStartPage != s.BodyWindow.StartPage {
				prefix, err := a.store.LoadBodyRange(s.Project.ID, 0, s.BodyWindow.StartPage)
				if err != nil {
					a.Toast("正文分页读取失败：" + err.Error())
				} else {
					s.readerPrefixParagraphs = models.SplitParagraphs(prefix)
					s.readerPrefixStartPage = s.BodyWindow.StartPage
					s.readerPrefixEndsNL = strings.HasSuffix(prefix, "\n")
					s.readerPrefixReady = true
				}
			}
			if s.readerPrefixReady {
				winText := s.Editor.String()
				winParagraphs := models.SplitParagraphs(winText)
				offset := s.BodyWindow.StartUTF16
				for i := range winParagraphs {
					winParagraphs[i].UTF16 += offset
				}
				total := len(s.readerPrefixParagraphs) + len(winParagraphs)
				merged := s.ReaderParagraphs[:0]
				if cap(merged) < total {
					merged = make([]models.Paragraph, 0, total)
				}
				merged = append(merged, s.readerPrefixParagraphs...)
				if !s.readerPrefixEndsNL && len(merged) > 0 && len(winParagraphs) > 0 && !strings.HasPrefix(winText, "\n") {
					merged[len(merged)-1].Text += winParagraphs[0].Text
					winParagraphs = winParagraphs[1:]
				}
				s.ReaderParagraphs = append(merged, winParagraphs...)
			} else {
				s.ReaderParagraphs = models.SplitParagraphs(s.Editor.String())
			}
		} else {
			s.ReaderParagraphs = models.SplitParagraphs(s.Editor.String())
		}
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
	} else if first, _ := s.ReaderList.Visible(); first >= 0 && first < len(s.ReaderParagraphs) {
		s.Payload.ReaderOffset = s.ReaderParagraphs[first].UTF16
	}
}

func (s *Session) refreshReaderMatches() {
	s.ReaderMatches = s.ReaderMatches[:0]
	query := strings.ToLower(strings.TrimSpace(s.ReaderQuery))
	if query == "" {
		s.ReaderMatch = 0
		return
	}
	for i, paragraph := range s.ReaderParagraphs {
		if strings.Contains(strings.ToLower(paragraph.Text), query) {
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
	if len(s.ReaderParagraphs) == 0 {
		return -1
	}
	index := sort.Search(len(s.ReaderParagraphs), func(i int) bool {
		return s.ReaderParagraphs[i].UTF16 > offset
	}) - 1
	if index < 0 {
		index = 0
	}
	return index
}

func (s *Session) readerTopOffset() int {
	if first, _ := s.ReaderList.Visible(); first >= 0 && first < len(s.ReaderParagraphs) {
		return s.ReaderParagraphs[first].UTF16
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
	next := index + delta
	if next < 0 {
		next = 0
	}
	if next >= len(s.Payload.Chapters) {
		next = len(s.Payload.Chapters) - 1
	}
	s.JumpReaderChapter(s.Payload.Chapters[next])
}

// TranslatedParagraphs returns the translated segments as reader paragraphs.
func (s *Session) TranslatedParagraphs() []models.Paragraph {
	if len(s.TranslationPlan) == 0 {
		return nil
	}
	var parts []string
	for _, item := range s.TranslationPlan {
		if text, ok := s.translationText(item.Hash); ok && strings.TrimSpace(text) != "" {
			parts = append(parts, strings.TrimSpace(text))
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return models.SplitParagraphs(strings.Join(parts, "\n\n"))
}

// ReaderProgressPercent reports how far offset sits through the book, 0 to 100.
func (s *Session) ReaderProgressPercent(top int) int {
	total := 0
	if n := len(s.ReaderParagraphs); n > 0 {
		last := s.ReaderParagraphs[n-1]
		total = last.UTF16 + len([]rune(last.Text))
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
