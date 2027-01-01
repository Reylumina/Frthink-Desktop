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
	matcher := forbiddenMatcher{text: text, normText: normalizeForbidden(text)}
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
		if hit, ok := matcher.match(word); ok {
			hits = append(hits, hit)
		}
	}
	return hits
}

type forbiddenMatcher struct {
	text     string
	normText string
}

func (m forbiddenMatcher) match(word string) (ForbiddenHit, bool) {
	if strings.Contains(m.text, word) {
		return ForbiddenHit{Word: word, Kind: "exact", Match: word}, true
	}
	normWord := normalizeForbidden(word)
	if normWord != "" && strings.Contains(m.normText, normWord) {
		return ForbiddenHit{Word: word, Kind: "normalized", Match: normWord}, true
	}
	if match := matchFuzzyForbidden(m.text, normWord); match != "" {
		return ForbiddenHit{Word: word, Kind: "fuzzy", Match: match}, true
	}
	return ForbiddenHit{}, false
}

func matchFuzzyForbidden(text, normWord string) string {
	runes := []rune(normWord)
	if len(runes) < 3 {
		return ""
	}
	re, err := regexp.Compile(forbiddenFuzzyPattern(runes))
	if err != nil {
		return ""
	}
	return re.FindString(text)
}

func forbiddenFuzzyPattern(runes []rune) string {
	parts := make([]string, len(runes))
	for i, r := range runes {
		parts[i] = regexp.QuoteMeta(string(r))
	}
	return strings.Join(parts, `.{0,1}`)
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

	spans, rejected := collectEditSpans(draft, edits)
	if len(spans) == 0 {
		return draft, 0, rejected
	}
	if sortSpansAndCheckOverlap(spans) {
		return draft, 0, len(edits)
	}
	candidate := applyEditSpans(draft, spans)
	if strings.TrimSpace(candidate) == "" {
		return draft, 0, len(edits)
	}
	if exceedsNetDeletionLimit(draft, candidate) {
		return draft, 0, len(edits)
	}
	return candidate, len(spans), rejected
}

type editDisposition int

const (
	editAccepted editDisposition = iota
	editRejected
	editIgnored
)

func collectEditSpans(draft string, edits []Edit) ([]spanEdit, int) {
	spans := make([]spanEdit, 0, len(edits))
	rejected := 0
	for _, edit := range edits {
		span, disposition := buildEditSpan(draft, edit)
		switch disposition {
		case editAccepted:
			spans = append(spans, span)
		case editRejected:
			rejected++
		case editIgnored:
		}
	}
	return spans, rejected
}

func buildEditSpan(draft string, edit Edit) (spanEdit, editDisposition) {
	if edit.Old == "" {
		return spanEdit{}, editRejected
	}
	if strings.ContainsAny(edit.Old, "\r\n") || strings.ContainsAny(edit.New, "\r\n") {
		return spanEdit{}, editRejected
	}
	if utf8.RuneCountInString(edit.Old) > MaxEditRunes || utf8.RuneCountInString(edit.New) > MaxEditRunes {
		return spanEdit{}, editRejected
	}
	idx := strings.Index(draft, edit.Old)
	if idx < 0 {
		return spanEdit{}, editRejected
	}
	// Must appear strictly once.
	if strings.Contains(draft[idx+len(edit.Old):], edit.Old) {
		return spanEdit{}, editRejected
	}
	if isLeadingWoRepeat(draft, idx, edit.New) {
		return spanEdit{}, editIgnored
	}
	return spanEdit{start: idx, end: idx + len(edit.Old), repl: edit.New}, editAccepted
}

func sortSpansAndCheckOverlap(spans []spanEdit) bool {
	slices.SortFunc(spans, func(a, b spanEdit) int {
		return a.start - b.start
	})
	for i := 1; i < len(spans); i++ {
		if spans[i].start < spans[i-1].end {
			return true
		}
	}
	return false
}

func applyEditSpans(draft string, spans []spanEdit) string {
	var b strings.Builder
	cursor := 0
	for _, sp := range spans {
		b.WriteString(draft[cursor:sp.start])
		b.WriteString(sp.repl)
		cursor = sp.end
	}
	b.WriteString(draft[cursor:])
	return b.String()
}

func exceedsNetDeletionLimit(draft, candidate string) bool {
	draftRunes := utf8.RuneCountInString(draft)
	candRunes := utf8.RuneCountInString(candidate)
	maxDelete := (draftRunes * MaxNetDeletionPct) / 100
	return draftRunes-candRunes > maxDelete
}
