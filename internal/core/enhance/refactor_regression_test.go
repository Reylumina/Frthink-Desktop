package enhance

import (
	"reflect"
	"testing"

	"frthink/internal/core/models"
)

func TestScanForbiddenRegression(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		words []string
		want  []ForbiddenHit
	}{
		{"exact", "他仿佛站在门前。", []string{" 仿佛 "}, []ForbiddenHit{{Word: "仿佛", Kind: "exact", Match: "仿佛"}}},
		{"normalized", "他仿佛站在门前。", []string{"门 前"}, []ForbiddenHit{{Word: "门 前", Kind: "normalized", Match: "门前"}}},
		{"fuzzy", "他心中一紧。", []string{"心中紧"}, []ForbiddenHit{{Word: "心中紧", Kind: "fuzzy", Match: "心中一紧"}}},
		{"dedupe", "仿佛。", []string{"仿佛", " 仿佛 "}, []ForbiddenHit{{Word: "仿佛", Kind: "exact", Match: "仿佛"}}},
		{"empty", "", []string{"仿佛"}, nil},
	}
	for _, tc := range tests {
		if got := ScanForbidden(tc.text, tc.words); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestParseAndApplyEditsRegression(t *testing.T) {
	tests := []struct {
		name     string
		draft    string
		raw      string
		revised  string
		applied  int
		rejected int
	}{
		{"apply single", "第一句。第二句。", `[{"old":"第二句","new":"第三句"}]`, "第一句。第三句。", 1, 0},
		{"invalid json", "第一句。", `not-json`, "第一句。", 0, 1},
		{"duplicate match", "甲甲", `[{"old":"甲","new":"乙"}]`, "甲甲", 0, 1},
		{
			"leading wo repeat ignored",
			"他今天真的非常开心啊。原来的句子内容。",
			`[{"old":"原来的句子内容。","new":"我他今天真的非常开心啊。"}]`,
			"他今天真的非常开心啊。原来的句子内容。", 0, 0,
		},
		{"excessive deletion", "第一句。第二句。", `[{"old":"第一句。","new":""}]`, "第一句。第二句。", 0, 1},
	}
	for _, tc := range tests {
		revised, applied, rejected := ParseAndApplyEdits(tc.draft, tc.raw)
		if revised != tc.revised || applied != tc.applied || rejected != tc.rejected {
			t.Errorf("%s: got (%q, %d, %d), want (%q, %d, %d)",
				tc.name, revised, applied, rejected, tc.revised, tc.applied, tc.rejected)
		}
	}
}

func TestMatchNPCsAndVoiceSamplesRegression(t *testing.T) {
	enabled, disabled := true, false
	cards := []models.CharacterCard{
		{ID: "a", Name: "Alpha", Enabled: &enabled},
		{ID: "a", Name: "Alpha Again", Enabled: &enabled},
		{ID: "b", Name: "Others", Aliases: []string{"贝塔"}, Enabled: &enabled},
		{ID: "c", Name: "Gamma", Enabled: &disabled},
		{ID: "d", Name: "Delta", Enabled: &enabled},
		{ID: "e", Name: "Epsilon", Enabled: &enabled},
		{ID: "f", Name: "Zeta", Enabled: &enabled},
	}
	matched := MatchNPCs("alpha 贝塔 gamma delta epsilon zeta", cards)
	wantIDs := []string{"a", "b", "d", "e"}
	if len(matched) != len(wantIDs) {
		t.Fatalf("matched count = %d, want %d", len(matched), len(wantIDs))
	}
	for i, want := range wantIDs {
		if matched[i].ID != want {
			t.Fatalf("matched[%d].ID = %q, want %q", i, matched[i].ID, want)
		}
	}
	if MatchNPCs("", cards) != nil {
		t.Fatalf("empty mention should not match NPCs")
	}

	card := models.CharacterCard{
		VoiceSamples: []string{" ", " 第一句 ", "第二句"},
		CustomEntries: []models.CharacterCardCustomEntry{
			{Title: "备注", Body: "忽略"},
			{Title: "台词示例", Body: "第三句\n\n第四句\n第五句"},
		},
	}
	wantSamples := []string{"第一句", "第二句", "第三句", "第四句"}
	if got := extractVoiceSamples(card); !reflect.DeepEqual(got, wantSamples) {
		t.Fatalf("voice samples = %q, want %q", got, wantSamples)
	}
}
