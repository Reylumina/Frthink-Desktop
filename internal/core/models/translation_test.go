package models

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTranslationPlanSegmentsAndHashes(t *testing.T) {
	source := "第一句。第二句！\n\n" + strings.Repeat("长", 45) + "。\n\n" + strings.Repeat("句", 45) + "。"
	plan := TranslationPlan(source)
	if len(plan) < 2 {
		t.Fatalf("plan = %+v", plan)
	}
	for i, item := range plan {
		if item.Index != i {
			t.Fatalf("index %d = %d", i, item.Index)
		}
		if item.Text == "" || item.Hash == "" {
			t.Fatalf("empty segment: %+v", item)
		}
		if item.Hash != ContentHash(item.Text) {
			t.Fatalf("hash mismatch for %q", item.Text)
		}
	}
	if !strings.Contains(plan[0].Text, "第一句。第二句！") {
		t.Fatalf("first = %q", plan[0].Text)
	}
	if got := TranslationPlan(source)[0].Hash; got != plan[0].Hash {
		t.Fatalf("plan is not deterministic: %q vs %q", got, plan[0].Hash)
	}
}

func TestTranslationSegmentsMergeAndCap(t *testing.T) {
	segments := TranslationSegments("Hello. World.")
	if len(segments) != 1 {
		t.Fatalf("short sentences were not merged: %#v", segments)
	}
	long := strings.Repeat("句子。", 300)
	segments = TranslationSegments(long)
	if len(segments) < 2 {
		t.Fatalf("long text was not split: %d", len(segments))
	}
	limit := translationMaxSegmentRunes + translationMaxBreakSlack
	for _, segment := range segments {
		if utf8.RuneCountInString(segment) > limit {
			t.Fatalf("segment too long: %d", utf8.RuneCountInString(segment))
		}
	}
	// Text without a break character has no clause boundary to cut on, so it is
	// cut at the cap plus the slack instead of becoming one enormous unit.
	unpunctuated := strings.Repeat("字", translationMaxSegmentRunes*2+7)
	for _, segment := range TranslationSegments(unpunctuated) {
		if utf8.RuneCountInString(segment) > limit {
			t.Fatalf("unpunctuated segment too long: %d", utf8.RuneCountInString(segment))
		}
	}
}

func TestTranslationCacheKeepsNewest(t *testing.T) {
	old := NewTranslationSegment("owner", "book", "hash", 0, "旧译文")
	old.UpdatedAt = DateFromMillis(1000)
	fresh := NewTranslationSegment("owner", "book", "hash", 0, "新译文")
	fresh.UpdatedAt = DateFromMillis(2000)
	other := NewTranslationSegment("owner", "other", "hash", 0, "别处")
	other.UpdatedAt = DateFromMillis(3000)

	cache := TranslationCache([]TranslationSegment{old, fresh, other}, "book")
	if cache["hash"] != "新译文" {
		t.Fatalf("cache = %#v", cache)
	}
}

func TestTranslationSegmentsEmpty(t *testing.T) {
	if got := TranslationSegments(" \r\n\t"); got != nil {
		t.Fatalf("empty source = %#v", got)
	}
}

// An over-long unit must break at a clause boundary, not at a fixed character
// count. The iOS client cuts the same way, and the cut position feeds the hash
// that finds a translation already stored by another client.
func TestOverlongSegmentsBreakOnPunctuation(t *testing.T) {
	source := strings.Repeat("雨", 605) + "，后半段继续写下去。"
	segments := TranslationSegments(source)
	if len(segments) < 2 {
		t.Fatalf("segments = %d, want the text split", len(segments))
	}
	first := segments[0]
	if !strings.HasSuffix(first, "，") {
		tail := first
		if runes := []rune(tail); len(runes) > 6 {
			tail = string(runes[len(runes)-6:])
		}
		t.Fatalf("the first segment does not end on the break character, it ends with %q", tail)
	}
	if runes := []rune(first); len(runes) < 600 {
		t.Fatalf("the first segment is %d runes, shorter than the cap", len(runes))
	}
	for _, segment := range segments {
		if utf8.RuneCountInString(segment) == 0 {
			t.Fatal("an empty segment reached the plan")
		}
	}
}
