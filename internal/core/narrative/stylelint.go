package narrative

import (
	"regexp"
	"sort"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"frthink/internal/core/models"
)

// StyleLintThresholds are the per-1000-narration-character limits from the
// Swift literary P90 baseline.
type StyleLintThresholds struct {
	HollowPronounsPer1K       float64 `json:"hollowPronounsPer1K"`
	DemonstrativeClutterPer1K float64 `json:"demonstrativeClutterPer1K"`
	ContrastiveNegationPer1K  float64 `json:"contrastiveNegationPer1K"`
	NarrationEmDashPer1K      float64 `json:"narrationEmDashPer1K"`
	MinimumNarrationChars     int     `json:"minimumNarrationChars"`
}

// LiteraryP90 is the default style-lint baseline.
func LiteraryP90() StyleLintThresholds {
	return StyleLintThresholds{
		HollowPronounsPer1K:       4.0,
		DemonstrativeClutterPer1K: 6.0,
		ContrastiveNegationPer1K:  1.5,
		NarrationEmDashPer1K:      3.0,
		MinimumNarrationChars:     40,
	}
}

// StyleLintReport is the deterministic local style check result.
type StyleLintReport struct {
	MetricsPer1KChars map[string]float64 `json:"metricsPer1KChars"`
	FlaggedSpans      []TextSpanAnchor   `json:"flaggedSpans"`
	CheckedAt         models.Date        `json:"checkedAt"`
}

type styleRule struct {
	key       string
	pattern   *regexp.Regexp
	threshold func(StyleLintThresholds) float64
}

var styleRules = []styleRule{
	{"hollow_pronouns", regexp.MustCompile(`某种程度|某种|一种难以|一丝|一抹|仿佛某种|不由得|不禁|莫名地`),
		func(t StyleLintThresholds) float64 { return t.HollowPronounsPer1K }},
	{"demonstrative_clutter", regexp.MustCompile(`这个|那个|这些|那些|这一刻|那一刻|这种|那种`),
		func(t StyleLintThresholds) float64 { return t.DemonstrativeClutterPer1K }},
	{"contrastive_negation", regexp.MustCompile(`(?:不是|并非)[^。！？\n]{1,28}(?:而是|却只是)|与其说[^。！？\n]{1,20}不如说`),
		func(t StyleLintThresholds) float64 { return t.ContrastiveNegationPer1K }},
	{"narration_em_dash", regexp.MustCompile(`——`),
		func(t StyleLintThresholds) float64 { return t.NarrationEmDashPer1K }},
}

type narrationRange struct {
	byteStart  int
	byteEnd    int
	utf16Start int
	utf16End   int
}

// LintStyle checks only narration outside dialog quotes. It never calls a
// model and returns at most the first 50 flagged spans in text order.
func LintStyle(text string, pageIndex, baseUTF16Offset int, thresholds StyleLintThresholds, now models.Date) StyleLintReport {
	if thresholds.MinimumNarrationChars == 0 {
		thresholds = LiteraryP90()
	}
	if now.IsZero() {
		now = models.Now()
	}
	ranges := narrationRanges(text)
	narrationCharacterCount := 0
	for _, current := range ranges {
		for _, r := range text[current.byteStart:current.byteEnd] {
			if !unicode.IsSpace(r) {
				narrationCharacterCount++
			}
		}
	}

	metrics := make(map[string]float64, len(styleRules))
	spans := make([]TextSpanAnchor, 0)
	seen := map[[2]int]bool{}
	units := &unitsCursor{text: text}
	for _, rule := range styleRules {
		matches := rule.pattern.FindAllStringIndex(text, -1)
		kept := make([][]int, 0, len(matches))
		for _, match := range matches {
			if matchInRanges(match[0], match[1], ranges) {
				kept = append(kept, match)
			}
		}
		perThousand := 0.0
		if narrationCharacterCount > 0 {
			perThousand = float64(len(kept)) * 1000 / float64(narrationCharacterCount)
		}
		metrics[rule.key] = perThousand
		if narrationCharacterCount < thresholds.MinimumNarrationChars || perThousand <= rule.threshold(thresholds) {
			continue
		}
		for _, match := range kept {
			key := [2]int{match[0], match[1]}
			if seen[key] {
				continue
			}
			seen[key] = true
			utf16Start := units.unitsAt(match[0])
			utf16Length := units.unitsAt(match[1]) - utf16Start
			// The context is 16 units either side of the match, walked from the match:
			// converting a unit offset back into a byte offset used to scan the page
			// twice per span, which made a dense page quadratic.
			context := contextWindow(text, match[0], match[1], 16)
			quote := text[match[0]:match[1]]
			spans = append(spans, NewTextSpanAnchor(
				pageIndex, baseUTF16Offset+utf16Start, utf16Length, quote, context,
			))
		}
	}
	sort.SliceStable(spans, func(i, j int) bool {
		if spans[i].UTF16Start != spans[j].UTF16Start {
			return spans[i].UTF16Start < spans[j].UTF16Start
		}
		return spans[i].UTF16Length < spans[j].UTF16Length
	})
	if len(spans) > 50 {
		spans = spans[:50]
	}
	return StyleLintReport{MetricsPer1KChars: metrics, FlaggedSpans: spans, CheckedAt: now}
}

func matchInRanges(start, end int, ranges []narrationRange) bool {
	for _, current := range ranges {
		if start >= current.byteStart && end <= current.byteEnd {
			return true
		}
	}
	return false
}

func narrationRanges(text string) []narrationRange {
	ranges := make([]narrationRange, 0)
	expectedClosers := make([]rune, 0)
	startByte := 0
	startUTF16 := 0
	segmentStarted := true
	utf16Index := 0
	for byteIndex, r := range text {
		if r == '\n' {
			expectedClosers = expectedClosers[:0]
			if !segmentStarted {
				startByte = byteIndex
				startUTF16 = utf16Index
				segmentStarted = true
			}
			utf16Index++
			continue
		}
		if len(expectedClosers) > 0 && r == expectedClosers[len(expectedClosers)-1] {
			expectedClosers = expectedClosers[:len(expectedClosers)-1]
			if len(expectedClosers) == 0 {
				startByte = byteIndex + utf8.RuneLen(r)
				startUTF16 = utf16Index + utf16.RuneLen(r)
				segmentStarted = true
			}
			utf16Index += utf16.RuneLen(r)
			continue
		}
		closingQuote := rune(0)
		switch r {
		case '“':
			closingQuote = '”'
		case '「':
			closingQuote = '」'
		case '『':
			closingQuote = '』'
		case '"':
			closingQuote = '"'
		}
		if closingQuote != 0 {
			if len(expectedClosers) == 0 && segmentStarted && byteIndex > startByte {
				ranges = append(ranges, narrationRange{
					byteStart: startByte, byteEnd: byteIndex,
					utf16Start: startUTF16, utf16End: utf16Index,
				})
			}
			segmentStarted = false
			expectedClosers = append(expectedClosers, closingQuote)
		} else if len(expectedClosers) == 0 && !segmentStarted {
			startByte = byteIndex
			startUTF16 = utf16Index
			segmentStarted = true
		}
		utf16Index += utf16.RuneLen(r)
	}
	if len(expectedClosers) == 0 && segmentStarted && len(text) > startByte {
		ranges = append(ranges, narrationRange{
			byteStart: startByte, byteEnd: len(text),
			utf16Start: startUTF16, utf16End: utf16Index,
		})
	}
	return ranges
}

func byteAtUTF16(text string, target int) int {
	if target <= 0 {
		return 0
	}
	current := 0
	for index, r := range text {
		if current >= target {
			return index
		}
		current += utf16.RuneLen(r)
	}
	return len(text)
}

// NarrationText exposes the strict narration slices for tests and previews.
func NarrationText(text string) []string {
	ranges := narrationRanges(text)
	out := make([]string, 0, len(ranges))
	for _, current := range ranges {
		out = append(out, text[current.byteStart:current.byteEnd])
	}
	return out
}
