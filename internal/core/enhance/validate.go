package enhance

import (
	jsonv2 "encoding/json/v2"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	// MaxEditsPerRound caps the number of JSON edits accepted in one revision round.
	MaxEditsPerRound = 8
	// MaxEditRunes caps the rune length of each old/new edit span.
	MaxEditRunes = 160
	// MaxNetDeletionPct caps the net character deletion percentage per round.
	MaxNetDeletionPct = 15
	// minRepeatPrefixRunes enables the v0.8.405 leading-"我" repeat guard.
	minRepeatPrefixRunes = 9
)

var forbiddenSeparatorRe = regexp.MustCompile(`[\s，。！？、；：“”‘’"'（）()【】\[\]—…·\-]+`)

func normalizeForbidden(text string) string {
	return forbiddenSeparatorRe.ReplaceAllString(text, "")
}

// ScanForbidden runs the v0.8.405 exact, normalized, and fuzzy forbidden-word
// prescan on text. Words with length >= 3 also match with up to 1 intervening
// character between runes.
func ScanForbidden(text string, words []string) []ForbiddenHit {
	if text == "" || len(words) == 0 {
		return nil
	}
	normText := normalizeForbidden(text)
	seen := make(map[string]struct{}, len(words))
	var hits []ForbiddenHit

	for _, rawWord := range words {
		word := strings.TrimSpace(rawWord)
		if word == "" {
			continue
		}
		if _, dup := seen[word]; dup {
			continue
		}
		seen[word] = struct{}{}

		if strings.Contains(text, word) {
			hits = append(hits, ForbiddenHit{Word: word, Kind: "exact", Match: word})
			continue
		}
		normWord := normalizeForbidden(word)
		if normWord != "" && strings.Contains(normText, normWord) {
			hits = append(hits, ForbiddenHit{Word: word, Kind: "normalized", Match: normWord})
			continue
		}
		runes := []rune(normWord)
		if len(runes) >= 3 {
			parts := make([]string, len(runes))
			for i, r := range runes {
				parts[i] = regexp.QuoteMeta(string(r))
			}
			pattern := strings.Join(parts, `.{0,1}`)
			if re, err := regexp.Compile(pattern); err == nil {
				if match := re.FindString(text); match != "" {
					hits = append(hits, ForbiddenHit{Word: word, Kind: "fuzzy", Match: match})
				}
			}
		}
	}
	return hits
}

func stripCodeFence(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "```") {
		return trimmed
	}
	lines := strings.Split(trimmed, "\n")
	if len(lines) < 2 {
		return trimmed
	}
	start := 1
	end := len(lines)
	for i := range slices.Backward(lines[start:]) {
		if strings.TrimSpace(lines[start+i]) == "```" {
			end = start + i
			break
		}
	}
	return strings.TrimSpace(strings.Join(lines[start:end], "\n"))
}

func parseEditsJSON(rawJSON string) ([]Edit, bool) {
	cleaned := stripCodeFence(rawJSON)
	if cleaned == "" {
		return nil, false
	}
	// If the model wrapped prose around the array, extract the outermost [...] slice.
	if !strings.HasPrefix(cleaned, "[") {
		start := strings.Index(cleaned, "[")
		end := strings.LastIndex(cleaned, "]")
		if start < 0 || end <= start {
			return nil, false
		}
		cleaned = cleaned[start : end+1]
	}
	var edits []Edit
	if err := jsonv2.Unmarshal([]byte(cleaned), &edits); err != nil {
		return nil, false
	}
	return edits, true
}

func trimSentenceEndPunct(s string) string {
	return strings.TrimRight(s, "。！？")
}

// isLeadingWoRepeat implements the v0.8.405 "我" repeat-prefix guard.
func isLeadingWoRepeat(draft string, matchStart int, replacement string) bool {
	trimmedNew := trimSentenceEndPunct(strings.TrimPrefix(replacement, "我"))
	if utf8.RuneCountInString(trimmedNew) < minRepeatPrefixRunes {
		return false
	}
	before := trimSentenceEndPunct(draft[:matchStart])
	return strings.HasSuffix(before, trimmedNew)
}

type spanEdit struct {
	start int
	end   int
	repl  string
}

// ParseAndApplyEdits parses a strict JSON array of [{old,new}] edits (with
// optional markdown fence stripping) and enforces v0.8.405 safety limits:
// max 8 edits, each <= 160 runes, no newlines, exact single-occurrence match,
// no overlapping spans, non-empty result, net deletion <= 15% of draft runes,
// and leading-"我" repeat guard.
//
// When a batch violates global limits (>8 edits, overlapping spans, empty
// result, excessive deletion, or invalid JSON), the original draft is returned
// unchanged and rejected reflects the rejected count.
func ParseAndApplyEdits(draft, rawJSON string) (revised string, applied int, rejected int) {
	if draft == "" {
		return draft, 0, 0
	}
	edits, ok := parseEditsJSON(rawJSON)
	if !ok {
		return draft, 0, 1
	}
	if len(edits) == 0 {
		return draft, 0, 0
	}
	if len(edits) > MaxEditsPerRound {
		return draft, 0, len(edits)
	}

	spans := make([]spanEdit, 0, len(edits))
	for _, edit := range edits {
		if edit.Old == "" {
			rejected++
			continue
		}
		if strings.ContainsAny(edit.Old, "\r\n") || strings.ContainsAny(edit.New, "\r\n") {
			rejected++
			continue
		}
		if utf8.RuneCountInString(edit.Old) > MaxEditRunes || utf8.RuneCountInString(edit.New) > MaxEditRunes {
			rejected++
			continue
		}
		idx := strings.Index(draft, edit.Old)
		if idx < 0 {
			rejected++
			continue
		}
		// Must appear strictly once.
		if strings.Contains(draft[idx+len(edit.Old):], edit.Old) {
			rejected++
			continue
		}
		if isLeadingWoRepeat(draft, idx, edit.New) {
			continue
		}
		spans = append(spans, spanEdit{
			start: idx,
			end:   idx + len(edit.Old),
			repl:  edit.New,
		})
	}

	if len(spans) == 0 {
		return draft, 0, rejected
	}

	slices.SortFunc(spans, func(a, b spanEdit) int {
		return a.start - b.start
	})
	for i := 1; i < len(spans); i++ {
		if spans[i].start < spans[i-1].end {
			return draft, 0, len(edits)
		}
	}

	var b strings.Builder
	cursor := 0
	for _, sp := range spans {
		b.WriteString(draft[cursor:sp.start])
		b.WriteString(sp.repl)
		cursor = sp.end
	}
	b.WriteString(draft[cursor:])
	candidate := b.String()

	if strings.TrimSpace(candidate) == "" {
		return draft, 0, len(edits)
	}
	draftRunes := utf8.RuneCountInString(draft)
	candRunes := utf8.RuneCountInString(candidate)
	maxDelete := (draftRunes * MaxNetDeletionPct) / 100
	if draftRunes-candRunes > maxDelete {
		return draft, 0, len(edits)
	}
	return candidate, len(spans), rejected
}
