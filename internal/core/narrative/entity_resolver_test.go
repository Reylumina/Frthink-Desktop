package narrative

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

// A reply naming 侍卫 or 老者 must not create a page: the title belongs to whoever is in
// the scene, and a page for it would mix several people's facts. iOS filters the same
// list in NarrativeEntityResolver.
func TestGenericTitlesDoNotBecomeEntityPages(t *testing.T) {
	raw := `{"entities":[
		{"name":"侍卫","kind":"character","identity":"守在门口"},
		{"name":"他","kind":"character"},
		{"name":"某人","kind":"character","identity":"账房先生"}
	]}`
	result, err := ParseEntities(raw, nil, nil, models.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Upserts) != 1 || result.Upserts[0].Name != "某人" {
		t.Fatalf("the pass kept %+v", result.Upserts)
	}
	if IsGenericRoleTerm("某人") {
		t.Fatalf("a real name was treated as a generic title")
	}
}

// An alias that is only a pronoun or a generic title must not be stored, and the
// canonical name must not appear among its own aliases.
func TestAliasesDropPronounsAndTheNameItself(t *testing.T) {
	got := SanitizedAliases([]string{" 他 ", "阿昭", "某人", "老者", "  阿昭"}, "某人")
	if len(got) != 1 || got[0] != "阿昭" {
		t.Fatalf("aliases = %v", got)
	}
}

// A second extraction adds sentences; it must not replace the history the first one
// wrote. Sentences already recorded, compared without punctuation, are not repeated.
func TestExtractionAppendsInsteadOfReplacing(t *testing.T) {
	existing := []EntityPage{{
		ID: "character_1", Kind: EntityCharacter, Name: "某人",
		Identity: "账房先生，替某城商会记了十年账。",
		Summary:  "他不喜欢下雨。",
		Enabled:  true,
	}}
	raw := `{"entities":[{"name":"某人","kind":"character",
		"identity":"账房先生，替某城商会记了十年账。现在开始替自己记账。",
		"summary":"他不喜欢下雨。"}]}`
	result, err := ParseEntities(raw, existing, nil, models.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Upserts) != 1 {
		t.Fatalf("the pass returned %d pages", len(result.Upserts))
	}
	page := result.Upserts[0]
	if !strings.Contains(page.Identity, "记了十年账") || !strings.Contains(page.Identity, "替自己记账") {
		t.Fatalf("identity = %q", page.Identity)
	}
	if strings.Count(page.Summary, "他不喜欢下雨") != 1 {
		t.Fatalf("summary = %q", page.Summary)
	}
}

// Identity, summary and voice must not copy each other's sentences.
func TestCrossFieldTextDoesNotCopyOtherFields(t *testing.T) {
	identity := "某城的账房先生。"
	summary := DeduplicateCrossFieldText("某城的账房先生。他不喜欢下雨。", []string{identity})
	if strings.Contains(summary, "账房先生") {
		t.Fatalf("summary repeated the identity: %q", summary)
	}
	if !strings.Contains(summary, "不喜欢下雨") {
		t.Fatalf("summary lost its own sentence: %q", summary)
	}
	page := EntityPage{Identity: identity, Summary: summary}
	if HasDuplicateSentencesAcrossFields(page) {
		t.Fatalf("the fields still repeat: %+v", page)
	}
}

// Trimming keeps whole sentences and only falls back to a soft break when the first
// sentence alone is longer than the budget.
func TestTrimmingKeepsWholeSentences(t *testing.T) {
	text := "第一句话。第二句话。第三句话。"
	if got := TrimToSentenceBoundary(text, 8); got != "第一句话。" {
		t.Fatalf("trim = %q", got)
	}
	long := strings.Repeat("没有句号的一句话", 20)
	got := TrimToSentenceBoundary(long, 12)
	if len([]rune(got)) > 12 {
		t.Fatalf("trim kept %d runes", len([]rune(got)))
	}
}

// Merging two records keeps both names as aliases and appends the text fields.
func TestMergingTwoRecordsKeepsBothNames(t *testing.T) {
	target := EntityPage{ID: "a", Kind: EntityCharacter, Name: "某人", Identity: "账房先生。", Enabled: true}
	source := EntityPage{ID: "b", Kind: EntityCharacter, Name: "阿昭", Summary: "他不喜欢下雨。"}
	merged := MergeEntityPage(target, source, "某人", models.Now())
	if merged.Name != "某人" {
		t.Fatalf("name = %q", merged.Name)
	}
	if len(merged.Aliases) != 1 || merged.Aliases[0] != "阿昭" {
		t.Fatalf("aliases = %v", merged.Aliases)
	}
	if merged.Identity != "账房先生。" || !strings.Contains(merged.Summary, "下雨") {
		t.Fatalf("fields = %q / %q", merged.Identity, merged.Summary)
	}
}
