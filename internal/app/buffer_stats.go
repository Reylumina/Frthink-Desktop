package app

import (
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"
)

// bufferStats caches the text-derived facts the writer, reader and
// translation pages need every frame. Everything here is computed from a
// zero-copy Snapshot so a steady frame never concatenates the whole buffer.
type bufferStats struct {
	version       uint64
	valid         bool
	runes         int
	units         int
	hasLineIndent bool
	nonEmpty      bool
}

// scanSnapshotRunes visits each rune of snap without allocating or joining
// chunks. Rope leaves usually end on rune boundaries, but carry handles a
// multi-byte rune split across two chunks.
func scanSnapshotRunes(snap editor.Snapshot, fn func(rune) bool) {
	if snap.Len() == 0 {
		return
	}
	var carry [utf8.UTFMax]byte
	carryLen := 0
	snap.Chunks(0, snap.Len(), func(chunk string) bool {
		for len(chunk) > 0 || carryLen > 0 {
			if carryLen > 0 {
				for carryLen < utf8.UTFMax && len(chunk) > 0 && !utf8.FullRune(carry[:carryLen]) {
					carry[carryLen] = chunk[0]
					carryLen++
					chunk = chunk[1:]
				}
				if !utf8.FullRune(carry[:carryLen]) {
					return true
				}
				r, size := utf8.DecodeRune(carry[:carryLen])
				if size < carryLen {
					copy(carry[:], carry[size:carryLen])
					carryLen -= size
				} else {
					carryLen = 0
				}
				if !fn(r) {
					return false
				}
				continue
			}
			r, size := utf8.DecodeRuneInString(chunk)
			if r == utf8.RuneError && size == 1 && !utf8.FullRuneInString(chunk) {
				carryLen = copy(carry[:], chunk)
				return true
			}
			if !fn(r) {
				return false
			}
			chunk = chunk[size:]
		}
		return true
	})
}

func computeBufferStats(snap editor.Snapshot) bufferStats {
	stats := bufferStats{version: snap.Version(), valid: true}
	if snap.Len() == 0 {
		return stats
	}
	atLineStart := true
	scanSnapshotRunes(snap, func(r rune) bool {
		stats.runes++
		if r > 0xFFFF {
			stats.units += 2
		} else {
			stats.units++
		}
		if !stats.nonEmpty && !unicode.IsSpace(r) {
			stats.nonEmpty = true
		}
		if atLineStart && !stats.hasLineIndent && (r == ' ' || r == '\t' || r == '\u3000') {
			stats.hasLineIndent = true
		}
		atLineStart = r == '\n'
		return true
	})
	return stats
}

func (s *Session) editorBufferStats() bufferStats {
	if s == nil || s.Editor == nil {
		return bufferStats{valid: true}
	}
	version := s.Editor.Version()
	if s.editorStats.valid && s.editorStats.version == version {
		return s.editorStats
	}
	s.editorStats = computeBufferStats(s.Editor.Snapshot())
	return s.editorStats
}

func (s *Session) sourceBufferStats() bufferStats {
	if s == nil || s.SourceEditor == nil {
		return bufferStats{valid: true}
	}
	version := s.SourceEditor.Version()
	if s.sourceStats.valid && s.sourceStats.version == version {
		return s.sourceStats
	}
	s.sourceStats = computeBufferStats(s.SourceEditor.Snapshot())
	return s.sourceStats
}

func editorRuneCount(s *Session) int {
	return s.editorBufferStats().runes
}

func editorHasLineIndent(s *Session) bool {
	return s.editorBufferStats().hasLineIndent
}

func sourceRuneCount(s *Session) int {
	return s.sourceBufferStats().runes
}

func sourceNonEmpty(s *Session) bool {
	if s == nil || s.SourceEditor == nil {
		return false
	}
	return s.sourceBufferStats().nonEmpty
}
