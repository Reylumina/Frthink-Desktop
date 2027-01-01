package runtime

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func BenchmarkAssembleChatPrompt(b *testing.B) {
	in := baselinePromptInputs()
	benchmarkAssembleChatPrompt(b, in)
}

func BenchmarkAssembleChatPromptLarge(b *testing.B) {
	in := baselinePromptInputs()
	in.BodyText = strings.Repeat("旧雨落在青石板上，渡口的灯还亮着。", 1500)
	in.Budget.EffectiveInputBudget = 8192
	in.History = make([]models.ChatMessage, 0, 40)
	for range 20 {
		in.History = append(in.History,
			baselineChatMessage("user", models.RoleUser, "继续描写渡口的雨夜，不要推进太快。"),
			baselineChatMessage("assistant", models.RoleAssistant, strings.Repeat("雨声沿着屋檐落下。", 24)),
		)
	}
	enabled := true
	for range 20 {
		in.World.WorldbookEntries = append(in.World.WorldbookEntries, models.WorldbookEntry{
			ID:      "wb-extra",
			Title:   "渡口旧事",
			Body:    strings.Repeat("子时开船，船夫只认旧铜牌。", 8),
			Enabled: enabled,
		})
	}
	benchmarkAssembleChatPrompt(b, in)
}

func benchmarkAssembleChatPrompt(b *testing.B, in PromptInputs) {
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = AssembleChatPrompt(in)
	}
}
