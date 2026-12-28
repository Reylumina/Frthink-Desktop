package app

import (
	"fmt"
	"strings"
	"unicode"
)

type textMatch struct {
	Start int
	End   int
}

// findTextMatches returns non-overlapping rune ranges for query in text.
func findTextMatches(text, query string, caseSensitive bool) []textMatch {
	if text == "" || query == "" {
		return nil
	}
	runes := []rune(text)
	needle := []rune(query)
	if len(needle) > len(runes) {
		return nil
	}
	matches := make([]textMatch, 0, 4)
	for i := 0; i <= len(runes)-len(needle); {
		matched := true
		if caseSensitive {
			for j := range needle {
				if runes[i+j] != needle[j] {
					matched = false
					break
				}
			}
		} else {
			for j := range needle {
				if !equalFold(runes[i+j], needle[j]) {
					matched = false
					break
				}
			}
		}
		if matched {
			matches = append(matches, textMatch{Start: i, End: i + len(needle)})
			i += len(needle)
			continue
		}
		i++
	}
	return matches
}

func equalFold(a, b rune) bool {
	if a == b {
		return true
	}
	for r := unicode.SimpleFold(a); r != a; r = unicode.SimpleFold(r) {
		if r == b {
			return true
		}
	}
	return false
}

type matchCursor struct {
	matches      []textMatch
	current      int
	anchor       int
	version      uint64
	matchedQuery string
	matchedCase  bool
	scanned      bool
}

func (m *matchCursor) scan(text string, version uint64, query string, caseSensitive bool, anchor int) {
	m.matches = findTextMatches(text, query, caseSensitive)
	m.version = version
	m.matchedQuery = query
	m.matchedCase = caseSensitive
	m.scanned = true
	m.current = -1
	for i, match := range m.matches {
		if match.Start >= anchor {
			m.current = i
			return
		}
	}
	if len(m.matches) > 0 {
		m.current = 0
	}
}

func (m *matchCursor) currentAnchor(fallback int) int {
	if m.current >= 0 && m.current < len(m.matches) {
		return m.matches[m.current].Start
	}
	return fallback
}

func (m *matchCursor) currentMatch() (textMatch, bool) {
	if m.current < 0 || m.current >= len(m.matches) {
		return textMatch{}, false
	}
	return m.matches[m.current], true
}

func (m *matchCursor) currentEdit(totalRunes int, replacement string) (textEdit, bool) {
	match, ok := m.currentMatch()
	if !ok || match.Start < 0 || match.End > totalRunes || match.Start > match.End {
		return textEdit{}, false
	}
	return textEdit{Start: match.Start, End: match.End, Text: replacement}, true
}

func (m *matchCursor) advance(delta int) bool {
	count := len(m.matches)
	switch {
	case count == 0:
		m.current = -1
	case m.current < 0 || m.current >= count:
		m.current = 0
	default:
		m.current = (m.current + delta + count) % count
	}
	return m.current >= 0
}

func (m *matchCursor) statusLabel() string {
	switch {
	case m.matchedQuery == "":
		return ""
	case len(m.matches) == 0:
		return "无匹配"
	default:
		current := min(max(m.current, 0), len(m.matches)-1)
		return fmt.Sprintf("第 %d / %d 处", current+1, len(m.matches))
	}
}

func replacementEdits(matches []textMatch, replacement string) []textEdit {
	edits := make([]textEdit, len(matches))
	for i, match := range matches {
		edits[i] = textEdit{Start: match.Start, End: match.End, Text: replacement}
	}
	return edits
}

// replaceAllText replaces every non-overlapping match in one pass and reports
// how many matches were replaced.
func replaceAllText(text, query, replacement string, caseSensitive bool) (string, int) {
	matches := findTextMatches(text, query, caseSensitive)
	if len(matches) == 0 {
		return text, 0
	}
	runes := []rune(text)
	var out strings.Builder
	out.Grow(len(text))
	last := 0
	for _, edit := range replacementEdits(matches, replacement) {
		out.WriteString(string(runes[last:edit.Start]))
		out.WriteString(edit.Text)
		last = edit.End
	}
	out.WriteString(string(runes[last:]))
	return out.String(), len(matches)
}
