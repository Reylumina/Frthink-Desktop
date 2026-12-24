package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// iconAnchorSpark marks the continuation anchor with the same four-point
// spark as the rest of the AI-facing surfaces.
var iconAnchorSpark = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="currentColor" d="M12 2.8c.5 4.6 3.7 7.8 8.2 8.2-4.5.4-7.7 3.6-8.2 8.2-.5-4.6-3.7-7.8-8.2-8.2 4.5-.4 7.7-3.6 8.2-8.2Z"/></svg>`))

// manuscriptEditor renders the shared manuscript editor with a visible
// continuation-anchor marker. The marker is cached per editor version and
// anchor value, so ordinary frames do not rescan the text.
func (a *App) manuscriptEditor(s *Session) ui.Element {
	byteOffset, visible := s.continuationAnchorMarker()
	view := editor.View(s.EditorState)
	if !visible {
		return view
	}
	return view.DrawOver(func(painter *ui.Painter, box ui.Rect) {
		caret, ok := s.EditorState.Rect(byteOffset)
		if !ok {
			return
		}
		paintContinuationAnchor(painter, box, caret, deskPalette(painter.Theme()))
	})
}

// continuationAnchorMarker maps the absolute manuscript anchor to the current
// editor window. An anchor on an unloaded earlier page reports invisible rather
// than being clamped onto the wrong paragraph.
func (s *Session) continuationAnchorMarker() (byteOffset int, visible bool) {
	anchor := s.Payload.ContinuationAnchor
	if anchor == nil {
		return 0, false
	}
	start := s.manuscriptOffset()
	version := s.Editor.Version()
	if s.anchorMarkComputed && s.anchorMarkVersion == version &&
		s.anchorMarkAnchor == *anchor && s.anchorMarkStart == start {
		return s.anchorMarkByte, s.anchorMarkVisible
	}
	s.recomputeContinuationAnchor(*anchor, start, version)
	return s.anchorMarkByte, s.anchorMarkVisible
}

func (s *Session) recomputeContinuationAnchor(anchor, start int, version uint64) {
	text := s.Editor.String()
	relative := anchor - start
	s.anchorMarkByte = 0
	s.anchorMarkVisible = false
	if relative >= 0 && relative <= utf16Length(text) {
		s.anchorMarkByte = byteOffsetForUTF16(text, relative)
		s.anchorMarkVisible = true
	}
	s.anchorMarkVersion = version
	s.anchorMarkAnchor = anchor
	s.anchorMarkStart = start
	s.anchorMarkComputed = true
}

const continuationAnchorSize float32 = 18

func paintContinuationAnchor(painter *ui.Painter, box, caret ui.Rect, p palette) {
	if caret.H <= 0 || caret.Y+caret.H < 0 || caret.Y > box.H {
		return
	}
	// editor.GutterMarks draw on the left and only offer status icons, so the
	// continuation anchor stays in the right page inset, level with its row.
	x := box.X + box.W + Space3
	y := box.Y + caret.Y + caret.H/2
	painter.Icon(iconAnchorSpark, ui.Rect{
		X: x - continuationAnchorSize/2,
		Y: y - continuationAnchorSize/2,
		W: continuationAnchorSize,
		H: continuationAnchorSize,
	}, p.Accent)
}
