package app

import (
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// manuscriptScrollPercent returns the editor's vertical scroll position in [0, 100].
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
	return min(max(float64(first)/float64(denom)*100, 0), 100), true
}

// positionManuscriptInitially queues a single post-layout scroll once per
// session: ContinuationAnchor when pinned, otherwise the end of the manuscript.
func positionManuscriptInitially(s *Session, state *findState) {
	if !state.initialPositioned && s.EditorState != nil && s.Editor != nil {
		state.initialPositioned = true
		if state.pendingLocation < 0 && s.EditorState.Selection().Head == 0 {
			if text := s.Editor.String(); text != "" {
				state.pendingScrollByte = resolveInitialManuscriptByte(s, text)
			}
		}
	}
	if state.pendingScrollByte < 0 {
		return
	}
	ui.AfterFrame(func() {
		if state.pendingScrollByte < 0 || s.EditorState == nil || s.Editor == nil {
			return
		}
		target := state.pendingScrollByte
		state.pendingScrollByte = -1
		scrollEditorToByte(s, target)
	})
}

func resolveInitialManuscriptByte(s *Session, text string) int {
	if s.Payload.ContinuationAnchor != nil {
		if b, ok := utf16InWindowByteOffset(text, s.manuscriptOffset(), *s.Payload.ContinuationAnchor); ok {
			return b
		}
	}
	return len(text)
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
	state := findStateFor(s)
	state.pendingScrollByte = -1
	offsets := s.chapterByteOffsets()
	if index < len(offsets) && offsets[index] >= 0 {
		scrollEditorToByte(s, offsets[index])
		s.Payload.ReaderOffset = chapters[index].Location
		a.Invalidate()
		return
	}
	state.pendingLocation = chapters[index].Location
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
