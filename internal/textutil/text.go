// Package textutil holds pure text formatting shared by UI and storage code.
package textutil

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Preview flattens line breaks into Chinese semicolons and clips the result to
// limit runes, appending an ellipsis when content was dropped. A non-positive
// limit returns an empty string.
func Preview(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if !strings.ContainsAny(text, "\r\n") {
		return TruncateRunes(text, limit)
	}
	var out strings.Builder
	runes := 0
	for part := range strings.FieldsFuncSeq(text, func(r rune) bool { return r == '\r' || r == '\n' }) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if runes > 0 {
			if runes >= limit {
				return out.String() + "…"
			}
			out.WriteString("；")
			runes++
		}
		clipped, truncated := clipRunes(part, limit-runes)
		out.WriteString(clipped)
		runes += utf8.RuneCountInString(clipped)
		if truncated {
			return out.String() + "…"
		}
	}
	return out.String()
}

// InlinePreview collapses runs of Unicode whitespace to single spaces and
// clips the result to limit runes, appending an ellipsis when content was
// dropped. A non-positive limit returns an empty string.
func InlinePreview(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	var out strings.Builder
	runes := 0
	for field := range strings.FieldsSeq(text) {
		if runes > 0 {
			if runes+1 >= limit {
				return out.String() + "…"
			}
			out.WriteByte(' ')
			runes++
		}
		clipped, truncated := clipRunes(field, limit-runes)
		out.WriteString(clipped)
		runes += utf8.RuneCountInString(clipped)
		if truncated {
			return out.String() + "…"
		}
	}
	return out.String()
}

// SplitList splits comma, semicolon and newline separated values into trimmed,
// non-empty entries.
func SplitList(text string) []string {
	parts := strings.FieldsFuncSeq(text, func(r rune) bool {
		return strings.ContainsRune(",，;；\n", r)
	})
	out := make([]string, 0)
	for part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// FormatCount formats a character count with a 万 suffix at ten thousand.
func FormatCount(n int) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1f 万", float64(n)/10000)
	}
	return strconv.Itoa(n)
}

var markdownBlockPrefixes = []string{"#", ">", "```", "|", "- ", "* ", "+ ", "---", "***", "___"}

// IsMarkdownBlockLine reports whether a trimmed line opens a Markdown block
// and must skip body first-line indentation.
func IsMarkdownBlockLine(trimmed string) bool {
	if slices.ContainsFunc(markdownBlockPrefixes, func(prefix string) bool {
		return strings.HasPrefix(trimmed, prefix)
	}) {
		return true
	}
	marker := strings.IndexFunc(trimmed, func(r rune) bool { return r < '0' || r > '9' })
	if marker <= 0 {
		return false
	}
	rest := trimmed[marker:]
	return strings.HasPrefix(rest, ". ") || strings.HasPrefix(rest, ") ")
}

// ShouldIndent reports whether a line takes the reader's body indentation.
func ShouldIndent(text string) bool {
	trimmed := strings.TrimSpace(text)
	return trimmed != "" && !IsMarkdownBlockLine(trimmed)
}

// Indent adds classic Chinese two-em first-line indentation ("\u3000\u3000")
// to every body paragraph line, normalizing existing leading spaces/tabs and
// skipping empty lines and Markdown structural lines.
func Indent(text string) string {
	if text == "" {
		return text
	}
	lines := strings.Split(text, "\n")
	changed := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		indented := trimmed
		if ShouldIndent(trimmed) {
			indented = "\u3000\u3000" + trimmed
		}
		if indented != line {
			lines[i] = indented
			changed = true
		}
	}
	if !changed {
		return text
	}
	return strings.Join(lines, "\n")
}

// HeadRunes returns at most the first maxRunes runes of s.
func HeadRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	clipped, _ := clipRunes(s, maxRunes)
	return clipped
}

// TailRunes returns at most the last maxRunes runes of s.
func TailRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	start := len(s)
	for range maxRunes {
		if start == 0 {
			break
		}
		_, size := utf8.DecodeLastRuneInString(s[:start])
		start -= size
	}
	return s[start:]
}

// TruncateRunes returns the first maxRunes runes of s, appending an ellipsis
// when content was dropped. A non-positive limit returns an empty string.
func TruncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	clipped, truncated := clipRunes(s, maxRunes)
	if truncated {
		return clipped + "…"
	}
	return clipped
}

func clipRunes(text string, limit int) (string, bool) {
	runes := 0
	for offset := range text {
		if runes == limit {
			return text[:offset], true
		}
		runes++
	}
	return text, false
}
