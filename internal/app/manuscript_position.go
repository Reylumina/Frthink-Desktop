package app

import (
	"sort"

	"github.com/egoist/mygo/style"

	"frthink/internal/core/models"
)

type manuscriptPoint struct {
	offset int
	align  style.Alignment
}

type manuscriptRange struct {
	first int
	last  int
}

// manuscriptPosition is the single source of truth for manuscript navigation.
// Optional positions use nil, so there is no parallel active/pending state.
type manuscriptPosition struct {
	target          *manuscriptPoint
	anchor          *manuscriptPoint
	settled         manuscriptRange
	pendingLocation *int

	chapterVersion   uint64
	chapterOffsets   []int
	chapterLocations []int
	chapterBase      int
}

func (p manuscriptPosition) restorePoint() (manuscriptPoint, bool) {
	if p.target != nil {
		return *p.target, true
	}
	if p.anchor != nil {
		return *p.anchor, true
	}
	return manuscriptPoint{}, false
}

func (p manuscriptPosition) shifted(delta int) (manuscriptPoint, bool) {
	point, ok := p.restorePoint()
	point.offset += delta
	return point, ok
}

func (p *manuscriptPosition) settle(point manuscriptPoint, visible manuscriptRange) {
	p.target = nil
	p.anchor = &point
	p.settled = visible
}

// initEditorCursor places the shared editor caret at the continuation anchor
// when pinned within the loaded window, otherwise at the end of the manuscript.
func (s *Session) initEditorCursor() {
	if s == nil || s.Body == nil || s.Body.Len() == 0 {
		return
	}
	point := manuscriptPoint{offset: s.Body.Len(), align: style.End}
	if anchor := s.Payload.ContinuationAnchor; anchor != nil {
		if offset, ok := utf16InWindowRuneOffset(s.Body.String(), s.manuscriptOffset(), *anchor); ok {
			point = manuscriptPoint{offset: offset, align: style.Center}
			if offset == s.Body.Len() {
				point.align = style.End
			}
		}
	}
	s.revealManuscript(point)
}

func (s *Session) revealManuscript(point manuscriptPoint) {
	if s == nil || s.Body == nil {
		return
	}
	point.offset = max(0, min(point.offset, s.Body.Len()))
	s.Body.SetSelection(point.offset, point.offset)
	s.manuscript.target = &point
	s.scrollManuscriptTo(point)
}

func (s *Session) restoreManuscriptPosition() {
	if s == nil || s.Body == nil {
		return
	}
	if point, ok := s.manuscript.restorePoint(); ok {
		s.scrollManuscriptTo(point)
	}
}

func (s *Session) scrollManuscriptTo(point manuscriptPoint) {
	s.Body.doc.ScrollToParagraph(s.Body.paragraphAtRune(point.offset), point.align)
}

// observeManuscriptPosition keeps one settled paragraph anchor for remounts.
func (s *Session) observeManuscriptPosition() {
	if s == nil || s.Body == nil {
		return
	}
	boxes := s.Body.VisibleParagraphs()
	if len(boxes) == 0 {
		return
	}
	visible := manuscriptRange{first: boxes[0].Start, last: boxes[len(boxes)-1].Start}
	pos := &s.manuscript
	if target := pos.target; target != nil {
		index := s.Body.paragraphAtRune(target.offset)
		if index >= boxes[0].Index && index <= boxes[len(boxes)-1].Index {
			pos.settle(*target, visible)
		}
		return
	}
	if pos.anchor != nil && pos.settled == visible {
		return
	}
	pos.settle(manuscriptPoint{offset: boxes[0].Start, align: style.Start}, visible)
}

// manuscriptScrollPercent returns the manuscript's position across the full
// manuscript in [0, 100], matching the reader's progress scale on paged books.
func manuscriptScrollPercent(s *Session) (float64, bool) {
	if s == nil || s.Body == nil {
		return 0, false
	}
	boxes := s.Body.VisibleParagraphs()
	total := s.Body.ParagraphCount()
	if len(boxes) == 0 || total <= 1 {
		return 0, false
	}
	first, last := boxes[0].Index, boxes[len(boxes)-1].Index
	localFrac := 1.0
	if last < total-1 {
		denom := max(total-max(last-first, 1), 1)
		localFrac = min(max(float64(first)/float64(denom), 0), 1)
	}
	if s.BodyWindow != nil && s.BodyWindow.TotalUTF16 > 0 {
		start := float64(s.BodyWindow.StartUTF16)
		total := float64(s.BodyWindow.TotalUTF16)
		span := max(total-start, 0)
		return min(max((start+localFrac*span)/total*100, 0), 100), true
	}
	return localFrac * 100, true
}

func utf16InWindowRuneOffset(text string, windowStart, targetUTF16 int) (int, bool) {
	if targetUTF16 < windowStart || targetUTF16 > windowStart+models.UTF16Length(text) {
		return 0, false
	}
	return runeOffsetForUTF16(text, targetUTF16-windowStart), true
}

func (s *Session) revealManuscriptLocation(location int) bool {
	if s == nil || s.Body == nil {
		return false
	}
	offset, ok := utf16InWindowRuneOffset(s.Body.String(), s.manuscriptOffset(), location)
	if !ok {
		return false
	}
	s.revealManuscript(manuscriptPoint{offset: offset, align: style.Start})
	return true
}

func (s *Session) applyPendingLocation() bool {
	pending := s.manuscript.pendingLocation
	if pending == nil {
		return false
	}
	s.manuscript.pendingLocation = nil
	return s.revealManuscriptLocation(*pending)
}

func (s *Session) applyManuscriptExpansion(text string, prefixRunes int) {
	s.Body.Load(text)
	if s.applyPendingLocation() {
		return
	}
	if point, ok := s.manuscript.shifted(prefixRunes); ok {
		s.revealManuscript(point)
	}
}

func (s *Session) navigateManuscriptToLocation(a sessionBodyHost, location int) {
	if s == nil || s.revealManuscriptLocation(location) {
		return
	}
	s.waitForManuscriptLocation(a, location)
}

func (s *Session) waitForManuscriptLocation(a sessionBodyHost, location int) {
	s.manuscript.pendingLocation = &location
	if location < s.manuscriptOffset() {
		s.LoadAllEarlierPages(a)
	}
}

// goToChapter expands unloaded pages when the chapter heading is not loaded.
func goToChapter(s *Session, a sessionBodyHost, index int) {
	if s == nil {
		return
	}
	chapters := s.Payload.Chapters
	if index < 0 || index >= len(chapters) {
		return
	}
	s.Payload.ReaderOffset = chapters[index].Location
	offsets := s.chapterRuneOffsets()
	if index < len(offsets) && offsets[index] >= 0 {
		s.revealManuscript(manuscriptPoint{offset: offsets[index], align: style.Start})
		return
	}
	s.waitForManuscriptLocation(a, chapters[index].Location)
}

func stepChapter(s *Session, a sessionBodyHost, delta int) {
	if s == nil || len(s.Payload.Chapters) == 0 {
		return
	}
	current := currentChapterIndex(s)
	if current < 0 {
		current = currentChapterIndexForScroll(s)
	}
	if current < 0 {
		current = 0
	}
	goToChapter(s, a, current+delta)
}

// currentChapterIndexForScroll resolves the chapter from the full-book
// position, so headings in unloaded pages still count.
func currentChapterIndexForScroll(s *Session) int {
	if s == nil || s.Body == nil || len(s.Payload.Chapters) == 0 {
		return -1
	}
	boxes := s.Body.VisibleParagraphs()
	if len(boxes) == 0 {
		return currentChapterIndex(s)
	}
	runeOffset := boxes[0].Start
	for _, box := range boxes {
		if box.Top >= 0 {
			runeOffset = box.Start
			break
		}
	}
	if boxes[len(boxes)-1].Index >= s.Body.ParagraphCount()-1 {
		_, runeOffset = s.Body.Selection()
	}
	if index := s.chapterIndexAtRuneOffset(runeOffset); index >= 0 {
		return index
	}
	return currentChapterIndex(s)
}

func (s *Session) chapterIndexAtRuneOffset(runeOffset int) int {
	return s.chapterIndexAtLocation(s.manuscriptOffset() + s.Body.UTF16Prefix(runeOffset))
}

func (s *Session) chapterIndexAtLocation(location int) int {
	if s == nil || len(s.Payload.Chapters) == 0 {
		return -1
	}
	return sort.Search(len(s.Payload.Chapters), func(i int) bool {
		return s.Payload.Chapters[i].Location > location
	}) - 1
}
