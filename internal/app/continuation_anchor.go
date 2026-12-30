package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// iconAnchorSpark marks the continuation anchor with the same four-point
// spark as the rest of the AI-facing surfaces.
var iconAnchorSpark = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="currentColor" d="M12 2.8c.5 4.6 3.7 7.8 8.2 8.2-4.5.4-7.7 3.6-8.2 8.2-.5-4.6-3.7-7.8-8.2-8.2 4.5-.4 7.7-3.6 8.2-8.2Z"/></svg>`))

// continuationAnchorMarker maps the absolute UTF-16 manuscript anchor to the
// current manuscript window's rune offsets. An anchor on an unloaded earlier page
// reports invisible rather than being clamped onto the wrong paragraph.
func (s *Session) continuationAnchorMarker() (runeOffset int, visible bool) {
	if s == nil || s.Body == nil {
		return 0, false
	}
	anchor := s.Payload.ContinuationAnchor
	if anchor == nil {
		return 0, false
	}
	start := s.manuscriptOffset()
	version := s.Body.Version()
	r := s.reader
	if r.anchorMarkComputed && r.anchorMarkVersion == version &&
		r.anchorMarkAnchor == *anchor && r.anchorMarkStart == start {
		return r.anchorMarkRune, r.anchorMarkVisible
	}
	s.recomputeContinuationAnchor(*anchor, start, version)
	return r.anchorMarkRune, r.anchorMarkVisible
}

func (s *Session) recomputeContinuationAnchor(anchor, start int, version uint64) {
	r := s.reader
	text := s.Body.String()
	relative := anchor - start
	r.anchorMarkRune = 0
	r.anchorMarkVisible = false
	if relative >= 0 && relative <= models.UTF16Length(text) {
		r.anchorMarkRune = runeOffsetForUTF16(text, relative)
		r.anchorMarkVisible = true
	}
	r.anchorMarkVersion = version
	r.anchorMarkAnchor = anchor
	r.anchorMarkStart = start
	r.anchorMarkComputed = true
}

// drawContinuationAnchor paints the spark in the right page inset beside the
// anchor's paragraph. richtext exposes paragraph boxes rather than arbitrary
// rune rectangles, so a wrapped paragraph anchors to its first visible line.
func (s *Session) drawContinuationAnchor(painter *ui.Painter, box ui.Rect, lineHeight float32) {
	offset, visible := s.continuationAnchorMarker()
	if !visible {
		return
	}
	paragraphStart, _ := s.Body.Snapshot().ParagraphRange(offset)
	for _, para := range s.Body.VisibleParagraphs() {
		if para.Start != paragraphStart {
			continue
		}
		height := min(para.Height, lineHeight)
		if height <= 0 {
			height = lineHeight
		}
		paintContinuationAnchor(painter, box, box.Y+para.Top+height/2, deskPalette(painter.Theme()))
		return
	}
}

const continuationAnchorSize float32 = 18

func paintContinuationAnchor(painter *ui.Painter, box ui.Rect, y float32, p palette) {
	if y < box.Y || y > box.Y+box.H {
		return
	}
	// The marker stays in the page's right inset, level with its line.
	x := box.X + box.W + Space3
	painter.Icon(iconAnchorSpark, ui.Rect{
		X: x - continuationAnchorSize/2,
		Y: y - continuationAnchorSize/2,
		W: continuationAnchorSize,
		H: continuationAnchorSize,
	}, p.Accent)
}
