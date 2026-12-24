package app

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type textMatch struct {
	Start int
	End   int
}

type textEdit struct {
	Start int
	End   int
	Text  string
}

// findTextMatches returns non-overlapping byte ranges for query in text.
func findTextMatches(text, query string, caseSensitive bool) []textMatch {
	if text == "" || query == "" {
		return nil
	}
	if !caseSensitive {
		return findFoldedMatches(text, query)
	}
	if len(query) > len(text) {
		return nil
	}
	matches := make([]textMatch, 0, 4)
	for from := 0; from < len(text); {
		at := strings.Index(text[from:], query)
		if at < 0 {
			return matches
		}
		start := from + at
		end := start + len(query)
		matches = append(matches, textMatch{Start: start, End: end})
		from = end
	}
	return matches
}

func findFoldedMatches(text, query string) []textMatch {
	if query == "" {
		return nil
	}
	queryRunes := []rune(query)
	first := queryRunes[0]
	count := utf8.RuneCountInString(text)
	runes := make([]rune, 0, count)
	starts := make([]int, 0, count)
	for at, r := range text {
		starts = append(starts, at)
		runes = append(runes, r)
	}
	if len(runes) < len(queryRunes) {
		return nil
	}
	matches := make([]textMatch, 0, 4)
	for i := 0; i <= len(runes)-len(queryRunes); {
		matched := equalFold(runes[i], first)
		for j := 1; matched && j < len(queryRunes); j++ {
			matched = equalFold(runes[i+j], queryRunes[j])
		}
		if matched {
			end := len(text)
			if i+len(queryRunes) < len(starts) {
				end = starts[i+len(queryRunes)]
			}
			matches = append(matches, textMatch{Start: starts[i], End: end})
			i += len(queryRunes)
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

func (m *matchCursor) currentEdit(text, replacement string) (textEdit, bool) {
	match, ok := m.currentMatch()
	if !ok || match.Start < 0 || match.End > len(text) || match.Start > match.End {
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
	var out strings.Builder
	out.Grow(len(text))
	last := 0
	for _, edit := range replacementEdits(matches, replacement) {
		out.WriteString(text[last:edit.Start])
		out.WriteString(edit.Text)
		last = edit.End
	}
	out.WriteString(text[last:])
	return out.String(), len(matches)
}
