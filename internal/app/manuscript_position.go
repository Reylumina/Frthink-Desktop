package app

import "github.com/egoist/mygo/ui/editor"

// manuscriptScrollPercent returns the editor's vertical scroll position as a
// percentage in [0, 100]. It depends only on line counts and visible lines, so
// it works identically with or without chapter headings.
func manuscriptScrollPercent(s *Session) (float64, bool) {
	if s == nil || s.EditorState == nil || s.Editor == nil {
		return 0, false
	}
	totalLines := s.Editor.LineCount()
	if totalLines <= 1 {
		return 0, false
	}
	first, last := s.EditorState.VisibleLines()
	if last >= totalLines-1 {
		return 100, true
	}
	denom := max(totalLines-max(last-first, 1), 1)
	pct := float64(first) / float64(denom) * 100
	return min(max(pct, 0), 100), true
}

// positionManuscriptInitially aligns a freshly opened manuscript once per
// session: ContinuationAnchor first, then saved ReaderOffset, otherwise the
// end of the latest chapter.
func positionManuscriptInitially(s *Session, state *findState) {
	if state.initialPositioned || s.EditorState == nil || s.Editor == nil {
		return
	}
	state.initialPositioned = true
	if state.pendingLocation >= 0 || s.EditorState.Selection().Head != 0 {
		return
	}
	text := s.Editor.String()
	if text == "" {
		return
	}
	targetByte := resolveInitialManuscriptByte(s, text)
	scrollEditorToByte(s, targetByte)
}

func resolveInitialManuscriptByte(s *Session, text string) int {
	windowStart := s.manuscriptOffset()
	switch {
	case s.Payload.ContinuationAnchor != nil:
		if b, ok := utf16InWindowByteOffset(text, windowStart, *s.Payload.ContinuationAnchor); ok {
			return b
		}
	case s.Payload.ReaderOffset > 0:
		if b, ok := utf16InWindowByteOffset(text, windowStart, s.Payload.ReaderOffset); ok {
			return b
		}
	}
	return len(text)
}

func utf16InWindowByteOffset(text string, windowStart, targetUTF16 int) (int, bool) {
	endUTF16 := windowStart + utf16Length(text)
	if targetUTF16 < windowStart || targetUTF16 > endUTF16 {
		return 0, false
	}
	return byteOffsetForUTF16(text, targetUTF16-windowStart), true
}

func scrollEditorToByte(s *Session, byteOffset int) {
	s.EditorState.Select(byteOffset, byteOffset)
	s.EditorState.ScrollTo(s.Editor.Pos(byteOffset).Line)
}

// jumpToEditorChapter scrolls the editor directly to the requested chapter's
// heading. If the chapter still lives on an unloaded earlier page, it records
// pendingLocation and expands the window automatically.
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

// currentChapterIndexForScroll returns the active chapter for the current
// viewport position. Near the end of the book it follows the caret so a short
// final chapter highlights accurately; on a paged tail before the first loaded
// heading it reports the preceding chapter instead of falling back to chapter 1.
func currentChapterIndexForScroll(s *Session) int {
	if s == nil || len(s.Payload.Chapters) == 0 {
		return -1
	}
	if s.EditorState != nil && s.Editor != nil {
		offsets := s.chapterByteOffsets()
		if len(offsets) > 0 {
			first, last := s.EditorState.VisibleLines()
			lineStart := s.Editor.Offset(editor.Pos{Line: first})
			if last >= s.Editor.LineCount()-1 {
				if idx := chapterAtByteOffset(offsets, s.EditorState.Selection().Head); idx >= 0 {
					return idx
				}
			}
			if idx := chapterAtByteOffset(offsets, lineStart); idx >= 0 {
				return idx
			}
			if idx := firstLoadedChapterIndex(offsets); idx > 0 {
				return idx - 1
			}
		}
	}
	return currentChapterIndex(s)
}

func firstLoadedChapterIndex(offsets []int) int {
	for i, off := range offsets {
		if off >= 0 {
			return i
		}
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
