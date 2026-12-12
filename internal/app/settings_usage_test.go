package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

// The storage page keeps the lifetime figure and the current request as one
// visual: a tile per series for input, output and context, and a context meter
// with its budget.
func TestStoragePageVisualizesTokenUse(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.settings.TokenUsageTotal = 1248570
	a.session.lastGeneration = generationStats{
		PromptTokens: 12400, CompletionTokens: 820,
		ContextTokens: 12400, ContextBudget: 64000, Reported: true,
	}
	a.router.Replace("/storage")
	settlePage(tt)
	for _, want := range []string{"124.9 万", "用量概览", "上一次请求", "输入", "输出", "上下文"} {
		if !tt.HasText(want) {
			t.Fatalf("storage page is missing %q: %q", want, tt.Texts())
		}
	}
	if !tt.HasText("重新计算") {
		t.Fatalf("storage page lost the recalculate action: %q", tt.Texts())
	}
}

// The card shows the newest 16 replies. The scan walks backwards and stops,
// so a long conversation does not estimate every turn on every frame.
func TestSessionTurnUsageKeepsTheNewestSixteenReplies(t *testing.T) {
	s := &Session{}
	for i := 0; i < 40; i++ {
		s.Payload.Messages = append(s.Payload.Messages,
			models.NewChatMessage(models.RoleAssistant, strings.Repeat("字", i+1)))
	}
	bars := sessionTurnUsage(s)
	if len(bars) != 16 {
		t.Fatalf("bars = %d, want 16", len(bars))
	}
	if want := llm.Estimate(strings.Repeat("字", 25)); bars[0].body != want {
		t.Fatalf("first bar = %d, want the 25-rune reply %d", bars[0].body, want)
	}
	if want := llm.Estimate(strings.Repeat("字", 40)); bars[15].body != want {
		t.Fatalf("last bar = %d, want the 40-rune reply %d", bars[15].body, want)
	}

	s.usageFloor = 30
	if bars := sessionTurnUsage(s); len(bars) != 10 {
		t.Fatalf("bars after the floor = %d, want 10", len(bars))
	}
}
