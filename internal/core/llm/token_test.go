package llm

import (
	"strings"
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
	if TrimTail(text, 5) != "" {
		t.Fatal("budget below the fixed six-token floor should return empty")
	}
	if TrimTail(text, 100) != text {
		t.Fatal("budget above the full estimate should keep the whole text")
	}
	allocs := testing.AllocsPerRun(100, func() {
		_ = TrimTail(text, 12)
	})
	if allocs != 0 {
		t.Fatalf("TrimTail allocated %.1f times per call", allocs)
	}
}

func TestTrimTailMatchesReferenceSearch(t *testing.T) {
	texts := []string{
		"一二三四五六七八九十",
		"abc 123\n雨夜😀한국어",
		strings.Repeat("混合 Ab 1。\n", 30),
	}
	reference := func(text string, budget int) string {
		if budget <= 0 {
			return ""
		}
		if Estimate(text) <= budget {
			return text
		}
		runes := []rune(text)
		low, high := 0, len(runes)
		best := ""
		for low <= high {
			mid := (low + high) / 2
			candidate := string(runes[len(runes)-mid:])
			if Estimate(candidate) <= budget {
				best = candidate
				low = mid + 1
			} else {
				high = mid - 1
			}
		}
		return best
	}
	for _, text := range texts {
		for budget := range 80 {
			if got, want := TrimTail(text, budget), reference(text, budget); got != want {
				t.Fatalf("TrimTail(%q, %d) = %q, want %q", text, budget, got, want)
			}
		}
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
