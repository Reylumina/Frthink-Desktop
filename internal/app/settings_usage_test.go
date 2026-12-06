package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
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
