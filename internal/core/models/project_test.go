package models

import (
	"strings"
	"testing"
)

func TestLocalSourcePromptTextSlicesCodePoints(t *testing.T) {
	doc := LocalSourceDocument{
		Content:              "a😀中文b",
		SendWholeSource:      false,
		PromptStartCodePoint: 1,
		PromptEndCodePoint:   4,
	}
	if got := doc.PromptText(); got != "😀中文" {
		t.Fatalf("PromptText = %q, want %q", got, "😀中文")
	}
	doc.PromptStartCodePoint = 10
	doc.PromptEndCodePoint = 20
	if got := doc.PromptText(); got != "" {
		t.Fatalf("out-of-range PromptText = %q, want empty", got)
	}
	doc.PromptStartCodePoint = 3
	doc.PromptEndCodePoint = 3
	if got := doc.PromptText(); got != doc.Content {
		t.Fatalf("empty range PromptText = %q, want the whole source", got)
	}
}

func TestLocalSourcePromptTextDoesNotCopyWholeSource(t *testing.T) {
	doc := LocalSourceDocument{
		Content:              strings.Repeat("a", 1<<20),
		PromptStartCodePoint: 100,
		PromptEndCodePoint:   120,
	}
	want := strings.Repeat("a", 20)
	if allocs := testing.AllocsPerRun(10, func() {
		if doc.PromptText() != want {
			t.Fatal("unexpected slice")
		}
	}); allocs != 0 {
		t.Fatalf("PromptText allocated %.1f times per call, want 0", allocs)
	}
}

func BenchmarkLocalSourcePromptTextRange(b *testing.B) {
	doc := LocalSourceDocument{
		Content:              strings.Repeat("a", 12<<20),
		PromptStartCodePoint: 1_000_000,
		PromptEndCodePoint:   1_005_000,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(doc.PromptText()) != 5000 {
			b.Fatal("unexpected slice length")
		}
	}
}
