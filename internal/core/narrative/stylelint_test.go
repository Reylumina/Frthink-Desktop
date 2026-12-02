package narrative

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestNarrationRangesSkipDialogue(t *testing.T) {
	text := "他说：“某种程度。”然后不由得走。\n「那就这样。」夜风停了。"
	ranges := NarrationText(text)
	joined := strings.Join(ranges, "")
	if strings.Contains(joined, "某种程度") || strings.Contains(joined, "那就这样") {
		t.Fatalf("dialog leaked into narration: %q", ranges)
	}
	if !strings.Contains(joined, "他说：") || !strings.Contains(joined, "然后不由得走") {
		t.Fatalf("narration missing: %q", ranges)
	}
}

func TestStyleLintCountsNarrationOnly(t *testing.T) {
	text := strings.Repeat("夜风穿过空街。", 10) + "某种程度某种程度某种程度某种程度" + "他说：“某种程度某种程度。”"
	report := LintStyle(text, 0, 0, LiteraryP90(), models.DateFromMillis(1000))
	if report.MetricsPer1KChars["hollow_pronouns"] <= 4 {
		t.Fatalf("metrics = %+v", report.MetricsPer1KChars)
	}
	if len(report.FlaggedSpans) == 0 {
		t.Fatal("no flagged spans")
	}
	for _, span := range report.FlaggedSpans {
		if strings.Contains(span.Quote, "“") || span.ParagraphHash == "" {
			t.Fatalf("span = %+v", span)
		}
	}
}

func TestStyleLintUTF16Offset(t *testing.T) {
	text := "😀" + strings.Repeat("夜风穿过空街。", 10) + "——"
	report := LintStyle(text, 2, 100, LiteraryP90(), models.Now())
	if len(report.FlaggedSpans) == 0 {
		t.Fatalf("metrics = %+v", report.MetricsPer1KChars)
	}
	span := report.FlaggedSpans[0]
	if span.Quote != "——" || span.UTF16Start != 100+utf16Length("😀"+strings.Repeat("夜风穿过空街。", 10)) {
		t.Fatalf("span = %+v", span)
	}
	if span.PageIndex != 2 {
		t.Fatalf("page = %d", span.PageIndex)
	}
}

func TestStyleLintSkipsShortNarration(t *testing.T) {
	report := LintStyle("某种程度。", 0, 0, LiteraryP90(), models.Now())
	if len(report.FlaggedSpans) != 0 {
		t.Fatalf("short text flagged: %+v", report.FlaggedSpans)
	}
	if report.MetricsPer1KChars["hollow_pronouns"] == 0 {
		t.Fatalf("metrics = %+v", report.MetricsPer1KChars)
	}
}
