package llm

import (
	"testing"

	"frthink/internal/core/models"
)

func TestEstimateMatchesWeights(t *testing.T) {
	if got := Estimate(""); got != 6 {
		t.Fatalf("empty estimate = %d, want 6", got)
	}
	// Two Han code points: ceil(2.0*1.2)+6 = 9.
	if got := Estimate("你好"); got != 9 {
		t.Fatalf("Han estimate = %d, want 9", got)
	}
	// Three ASCII letters: ceil(0.84*1.2)+6 = ceil(1.008)+6 = 8.
	if got := Estimate("abc"); got != 8 {
		t.Fatalf("ASCII estimate = %d, want 8", got)
	}
}

func TestTrimTailKeepsBudget(t *testing.T) {
	text := "一二三四五六七八九十"
	got := TrimTail(text, 9)
	if got == "" {
		t.Fatal("TrimTail returned empty")
	}
	if Estimate(got) > 9 {
		t.Fatalf("trimmed estimate = %d, want <= 9", Estimate(got))
	}
	if len([]rune(got)) != 2 {
		t.Fatalf("trimmed %q, want two runes", got)
	}
}

func TestBudget(t *testing.T) {
	settings := models.NewSettings()
	budget, err := MakeBudget(settings, "deepseek-flash", 0)
	if err != nil {
		t.Fatal(err)
	}
	if budget.ContextWindow != 1_000_000 {
		t.Fatalf("window = %d", budget.ContextWindow)
	}
	if budget.EffectiveInputBudget <= 0 {
		t.Fatalf("effective budget = %d", budget.EffectiveInputBudget)
	}
	if _, err := MakeBudget(settings, "test", 2048); err == nil {
		t.Fatal("expected a too-small-window error")
	}
}

func TestThinkSplitter(t *testing.T) {
	splitter := NewThinkSplitter(false)
	events := append(splitter.Push("先说<thi"), splitter.Push("nk>内部</thi")...)
	events = append(events, splitter.Push("nk>后说")...)
	events = append(events, splitter.Finish()...)
	var prose, reasoning string
	for _, event := range events {
		switch event.Type {
		case EventDelta:
			prose += event.Text
		case EventReasoning:
			reasoning += event.Text
		}
	}
	if prose != "先说后说" || reasoning != "内部" {
		t.Fatalf("prose=%q reasoning=%q", prose, reasoning)
	}
}
