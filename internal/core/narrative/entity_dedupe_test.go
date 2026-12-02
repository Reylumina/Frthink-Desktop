package narrative

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func dedupePage(id, name string, kind EntityKind, aliases ...string) EntityPage {
	page := NewEntityPage(id, kind, name)
	page.Aliases = aliases
	page.Identity = name + "的身份说明。"
	page.Enabled = true
	return page
}

// The prompt names the kind, lists this round's pages by index and the archive by
// candidate index, and states the index range in its rules.
func TestTheDedupePromptNamesBothSides(t *testing.T) {
	candidates := []EntityPage{
		dedupePage("c1", "某人", EntityCharacter),
		dedupePage("c2", "阿昭", EntityCharacter, "小昭"),
	}
	existing := []EntityPage{dedupePage("e1", "林掌柜", EntityCharacter)}
	payload := BuildDedupeMessages(EntityCharacter, candidates, existing)
	if payload == nil {
		t.Fatal("the prompt was skipped with two candidates")
	}
	joined := payload.Messages[0].Content + "\n" + payload.Messages[1].Content
	for _, want := range []string{"0 到 1", "【实体分类】人物（character）", "- id=0 | 某人", "- id=1 | 阿昭（别名：小昭）", "- candidate_id=0 | 林掌柜"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("the prompt is missing %q:\n%s", want, joined)
		}
	}
	if len(payload.CandidateIDs) != 2 || payload.ExistingIDs[0] != "e1" {
		t.Fatalf("payload = %+v", payload)
	}
}

// One new page with no archive behind it has nothing to compare, so no request is made.
func TestTheDedupePromptIsSkippedWithoutSomethingToCompare(t *testing.T) {
	alone := []EntityPage{dedupePage("c1", "某人", EntityCharacter)}
	if payload := BuildDedupeMessages(EntityCharacter, alone, nil); payload != nil {
		t.Fatalf("a lone candidate produced a prompt")
	}
	existing := []EntityPage{dedupePage("e1", "林掌柜", EntityCharacter)}
	if payload := BuildDedupeMessages(EntityCharacter, alone, existing); payload == nil {
		t.Fatal("a candidate beside an archive page produced no prompt")
	}
	// A different kind is not a comparison either.
	location := []EntityPage{dedupePage("l1", "雾港", EntityLocation)}
	if payload := BuildDedupeMessages(EntityCharacter, alone, location); payload != nil {
		t.Fatalf("a location page was compared with a character")
	}
}

// The answer becomes suggestions, and a candidate merging into a candidate that merges
// into the archive resolves to the archive in one step.
func TestTheDedupeAnswerBecomesMerges(t *testing.T) {
	raw := `{"resolutions":[
		{"id":0,"duplicate_candidate_id":0,"merge_with_new_id":-1},
		{"id":1,"duplicate_candidate_id":-1,"merge_with_new_id":0,"canonical_name":"某人"},
		{"id":2,"duplicate_candidate_id":-1,"merge_with_new_id":-1}
	]}`
	suggestions, err := ParseDedupeResponse(raw, []string{"c1", "c2", "c3"}, []string{"e1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(suggestions) != 2 {
		t.Fatalf("suggestions = %+v", suggestions)
	}
	if suggestions[0].SourceID != "c1" || suggestions[0].TargetID != "e1" {
		t.Fatalf("the archive merge = %+v", suggestions[0])
	}
	if suggestions[1].SourceID != "c2" || suggestions[1].TargetID != "e1" {
		t.Fatalf("the chained merge = %+v", suggestions[1])
	}
}

// A reply that skips a candidate is refused: reading the gap as "no duplicate" would
// keep a duplicate the model never looked at.
func TestTheDedupeReplyMustCoverEveryCandidate(t *testing.T) {
	raw := `{"resolutions":[{"id":0,"duplicate_candidate_id":-1,"merge_with_new_id":-1}]}`
	if _, err := ParseDedupeResponse(raw, []string{"c1", "c2"}, nil); err == nil {
		t.Fatal("a reply covering one of two candidates was accepted")
	}
}

// An index outside the tables is a broken answer, not a merge.
func TestTheDedupeReplyRejectsOutOfRangeIndices(t *testing.T) {
	raw := `{"resolutions":[{"id":0,"duplicate_candidate_id":5,"merge_with_new_id":-1}]}`
	if _, err := ParseDedupeResponse(raw, []string{"c1"}, []string{"e1"}); err == nil {
		t.Fatal("an archive index outside the table was accepted")
	}
	selfRaw := `{"resolutions":[{"id":0,"duplicate_candidate_id":-1,"merge_with_new_id":0}]}`
	if _, err := ParseDedupeResponse(selfRaw, []string{"c1"}, nil); err == nil {
		t.Fatal("a candidate merging into itself was accepted")
	}
}

// Two candidates pointing at each other must not loop, and must not produce a page
// merged into itself.
func TestACycleInTheAnswerStopsTheChain(t *testing.T) {
	raw := `{"resolutions":[
		{"id":0,"duplicate_candidate_id":-1,"merge_with_new_id":1},
		{"id":1,"duplicate_candidate_id":-1,"merge_with_new_id":0}
	]}`
	suggestions, err := ParseDedupeResponse(raw, []string{"c1", "c2"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, suggestion := range suggestions {
		if suggestion.SourceID == suggestion.TargetID {
			t.Fatalf("a page was merged into itself: %+v", suggestion)
		}
	}
}

// Generic titles never justify a merge, so the rule text says so and no suggestion comes
// from a name-only match.
func TestTheRulesForbidMergingOnAGenericTitle(t *testing.T) {
	payload := BuildDedupeMessages(EntityCharacter,
		[]EntityPage{dedupePage("c1", "侍卫", EntityCharacter), dedupePage("c2", "黑影", EntityCharacter)},
		[]EntityPage{dedupePage("e1", "黑衣人", EntityCharacter)})
	if payload == nil {
		t.Fatal("no prompt")
	}
	if !strings.Contains(payload.Messages[0].Content, "禁止把无归属泛称") {
		t.Fatalf("the rule text is missing: %s", payload.Messages[0].Content)
	}
}

// The page line clips what the archive knows to eighty characters, which keeps a long
// identity from crowding the archive list out of the request.
func TestTheDedupePageLineClipsTheAnchor(t *testing.T) {
	page := dedupePage("e1", "某人", EntityCharacter, "阿昭")
	page.Identity = strings.Repeat("某城的账房先生", 20)
	line := formatEntityPageLine(page)
	if !strings.HasPrefix(line, "某人（别名：阿昭）：") {
		t.Fatalf("line = %q", line)
	}
	if !strings.HasSuffix(line, "…") {
		t.Fatalf("the anchor was not clipped: %q", line)
	}
	if runes := []rune(line); len(runes) > 80+len("某人（别名：阿昭）：") {
		t.Fatalf("line kept %d runes", len(runes))
	}
	_ = models.Now()
}
