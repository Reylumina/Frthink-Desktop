package app

import (
	"slices"

	"github.com/egoist/mygo/ui/editor"
)

// initEditorCursor places the shared editor caret at the continuation anchor
// when pinned within the loaded window, otherwise at the end of the manuscript.
// Setting it on the Session lets both split preview and full-screen manuscript
// views open at the exact same place from frame 1.
func (s *Session) initEditorCursor() {
	if s == nil || s.EditorState == nil || s.Editor == nil {
		return
	}
	text := s.Editor.String()
	if text == "" {
		return
	}
	target := len(text)
	if s.Payload.ContinuationAnchor != nil {
		if b, ok := utf16InWindowByteOffset(text, s.manuscriptOffset(), *s.Payload.ContinuationAnchor); ok {
			target = b
		}
	}
	s.EditorState.Select(target, target)
}

// manuscriptScrollPercent returns the editor's position across the full
// manuscript in [0, 100], matching the reader's progress scale on paged books.
func manuscriptScrollPercent(s *Session) (float64, bool) {
	if s == nil || s.EditorState == nil || s.Editor == nil {
		return 0, false
	}
	totalLines := s.Editor.LineCount()
	if totalLines <= 1 {
		return 0, false
	}
	first, last := s.EditorState.VisibleLines()
	localFrac := 1.0
	if last < totalLines-1 {
		denom := max(totalLines-max(last-first, 1), 1)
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

func utf16InWindowByteOffset(text string, windowStart, targetUTF16 int) (int, bool) {
	if targetUTF16 < windowStart || targetUTF16 > windowStart+utf16Length(text) {
		return 0, false
	}
	return byteOffsetForUTF16(text, targetUTF16-windowStart), true
}

func scrollEditorToByte(s *Session, byteOffset int) {
	s.EditorState.Select(byteOffset, byteOffset)
	s.EditorState.ScrollTo(s.Editor.Pos(byteOffset).Line)
}

// jumpToEditorChapter scrolls to the chapter heading, expanding unloaded
// earlier pages automatically when needed.
func (a *App) jumpToEditorChapter(s *Session, index int) {
	chapters := s.Payload.Chapters
	if s == nil || index < 0 || index >= len(chapters) {
		return
	}
	offsets := s.chapterByteOffsets()
	if index < len(offsets) && offsets[index] >= 0 {
		scrollEditorToByte(s, offsets[index])
		s.Payload.ReaderOffset = chapters[index].Location
		a.Invalidate()
		return
	}
	findStateFor(s).pendingLocation = chapters[index].Location
	s.LoadAllEarlierPages(a)
}

// currentChapterIndexForScroll resolves the active chapter for the viewport,
// preferring the caret near EOF and the preceding chapter before the first
// loaded heading on a paged tail.
func currentChapterIndexForScroll(s *Session) int {
	if s == nil || len(s.Payload.Chapters) == 0 {
		return -1
	}
	if s.EditorState != nil && s.Editor != nil {
		if offsets := s.chapterByteOffsets(); len(offsets) > 0 {
			if idx := chapterIndexForViewport(s, offsets); idx >= 0 {
				return idx
			}
		}
	}
	return currentChapterIndex(s)
}

func chapterIndexForViewport(s *Session, offsets []int) int {
	first, last := s.EditorState.VisibleLines()
	if last >= s.Editor.LineCount()-1 {
		if idx := chapterAtByteOffset(offsets, s.EditorState.Selection().Head); idx >= 0 {
			return idx
		}
	}
	lineStart := s.Editor.Offset(editor.Pos{Line: first})
	if idx := chapterAtByteOffset(offsets, lineStart); idx >= 0 {
		return idx
	}
	if idx := slices.IndexFunc(offsets, func(off int) bool { return off >= 0 }); idx > 0 {
		return idx - 1
	}
	return -1
}

func chapterAtByteOffset(offsets []int, byteOffset int) int {
	active := -1
	for i, off := range offsets {
		if off >= 0 && off <= byteOffset {
			active = i
		}
	}
	return active
}
