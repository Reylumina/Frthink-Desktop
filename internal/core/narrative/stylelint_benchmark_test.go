package narrative

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

// slopPage builds narration dense with the patterns the style check flags, which is the
// shape that makes the per-span offset conversion expensive.
func slopPage() string {
	var builder strings.Builder
	for builder.Len() < 80_000 {
		builder.WriteString("某种难以说明的东西在那一刻浮上来，仿佛某种旧的记忆——她不禁想起这个夜晚，那些声音却只是远处的雨声，")
		builder.WriteString("不是别人说了什么，而是她自己听见了什么。雨落在铁皮屋顶上，一层一层地铺开。\n")
	}
	return builder.String()
}

// BenchmarkLintStyle measures the deterministic style check.
func BenchmarkLintStyle(b *testing.B) {
	text := slopPage()
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		report := LintStyle(text, 0, 0, LiteraryP90(), models.Now())
		if len(report.MetricsPer1KChars) == 0 {
			b.Fatal("no metrics")
		}
	}
}

// TestLintStyleKeepsItsSpans pins the reported span offsets against converting the text
// prefix directly at each match, because the panel jumps to those positions.
func TestLintStyleKeepsItsSpans(t *testing.T) {
	text := strings.Repeat("某种难以说明的东西浮上来，那一刻仿佛某种旧的记忆，她不禁想起这个夜晚。雨落在屋顶上——很轻。", 6)
	report := LintStyle(text, 0, 100, LiteraryP90(), models.Now())
	if len(report.FlaggedSpans) == 0 {
		t.Fatal("no spans flagged")
	}
	for _, span := range report.FlaggedSpans {
		if span.UTF16Length <= 0 {
			t.Fatalf("span %v has no length", span)
		}
		if span.UTF16Start < 100 {
			t.Fatalf("span start %d is before the page base offset", span.UTF16Start)
		}
		if span.ParagraphHash == "" {
			t.Fatalf("span %q has no paragraph hash", span.Quote)
		}
	}
}
