package prompts

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

// The dedupe request numbers its candidates from zero and only adds the existing-identity
// block when there are identities, because an empty heading reads as a broken prompt.
func TestDedupeMessages(t *testing.T) {
	messages := DedupeMessages([]string{"某人", "某人(某城)"}, nil)
	if len(messages) != 2 {
		t.Fatalf("%d messages", len(messages))
	}
	if messages[0].Role != "system" || messages[1].Role != "user" {
		t.Fatalf("roles = %s, %s", messages[0].Role, messages[1].Role)
	}
	user := messages[1].Content
	if !strings.Contains(user, "[0] 某人") || !strings.Contains(user, "[1] 某人(某城)") {
		t.Fatalf("candidates are not numbered from zero: %q", user)
	}
	if strings.Contains(user, ExistingCardIdentitiesTitle) {
		t.Fatalf("an empty identity list still added its heading: %q", user)
	}

	withExisting := DedupeMessages([]string{"某人"}, []string{"沈砚", "某城"})
	existing := withExisting[1].Content
	if !strings.Contains(existing, ExistingCardIdentitiesTitle) {
		t.Fatalf("the identity heading is missing: %q", existing)
	}
	if !strings.Contains(existing, "- 沈砚") || !strings.Contains(existing, "- 某城") {
		t.Fatalf("identities are not listed one per line: %q", existing)
	}
}

// Translation sends the segment as its own user message, unmodified: the cache key is
// derived from the segment text, so a prompt-side edit would invalidate every translation.
func TestTranslationMessagesKeepTheSegmentVerbatim(t *testing.T) {
	segment := "  雨落在铁皮屋顶上。\n第二行  "
	messages := TranslationMessages(segment)
	if len(messages) != 2 {
		t.Fatalf("%d messages", len(messages))
	}
	if messages[1].Content != segment {
		t.Fatalf("the segment was altered: %q", messages[1].Content)
	}
	if messages[0].Content != TranslationSystem {
		t.Fatal("the system message is not the translation instruction")
	}
}

func TestTranslationWithGlossary(t *testing.T) {
	segment := "Alice met Bob and Term00 Term01."
	// Empty glossary behaves identically to TranslationMessages.
	plain := TranslationWithGlossary(segment, nil)
	base := TranslationMessages(segment)
	if len(plain) != 2 || plain[0].Role != base[0].Role || plain[0].Content != base[0].Content ||
		plain[1].Role != base[1].Role || plain[1].Content != base[1].Content {
		t.Fatalf("empty glossary altered messages: %+v vs %+v", plain, base)
	}

	glossary := []models.TranslationGlossaryEntry{
		{Source: "Alice", Target: "爱丽丝"},
		{Source: "Bob", Target: "鲍勃"},
		{Source: "Unused", Target: "不应出现"},
	}
	for i := range 20 {
		glossary = append(glossary, models.TranslationGlossaryEntry{
			Source: fmt.Sprintf("T%02d", i),
			Target: fmt.Sprintf("术语%02d", i),
		})
	}
	fullSeg := segment
	for i := range 20 {
		fullSeg += fmt.Sprintf(" T%02d", i)
	}

	msgs := TranslationWithGlossary(fullSeg, glossary)
	if err := ValidateDedicatedMessages(PurposeTranslation, msgs, ""); err != nil {
		t.Fatalf("ValidateDedicatedMessages failed: %v", err)
	}
	sys := msgs[0].Content
	user := msgs[1].Content
	if !strings.HasPrefix(sys, TranslationSystem+"\n本段专名统一采用以下译名，长词优先。") {
		t.Fatalf("glossary should be appended to system tail, got: %q", sys)
	}
	if user != fullSeg {
		t.Fatalf("user message should stay verbatim segment, got: %q", user)
	}
	if !strings.Contains(sys, "Alice → 爱丽丝") || !strings.Contains(sys, "Bob → 鲍勃") {
		t.Fatalf("matched glossary terms missing: %q", sys)
	}
	if strings.Contains(sys, "Unused") {
		t.Fatalf("unmatched glossary term leaked: %q", sys)
	}
	// Cap is 16 hits total; Alice (5) is first, Bob (3) tie-breaks before T00..T13 (3),
	// leaving T14..T19 truncated past the 16-hit cap.
	if strings.Contains(sys, "T14 →") {
		t.Fatalf("glossary exceeded 16-hit cap: %q", sys)
	}
	aliceIdx := strings.Index(sys, "Alice → 爱丽丝")
	bobIdx := strings.Index(sys, "Bob → 鲍勃")
	if aliceIdx < 0 || bobIdx < 0 || aliceIdx > bobIdx {
		t.Fatalf("expected longer term Alice before Bob, got: %q", sys)
	}
}

// The corpus body is JSON the model parses, so it has to decode with the fragments in
// order and the default rules filled in when the author left the field empty.
func TestCorpusRequestBodyIsValidJSON(t *testing.T) {
	body := CorpusRequestBody("", []string{"对白", "景物"}, []string{"雨落下来。", `他说："走吧"。`})
	var decoded struct {
		Rules      string   `json:"rules"`
		Categories []string `json:"categories"`
		Fragments  []struct {
			Source string `json:"source"`
			Text   string `json:"text"`
		} `json:"fragments"`
	}
	if err := json.Unmarshal([]byte(body), &decoded); err != nil {
		t.Fatalf("the body is not JSON: %v\n%s", err, body)
	}
	if decoded.Rules != CorpusDefaultRules {
		t.Fatalf("empty rules did not fall back: %q", decoded.Rules)
	}
	if len(decoded.Categories) != 2 || decoded.Categories[1] != "景物" {
		t.Fatalf("categories = %v", decoded.Categories)
	}
	if len(decoded.Fragments) != 2 || decoded.Fragments[0].Source != "C0" || decoded.Fragments[1].Source != "C1" {
		t.Fatalf("fragments = %+v", decoded.Fragments)
	}
	if decoded.Fragments[1].Text != `他说："走吧"。` {
		t.Fatalf("a quoted fragment was mangled: %q", decoded.Fragments[1].Text)
	}

	empty := CorpusRequestBody("自有规则", nil, nil)
	if !strings.Contains(empty, `"categories": []`) || !strings.Contains(empty, `"fragments": []`) {
		t.Fatalf("an empty request rendered %q", empty)
	}
	if !json.Valid([]byte(empty)) {
		t.Fatalf("an empty request is not valid JSON: %q", empty)
	}
}

// The body-range helpers are the only place the prompt learns which slice of the
// manuscript it was given, and the two kinds must stay distinct.
func TestBodyRangeHelpers(t *testing.T) {
	anchor := AnchorBodyRange(1200)
	if anchor.Kind != "anchor" || anchor.Count != 1200 {
		t.Fatalf("anchor range = %+v", anchor)
	}
	if label := anchor.Label(); !strings.Contains(label, "1200") {
		t.Fatalf("anchor label = %q", label)
	}
}
