package models

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// MaxTranslationGlossaryTermRunes is the maximum rune count allowed for
	// either side (source or target) of a translation glossary entry.
	MaxTranslationGlossaryTermRunes = 64
	// MaxTranslationGlossaryHitsPerSegment caps how many matched glossary entries
	// are injected into one translation segment request.
	MaxTranslationGlossaryHitsPerSegment = 16
)

// TranslationGlossaryEntry defines one per-book source-to-target terminology
// rule used during translation.
type TranslationGlossaryEntry struct {
	ID      string `json:"id,omitempty"`
	Source  string `json:"source"`
	Target  string `json:"target"`
	Enabled *bool  `json:"enabled,omitempty"`
}

// IsEnabled defaults to true when Enabled is nil so zero-value literals and
// legacy JSON entries without an explicit flag stay active.
func (e TranslationGlossaryEntry) IsEnabled() bool {
	return e.Enabled == nil || *e.Enabled
}

// NewTranslationGlossaryEntry constructs an enabled glossary entry with a fresh
// ID and trimmed source/target text.
func NewTranslationGlossaryEntry(source, target string) TranslationGlossaryEntry {
	return TranslationGlossaryEntry{
		ID:      NewID(),
		Source:  strings.TrimSpace(source),
		Target:  strings.TrimSpace(target),
		Enabled: new(true),
	}
}

// ValidateTranslationGlossaryTerm checks a single source or target term against
// the v0.8.405 glossary rules (non-empty, <= 64 runes, no ISO control chars).
// It returns the trimmed text and a user-facing error message when invalid.
func ValidateTranslationGlossaryTerm(raw, emptyMsg, tooLongMsg string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", emptyMsg
	}
	if utf8.RuneCountInString(trimmed) > MaxTranslationGlossaryTermRunes {
		return "", tooLongMsg
	}
	if containsControlRune(trimmed) {
		return "", "词条不能包含控制字符"
	}
	return trimmed, ""
}

// NormalizeTranslationGlossary trims whitespace, drops disabled or invalid
// entries (empty side, > 64 runes on either side, or control characters), and
// deduplicates by source keeping the first valid entry in original order.
func NormalizeTranslationGlossary(entries []TranslationGlossaryEntry) []TranslationGlossaryEntry {
	if len(entries) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(entries))
	out := make([]TranslationGlossaryEntry, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsEnabled() {
			continue
		}
		source, srcErr := ValidateTranslationGlossaryTerm(entry.Source, "empty", "too_long")
		target, dstErr := ValidateTranslationGlossaryTerm(entry.Target, "empty", "too_long")
		if srcErr != "" || dstErr != "" {
			continue
		}
		if _, dup := seen[source]; dup {
			continue
		}
		seen[source] = struct{}{}
		out = append(out, TranslationGlossaryEntry{
			ID:      entry.ID,
			Source:  source,
			Target:  target,
			Enabled: clonePtr(entry.Enabled),
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// MatchTranslationGlossary returns up to limit normalized glossary entries
// whose Source appears in segmentText, preserving glossary order. A limit <= 0
// defaults to MaxTranslationGlossaryHitsPerSegment (16).
func MatchTranslationGlossary(entries []TranslationGlossaryEntry, segmentText string, limit int) []TranslationGlossaryEntry {
	if segmentText == "" || len(entries) == 0 {
		return nil
	}
	if limit <= 0 {
		limit = MaxTranslationGlossaryHitsPerSegment
	}
	normalized := NormalizeTranslationGlossary(entries)
	if len(normalized) == 0 {
		return nil
	}
	hits := make([]TranslationGlossaryEntry, 0, min(limit, len(normalized)))
	for _, entry := range normalized {
		if !strings.Contains(segmentText, entry.Source) {
			continue
		}
		hits = append(hits, entry)
		if len(hits) >= limit {
			break
		}
	}
	if len(hits) == 0 {
		return nil
	}
	return hits
}

// ParseTranslationGlossaryText parses Android v0.8.405's newline-delimited
// "source=target" glossary string, splitting on the first '=' per line.
func ParseTranslationGlossaryText(raw string) []TranslationGlossaryEntry {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var entries []TranslationGlossaryEntry
	for line := range strings.SplitSeq(raw, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" {
			continue
		}
		source, target, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		entries = append(entries, TranslationGlossaryEntry{
			Source: source,
			Target: target,
		})
	}
	return NormalizeTranslationGlossary(entries)
}

// CloneTranslationGlossary deep-copies glossary entries and their Enabled flags.
func CloneTranslationGlossary(src []TranslationGlossaryEntry) []TranslationGlossaryEntry {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].Enabled = clonePtr(src[i].Enabled)
	}
	return out
}

func containsControlRune(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}
