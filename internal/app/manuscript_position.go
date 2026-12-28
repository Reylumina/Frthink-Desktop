package app

import (
	"slices"

	"github.com/egoist/mygo/style"
)

// initEditorCursor places the shared editor caret at the continuation anchor
// when pinned within the loaded window, otherwise at the end of the manuscript.
// The reveal request is consumed by whichever body editor mounts first, so the
// split preview and the full-screen page open at the same place.
func (s *Session) initEditorCursor() {
	if s == nil || s.Body == nil {
		return
	}
	text := s.Body.String()
	if text == "" {
		return
	}
	target := s.Body.Len()
	align := style.End
	if s.Payload.ContinuationAnchor != nil {
		if offset, ok := utf16InWindowRuneOffset(text, s.manuscriptOffset(), *s.Payload.ContinuationAnchor); ok {
			target = offset
			if target < s.Body.Len() {
				align = style.Center
			}
		}
	}
	s.Body.SetSelection(target, target)
	s.Body.RequestReveal(target, align)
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
	if targetUTF16 < windowStart || targetUTF16 > windowStart+utf16Length(text) {
		return 0, false
	}
	return runeOffsetForUTF16(text, targetUTF16-windowStart), true
}

// goToChapter navigates to a chapter heading, expanding unloaded earlier pages
// automatically when needed. The live view stays mounted: the editor reveals
// the paragraph on the next layout instead of rebuilding the page and letting
// TrackScroll restore the old row.
func (a *App) goToChapter(s *Session, index int) {
	if s == nil {
		return
	}
	chapters := s.Payload.Chapters
	if index < 0 || index >= len(chapters) {
		return
	}
	offsets := s.chapterRuneOffsets()
	if index < len(offsets) && offsets[index] >= 0 {
		s.Body.NavigateTo(offsets[index], style.Start)
		s.Payload.ReaderOffset = chapters[index].Location
		return
	}
	findStateFor(s).pendingLocation = chapters[index].Location
	s.LoadAllEarlierPages(a)
}

// stepChapter moves one chapter from the chapter currently at the viewport,
// resolving the source at click time rather than trusting a cached view label.
func (a *App) stepChapter(s *Session, delta int) {
	if s == nil || len(s.Payload.Chapters) == 0 {
		return
	}
	current := currentChapterIndexForScroll(s)
	if current < 0 {
		current = 0
	}
	a.goToChapter(s, current+delta)
}

// currentChapterIndexForScroll resolves the active chapter for the viewport,
// preferring the caret near EOF and the preceding chapter before the first
// loaded heading on a paged tail.
func currentChapterIndexForScroll(s *Session) int {
	if s == nil || len(s.Payload.Chapters) == 0 {
		return -1
	}
	if s.Body != nil {
		if offsets := s.chapterRuneOffsets(); len(offsets) > 0 {
			if idx := chapterIndexForViewport(s, offsets); idx >= 0 {
				return idx
			}
		}
	}
	return currentChapterIndex(s)
}

func chapterIndexForViewport(s *Session, offsets []int) int {
	boxes := s.Body.VisibleParagraphs()
	if len(boxes) == 0 {
		return -1
	}
	total := s.Body.ParagraphCount()
	if boxes[len(boxes)-1].Index >= total-1 {
		_, caret := s.Body.Selection()
		if idx := chapterAtRuneOffset(offsets, caret); idx >= 0 {
			return idx
		}
	}
	if idx := chapterAtRuneOffset(offsets, boxes[0].Start); idx >= 0 {
		return idx
	}
	if idx := slices.IndexFunc(offsets, func(off int) bool { return off >= 0 }); idx > 0 {
		return idx - 1
	}
	return -1
}

func chapterAtRuneOffset(offsets []int, runeOffset int) int {
	active := -1
	for i, off := range offsets {
		if off >= 0 && off <= runeOffset {
			active = i
		}
	}
	return active
}
