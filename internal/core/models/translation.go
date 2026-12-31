package models

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// PlannedTranslation is one translation unit. Hash is the cache key, so an
// unchanged sentence keeps its translation after surrounding text moves.
type PlannedTranslation struct {
	Index int
	Text  string
	Hash  string
}

// ManagedTranslationSegment is one translated chunk returned by a PC Core
// managed translation task.
type ManagedTranslationSegment struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
}

// ManagedTranslationTask is the snapshot of a PC Core hosted translation task.
type ManagedTranslationTask struct {
	ID         string                      `json:"id,omitempty"`
	ClientID   string                      `json:"client_id"`
	ProjectID  string                      `json:"project_id"`
	Target     string                      `json:"target"`
	SourceHash string                      `json:"source_hash"`
	Model      string                      `json:"model"`
	Status     string                      `json:"status"`
	Completed  int                         `json:"completed"`
	Total      int                         `json:"total"`
	Error      string                      `json:"error"`
	Segments   []ManagedTranslationSegment `json:"segments"`
}

const (
	translationMaxSegmentRunes = 600
	translationMinSegmentRunes = 40
	// translationMaxBreakSlack is how far past the cap a unit may run before it is
	// cut at a character that is not a clause boundary. It only applies to text
	// with no punctuation or spaces for that distance, which would otherwise
	// become a single enormous unit.
	translationMaxBreakSlack = 120
)

var translationSentenceEnders = map[rune]bool{
	'。': true, '！': true, '？': true, '…': true, '；': true,
	'.': true, '!': true, '?': true, ';': true,
}

var translationTrailingClosers = map[rune]bool{
	'”': true, '’': true, '」': true, '』': true, '）': true, ')': true,
	'》': true, '】': true, '"': true, '\'': true,
}

// ContentHash is the lowercase SHA-256 of the UTF-8 bytes, matching the
// ContentHash helper used by the Android client.
func ContentHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// TranslationPlan splits source text into sentences, joins short sentences
// and caps long ones at a break character. The result is deterministic, so
// the same source always produces the same hashes.
func TranslationPlan(text string) []PlannedTranslation {
	segments := TranslationSegments(text)
	plan := make([]PlannedTranslation, 0, len(segments))
	for index, segment := range segments {
		plan = append(plan, PlannedTranslation{
			Index: index,
			Text:  segment,
			Hash:  ContentHash(segment),
		})
	}
	return plan
}

// TranslationSegments returns only the text of each translation unit.
func TranslationSegments(text string) []string {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	if strings.TrimSpace(normalized) == "" {
		return nil
	}
	var sentences []string
	for block := range strings.SplitSeq(normalized, "\n\n") {
		trimmed := strings.TrimSpace(block)
		if trimmed == "" {
			continue
		}
		sentences = append(sentences, splitTranslationSentences(trimmed)...)
	}
	merged := mergeShortSentences(sentences)
	result := make([]string, 0, len(merged))
	for _, item := range merged {
		result = append(result, capTranslationLength(item)...)
	}
	return result
}

// TranslationCache indexes the newest payload for each source hash. Owner is
// intentionally ignored so a settings reset does not throw away reusable
// translations; writes still bind to the current owner.
func TranslationCache(segments []TranslationSegment, project string) map[string]string {
	return TranslationCacheForTarget(segments, project, DefaultTranslationTarget)
}

// TranslationCacheForTarget indexes the newest payload for each source hash for
// the given segment target (for example DefaultTranslationTarget or
// ManualTranslationTarget).
func TranslationCacheForTarget(segments []TranslationSegment, project, target string) map[string]string {
	cache := map[string]string{}
	latest := map[string]Date{}
	for _, item := range segments {
		if item.Project != project || item.Target != target || item.SourceHash == "" {
			continue
		}
		payload := strings.TrimSpace(item.Payload)
		if payload == "" {
			continue
		}
		if previous, ok := latest[item.SourceHash]; !ok || !item.UpdatedAt.Before(previous.Time) {
			cache[item.SourceHash] = payload
			latest[item.SourceHash] = item.UpdatedAt
		}
	}
	return cache
}

func splitTranslationSentences(block string) []string {
	var result []string
	var current []rune
	justEnded := false
	flush := func() {
		text := strings.TrimSpace(string(current))
		if text != "" {
			result = append(result, text)
		}
		current = current[:0]
	}
	for _, character := range block {
		if character == '\n' {
			flush()
			justEnded = false
			continue
		}
		if justEnded {
			if translationTrailingClosers[character] {
				current = append(current, character)
				flush()
				justEnded = false
				continue
			}
			flush()
			justEnded = false
		}
		current = append(current, character)
		if translationSentenceEnders[character] {
			justEnded = true
		}
	}
	flush()
	return result
}

func mergeShortSentences(sentences []string) []string {
	result := make([]string, 0, len(sentences))
	var buffer string
	for _, sentence := range sentences {
		if buffer == "" {
			buffer = sentence
			continue
		}
		bufferTooShort := utf8.RuneCountInString(buffer) < translationMinSegmentRunes
		sentenceTooShort := utf8.RuneCountInString(sentence) < 12 && utf8.RuneCountInString(buffer) < translationMaxSegmentRunes
		if bufferTooShort || sentenceTooShort {
			buffer = joinTranslation(buffer, sentence)
		} else {
			result = append(result, buffer)
			buffer = sentence
		}
	}
	if buffer != "" {
		result = append(result, buffer)
	}
	return result
}

func joinTranslation(first, second string) string {
	last := []rune(first)
	next := []rune(second)
	if len(last) == 0 || len(next) == 0 {
		return first + second
	}
	if unicode.IsSpace(last[len(last)-1]) || unicode.IsSpace(next[0]) {
		return first + second
	}
	if isWideRune(last[len(last)-1]) || isWideRune(next[0]) {
		return first + second
	}
	return first + " " + second
}

// capTranslationLength splits an over-long unit at the first break character at or
// after the cap, so a segment never ends mid-sentence. The segment text feeds
// the cache hash, so a blind chop at the cap would lose translations another
// client already stored. Text with no break character for
// `translationMaxBreakSlack` runes past the cap is cut anyway, so a run-on
// paragraph cannot become one enormous request.
func capTranslationLength(text string) []string {
	if utf8.RuneCountInString(text) <= translationMaxSegmentRunes {
		return []string{text}
	}
	var result []string
	var current []rune
	length := 0
	for _, character := range text {
		current = append(current, character)
		length++
		atBreak := length >= translationMaxSegmentRunes && isTranslationBreak(character)
		atSlack := length >= translationMaxSegmentRunes+translationMaxBreakSlack
		if !atBreak && !atSlack {
			continue
		}
		if item := strings.TrimSpace(string(current)); item != "" {
			result = append(result, item)
		}
		current = current[:0]
		length = 0
	}
	if item := strings.TrimSpace(string(current)); item != "" {
		result = append(result, item)
	}
	return result
}

// isTranslationBreak reports whether a character can end an over-long unit: the
// sentence enders plus the punctuation and space that carry a clause boundary.
func isTranslationBreak(character rune) bool {
	switch character {
	case '，', ',', '、', ' ', '\n':
		return true
	}
	return translationSentenceEnders[character]
}

func isWideRune(character rune) bool {
	return character >= 0x2E80
}

const (
	// ManagedTranslationMaxChunkCodePoints is the v0.8.405 hard cap per chunk.
	ManagedTranslationMaxChunkCodePoints = 400
	// ManagedTranslationLookbackCodePoints is the backward sentence-boundary
	// scan window within a 400-code-point chunk.
	ManagedTranslationLookbackCodePoints = 200
)

// ManagedTranslationChunks splits text into non-overlapping chunks of at most
// 400 Unicode code points, matching Android v0.8.405. When more than 400 code
// points remain, it scans backward across the last 200 code points ([200, 400])
// for '\n', '。', '！', '？', '.', '!', or '?' and cuts right after the
// boundary; otherwise it hard-cuts at 400 code points.
func ManagedTranslationChunks(text string) []string {
	runes := []rune(text)
	if len(runes) == 0 {
		return nil
	}
	var chunks []string
	for pos := 0; pos < len(runes); {
		if len(runes)-pos <= ManagedTranslationMaxChunkCodePoints {
			chunks = append(chunks, string(runes[pos:]))
			break
		}
		limit := pos + ManagedTranslationMaxChunkCodePoints
		minIdx := limit - ManagedTranslationLookbackCodePoints
		cut := limit
		for i := limit - 1; i >= minIdx; i-- {
			if isManagedTranslationBoundary(runes[i]) {
				cut = i + 1
				break
			}
		}
		chunks = append(chunks, string(runes[pos:cut]))
		pos = cut
	}
	return chunks
}

func isManagedTranslationBoundary(r rune) bool {
	switch r {
	case '\n', '。', '！', '？', '.', '!', '?':
		return true
	}
	return false
}

// ManagedTranslationProjectID computes the v0.8.405 managed translation
// project_id as lowercase SHA-256 hex of "owner|project".
func ManagedTranslationProjectID(owner, project string) string {
	return ContentHash(owner + "|" + project)
}

// ManagedTranslationClientID computes the v0.8.405 managed translation
// client_id as lowercase SHA-256 hex of
// "owner|project|target|sourceHash|model|startIndex".
func ManagedTranslationClientID(owner, project, target, sourceHash, model string, startIndex int) string {
	return ContentHash(owner + "|" + project + "|" + target + "|" + sourceHash + "|" + model + "|" + strconv.Itoa(startIndex))
}
