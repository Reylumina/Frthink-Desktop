package distill

import (
	"fmt"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func benchmarkManuscriptFacts(segments, factCount int) (string, []models.WorldEvidenceFact) {
	var body strings.Builder
	quotes := make([]string, 0, factCount)
	for i := range segments {
		line := fmt.Sprintf("第%d段：他推开门，看见窗外的雨。", i)
		body.WriteString(line)
		body.WriteByte('\n')
		if len(quotes) < factCount {
			quotes = append(quotes, line)
		}
	}
	facts := make([]models.WorldEvidenceFact, 0, factCount)
	for i, quote := range quotes {
		facts = append(facts, models.WorldEvidenceFact{
			ID:      fmt.Sprintf("ev-%d", i),
			Summary: "测试事实",
			Quote:   quote,
			Knowers: []models.WorldEvidenceKnower{{Name: "他"}},
		})
	}
	return body.String(), facts
}

func BenchmarkVerifyFacts(b *testing.B) {
	body, facts := benchmarkManuscriptFacts(2000, 32)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		report := VerifyFacts(body, facts, 1)
		if report.VerifiedCount != len(facts) {
			b.Fatalf("verified = %d", report.VerifiedCount)
		}
	}
}
