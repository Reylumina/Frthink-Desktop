package models

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNormalizeGlossary(t *testing.T) {
	exact64 := strings.Repeat("甲", MaxTranslationGlossaryTermRunes)
	over65 := strings.Repeat("乙", MaxTranslationGlossaryTermRunes+1)

	entries := []TranslationGlossaryEntry{
		{ID: "1", Source: "  Alice  ", Target: "  爱丽丝  "},
		{ID: "2", Source: "Alice", Target: "艾丽丝"},
		{ID: "3", Source: "", Target: "空原文"},
		{ID: "4", Source: "空译文", Target: "   "},
		{ID: "5", Source: over65, Target: "超长原文"},
		{ID: "6", Source: "超长译文", Target: over65},
		{ID: "7", Source: "控制\x00字符", Target: "无效"},
		{ID: "8", Source: "禁用词", Target: "不生效", Enabled: new(false)},
		{ID: "9", Source: exact64, Target: exact64},
	}

	got := NormalizeGlossary(entries)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2: %+v", len(got), got)
	}
	if got[0].ID != "1" || got[0].Source != "Alice" || got[0].Target != "爱丽丝" {
		t.Fatalf("first entry = %+v, want trimmed first Alice entry", got[0])
	}
	if got[1].ID != "9" || got[1].Source != exact64 || got[1].Target != exact64 {
		t.Fatalf("second entry = %+v, want exact 64-rune entry", got[1])
	}
}

func TestMatchTranslationGlossaryCapAndOrder(t *testing.T) {
	var glossary []TranslationGlossaryEntry
	var text strings.Builder
	for i := range 20 {
		src := fmt.Sprintf("Term%02d", i)
		glossary = append(glossary, TranslationGlossaryEntry{
			ID:     fmt.Sprintf("g-%d", i),
			Source: src,
			Target: fmt.Sprintf("译%02d", i),
		})
		text.WriteString(src)
		text.WriteByte(' ')
	}
	// Duplicate source should not consume two slots or override the first target.
	glossary = append([]TranslationGlossaryEntry{
		{ID: "dup-first", Source: "Term00", Target: "首条"},
	}, glossary...)
	// Unmatched term is ignored.
	glossary = append(glossary, TranslationGlossaryEntry{
		ID: "miss", Source: "NotPresent", Target: "不会出现",
	})

	hits := MatchGlossary(glossary, text.String(), 0)
	if len(hits) != MaxTranslationGlossaryHitsPerSegment {
		t.Fatalf("hits len = %d, want %d", len(hits), MaxTranslationGlossaryHitsPerSegment)
	}
	if hits[0].Source != "Term00" || hits[0].Target != "首条" {
		t.Fatalf("first hit = %+v, want Term00 -> 首条", hits[0])
	}
	if hits[15].Source != "Term15" {
		t.Fatalf("last hit = %+v, want Term15", hits[15])
	}

	if limited := MatchGlossary(glossary, text.String(), 3); len(limited) != 3 {
		t.Fatalf("limited len = %d, want 3", len(limited))
	}

	// Longest-first rune-length sorting takes priority over input order.
	mixed := []TranslationGlossaryEntry{
		{ID: "short", Source: "林", Target: "Lin"},
		{ID: "mid", Source: "林见", Target: "Lin Jian"},
		{ID: "long", Source: "林见队长", Target: "Captain Lin Jian"},
		{ID: "same", Source: "陈默", Target: "Chen Mo"},
	}
	sorted := MatchGlossary(mixed, "林见队长与陈默同行", 0)
	wantOrder := []string{"林见队长", "林见", "陈默", "林"}
	if len(sorted) != len(wantOrder) {
		t.Fatalf("sorted len = %d, want %d: %+v", len(sorted), len(wantOrder), sorted)
	}
	for i, want := range wantOrder {
		if sorted[i].Source != want {
			t.Fatalf("sorted[%d] = %q, want %q", i, sorted[i].Source, want)
		}
	}
}

func TestParseGlossaryText(t *testing.T) {
	raw := "\n  Foo = 福  \nFoo=弗\nBadLine\nA=B=C\n=NoSource\nNoTarget=\n"
	got := ParseGlossaryText(raw)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2: %+v", len(got), got)
	}
	if got[0].Source != "Foo" || got[0].Target != "福" {
		t.Fatalf("first = %+v", got[0])
	}
	if got[1].Source != "A" || got[1].Target != "B=C" {
		t.Fatalf("second = %+v, want split on first '='", got[1])
	}
}

func TestCloneProjectPayloadClonesGlossary(t *testing.T) {
	payload := NewProjectPayload()
	payload.TranslationGlossary = []TranslationGlossaryEntry{
		NewTranslationGlossaryEntry("Hero", "主角"),
	}
	cloned := CloneProjectPayload(payload)
	*cloned.TranslationGlossary[0].Enabled = false
	cloned.TranslationGlossary[0].Target = "配角"
	if !payload.TranslationGlossary[0].IsEnabled() || payload.TranslationGlossary[0].Target != "主角" {
		t.Fatalf("original payload mutated by clone: %+v", payload.TranslationGlossary[0])
	}
}

func TestManagedTranslationChunks(t *testing.T) {
	if got := ManagedTranslationChunks(""); got != nil {
		t.Fatalf("empty = %#v, want nil", got)
	}

	short := strings.Repeat("字", 400)
	if got := ManagedTranslationChunks(short); len(got) != 1 || got[0] != short {
		t.Fatalf("exact 400 chunk failed: len=%d", len(got))
	}

	// Sentence boundary inside [200, 400] lookback window is chosen right after punctuation.
	withBoundary := strings.Repeat("甲", 310) + "。" + strings.Repeat("乙", 150)
	chunks := ManagedTranslationChunks(withBoundary)
	if len(chunks) != 2 {
		t.Fatalf("boundary chunks len = %d, want 2", len(chunks))
	}
	if !strings.HasSuffix(chunks[0], "。") || utf8.RuneCountInString(chunks[0]) != 311 {
		t.Fatalf("first chunk cut wrong: len=%d suffix=%q", utf8.RuneCountInString(chunks[0]), chunks[0][len(chunks[0])-len("。"):])
	}
	if strings.Join(chunks, "") != withBoundary {
		t.Fatal("chunks did not reconstruct original text without overlap")
	}

	// Boundary before 200 code points is outside lookback -> hard cut at 400.
	earlyBoundary := strings.Repeat("甲", 100) + "。" + strings.Repeat("乙", 400)
	chunks = ManagedTranslationChunks(earlyBoundary)
	if len(chunks) != 2 || utf8.RuneCountInString(chunks[0]) != 400 {
		t.Fatalf("early boundary chunks = (%d, first=%d), want (2, 400)", len(chunks), utf8.RuneCountInString(chunks[0]))
	}
	if strings.Join(chunks, "") != earlyBoundary {
		t.Fatal("hard-cut chunks did not reconstruct original text")
	}

	// No punctuation at all -> hard cut at 400 code points.
	plain := strings.Repeat("字", 850)
	chunks = ManagedTranslationChunks(plain)
	if len(chunks) != 3 ||
		utf8.RuneCountInString(chunks[0]) != 400 ||
		utf8.RuneCountInString(chunks[1]) != 400 ||
		utf8.RuneCountInString(chunks[2]) != 50 {
		t.Fatalf("plain chunk sizes unexpected: %d", len(chunks))
	}
	if strings.Join(chunks, "") != plain {
		t.Fatal("plain chunks did not reconstruct original text")
	}
}

func TestManagedTranslationIDHelpers(t *testing.T) {
	projectID := ManagedTranslationProjectID("owner1", "proj1")
	wantProjectID := ContentHash("owner1|proj1")
	if projectID != wantProjectID || len(projectID) != 64 {
		t.Fatalf("projectID = %q, want %q", projectID, wantProjectID)
	}
	clientID := ManagedTranslationClientID("owner1", "proj1", "body", "abc", "gpt-test", 3)
	wantClientID := ContentHash("owner1|proj1|body|abc|gpt-test|3")
	if clientID != wantClientID || len(clientID) != 64 {
		t.Fatalf("clientID = %q, want %q", clientID, wantClientID)
	}
}
