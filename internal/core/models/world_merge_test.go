package models

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestMergeWorldRefreshMatchesByNameAndAlias(t *testing.T) {
	existing := NewCharacterCard("Lin Yuan")
	existing.Aliases = []string{"阿渊"}
	existing.Identity = "少年"
	existing.Personality = "冷静"
	existing.PersonalMemory = "旧记忆"
	world := WorldBook{
		Characters:  []CharacterCard{existing},
		StyleNotes:  "旧文风",
		PlotOutline: "旧主线",
	}

	added, updated := MergeWorldRefresh(&world, WorldRefreshPayload{
		Characters: []WorldRefreshCharacter{
			{
				Name:           "  lin yuan ",
				Identity:       "少年\n剑客",
				Aliases:        WorldAliases{"阿渊", "Lin Yuan", "玄衣"},
				PersonalMemory: "新记忆",
			},
			{
				Name:            "阿渊",
				Goals:           "守护北境",
				PersonalMemory2: "雪夜之约",
			},
			{
				Name:     "苏晚",
				Identity: "医师",
				Aliases:  WorldAliases{"苏晚", "小晚", "小晚"},
			},
		},
		StyleNotes: "旧文风\n短句推进",
		PlotEvents: "石门开启",
	})

	if added != 1 || updated != 2 {
		t.Fatalf("added=%d updated=%d, want added=1 updated=2", added, updated)
	}
	if len(world.Characters) != 2 {
		t.Fatalf("characters=%d, want 2", len(world.Characters))
	}
	lin := world.Characters[0]
	if lin.ID != existing.ID {
		t.Fatalf("matched card replaced: id=%q want %q", lin.ID, existing.ID)
	}
	if lin.Identity != "少年\n剑客" {
		t.Fatalf("identity=%q", lin.Identity)
	}
	if !slices.Equal(lin.Aliases, []string{"阿渊", "玄衣"}) {
		t.Fatalf("aliases=%#v, want [阿渊 玄衣]", lin.Aliases)
	}
	if lin.Goals != "守护北境" {
		t.Fatalf("goals=%q", lin.Goals)
	}
	if lin.PersonalMemory != "旧记忆\n新记忆\n雪夜之约" {
		t.Fatalf("personalMemory=%q", lin.PersonalMemory)
	}

	su := world.Characters[1]
	if su.Name != "苏晚" || su.Identity != "医师" {
		t.Fatalf("new card=%+v", su)
	}
	if !slices.Equal(su.Aliases, []string{"小晚"}) {
		t.Fatalf("new card aliases=%#v, want [小晚]", su.Aliases)
	}

	if world.StyleNotes != "旧文风\n短句推进" {
		t.Fatalf("styleNotes=%q", world.StyleNotes)
	}
	if world.PlotOutline != "旧主线\n石门开启" {
		t.Fatalf("plotOutline=%q", world.PlotOutline)
	}
}

func TestMergeWorldRefreshSkipsBlankNames(t *testing.T) {
	world := WorldBook{Characters: []CharacterCard{NewCharacterCard("林渊")}}
	added, updated := MergeWorldRefresh(&world, WorldRefreshPayload{
		Characters: []WorldRefreshCharacter{
			{Name: "   ", Identity: "无主"},
			{Name: "林渊", Identity: "剑客"},
		},
	})
	if added != 0 || updated != 1 {
		t.Fatalf("added=%d updated=%d, want 0 and 1", added, updated)
	}
	if len(world.Characters) != 1 || world.Characters[0].Identity != "剑客" {
		t.Fatalf("characters=%+v", world.Characters)
	}
}

func TestMergeWorldRefreshAppendsOnlyUnseenProse(t *testing.T) {
	world := WorldBook{
		Characters: []CharacterCard{{
			ID:          "card-1",
			Name:        "林渊",
			Identity:    "少年\n剑客",
			Personality: "冷静",
		}},
		StyleNotes:  "旧文风",
		PlotOutline: "旧主线",
	}

	added, updated := MergeWorldRefresh(&world, WorldRefreshPayload{
		Characters: []WorldRefreshCharacter{{
			Name:        "林渊",
			Identity:    "剑客\n少年\n新设定",
			Personality: "[NO_ADDITIONS]",
		}},
		StyleNotes: "[NO_ADDITIONS]",
		PlotEvents: "旧主线\n新线索",
	})
	if added != 0 || updated != 1 {
		t.Fatalf("added=%d updated=%d, want 0 and 1", added, updated)
	}
	card := world.Characters[0]
	if card.Identity != "少年\n剑客\n新设定" {
		t.Fatalf("identity=%q", card.Identity)
	}
	if card.Personality != "冷静" {
		t.Fatalf("no-additions marker changed personality: %q", card.Personality)
	}
	if world.StyleNotes != "旧文风" {
		t.Fatalf("no-additions marker changed style notes: %q", world.StyleNotes)
	}
	if world.PlotOutline != "旧主线\n新线索" {
		t.Fatalf("plotOutline=%q", world.PlotOutline)
	}
}

func TestWorldCharacterIndexMatchesAlias(t *testing.T) {
	cards := []CharacterCard{
		{Name: "Lin Yuan", Aliases: []string{"阿渊"}},
		{Name: "苏晚", Aliases: []string{"小晚"}},
	}
	tests := []struct {
		name    string
		query   string
		aliases []string
		want    int
	}{
		{name: "canonical name case and space", query: "  linyuan ", want: 0},
		{name: "card alias", query: "阿渊", want: 0},
		{name: "incoming alias", query: "陌生人", aliases: []string{"小 晚"}, want: 1},
		{name: "no match", query: "无名", aliases: []string{"谁"}, want: -1},
		{name: "blank query", query: " ", want: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := WorldCharacterIndex(cards, tt.query, tt.aliases); got != tt.want {
				t.Fatalf("WorldCharacterIndex(%q, %v)=%d, want %d", tt.query, tt.aliases, got, tt.want)
			}
		})
	}
	if got := WorldCharacterIndex(nil, "林渊", nil); got != -1 {
		t.Fatalf("empty cards index=%d, want -1", got)
	}
}

func TestCleanAliasesAndAliasesExceptName(t *testing.T) {
	got := CleanAliases([]string{" 阿渊 ", "阿 渊", "", "   ", "A-yuan", "a-yuan", "Lin Yuan"})
	want := []string{"阿渊", "A-yuan", "Lin Yuan"}
	if !slices.Equal(got, want) {
		t.Fatalf("CleanAliases=%#v, want %#v", got, want)
	}

	got = AliasesExceptName([]string{"林渊", "林 渊", "阿渊"}, "林渊")
	if !slices.Equal(got, []string{"阿渊"}) {
		t.Fatalf("AliasesExceptName=%#v, want [阿渊]", got)
	}

	got = MergeAliases([]string{"阿渊"}, []string{"阿 渊", "玄衣", "玄衣", " "})
	if !slices.Equal(got, []string{"阿渊", "玄衣"}) {
		t.Fatalf("MergeAliases=%#v, want [阿渊 玄衣]", got)
	}

	if got := MergeAliases(nil, nil); len(got) != 0 {
		t.Fatalf("MergeAliases(nil, nil)=%#v, want empty", got)
	}
}

func TestAppendWorldText(t *testing.T) {
	tests := []struct {
		name     string
		existing string
		incoming string
		want     string
	}{
		{name: "empty existing single line", existing: "", incoming: "  剑客  ", want: "剑客"},
		{name: "append unseen lines", existing: "少年", incoming: "少年\n剑客\n\n剑客\n流亡者", want: "少年\n剑客\n流亡者"},
		{name: "trim trailing newlines before append", existing: "少年\n\n", incoming: "剑客", want: "少年\n剑客"},
		{name: "duplicate only", existing: "少年", incoming: " 少年 ", want: "少年"},
		{name: "empty incoming", existing: "少年", incoming: "   ", want: "少年"},
		{name: "no additions marker", existing: "少年", incoming: "[NO_ADDITIONS]", want: "少年"},
		{name: "empty existing multi line", existing: "", incoming: "旧一\n旧二\n旧一", want: "旧一\n旧二"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := AppendWorldText(tt.existing, tt.incoming); got != tt.want {
				t.Fatalf("AppendWorldText(%q, %q)=%q, want %q", tt.existing, tt.incoming, got, tt.want)
			}
		})
	}
}

func TestMergeRefreshProseAndAliasDelta(t *testing.T) {
	dst := "作者改过的设定"
	if !MergeRefreshProse(&dst, "旧一\n旧二", "旧一\n旧二\n新一\n新一") {
		t.Fatal("MergeRefreshProse reported no change for a new line")
	}
	if dst != "作者改过的设定\n新一" {
		t.Fatalf("dst=%q", dst)
	}
	if MergeRefreshProse(&dst, "旧一\n旧二", "旧一\n旧二\n新一") {
		t.Fatalf("MergeRefreshProse appended a duplicate: %q", dst)
	}

	if got := RefreshLineDelta("旧一\n旧二", "旧二\n新一\n新二"); got != "新一\n新二" {
		t.Fatalf("RefreshLineDelta=%q", got)
	}
	if got := AliasDelta([]string{"阿渊"}, []string{"阿 渊", "玄衣", "玄衣"}); !slices.Equal(got, []string{"玄衣"}) {
		t.Fatalf("AliasDelta=%#v, want [玄衣]", got)
	}
}

func TestWorldProseJSONUnmarshal(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want WorldProse
	}{
		{name: "string", raw: `"短句推进。"`, want: "短句推进。"},
		{name: "array joined", raw: `["短句推进。","少形容词。"]`, want: "短句推进。；少形容词。"},
		{name: "empty array", raw: `[]`, want: ""},
		{name: "null", raw: `null`, want: ""},
		{name: "number ignored", raw: `42`, want: ""},
		{name: "object ignored", raw: `{"text":"x"}`, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got WorldProse
			if err := json.Unmarshal([]byte(tt.raw), &got); err != nil {
				t.Fatalf("Unmarshal(%s) error: %v", tt.raw, err)
			}
			if got != tt.want {
				t.Fatalf("Unmarshal(%s)=%q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestWorldAliasesJSONUnmarshal(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want []string
	}{
		{name: "array", raw: `["阿渊","玄衣"]`, want: []string{"阿渊", "玄衣"}},
		{name: "single string", raw: `"阿渊"`, want: []string{"阿渊"}},
		{name: "blank string", raw: `"   "`, want: nil},
		{name: "null", raw: `null`, want: nil},
		{name: "number ignored", raw: `7`, want: nil},
		{name: "object ignored", raw: `{"alias":"阿渊"}`, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got WorldAliases
			if err := json.Unmarshal([]byte(tt.raw), &got); err != nil {
				t.Fatalf("Unmarshal(%s) error: %v", tt.raw, err)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("Unmarshal(%s)=%#v, want %#v", tt.raw, got, tt.want)
			}
		})
	}
}

func TestWorldRefreshPayloadJSONUnmarshal(t *testing.T) {
	raw := `{
		"characters_list": [
			{
				"name": "林渊",
				"identity": ["北境守夜人", "流亡者"],
				"aliases": "阿渊",
				"personal_memory": "旧事",
				"relationshipAttitudes": ["敬重", "戒备"]
			},
			{
				"name": "苏晚",
				"personality": "沉静",
				"aliases": ["小晚", "苏大夫"],
				"personalMemory": "山中采药"
			}
		],
		"style_notes": ["短句推进。", "克制。"],
		"styleNotes": "备用文风",
		"plot_events": "石门开启",
		"plotEvents": "备用字段"
	}`
	var payload WorldRefreshPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if len(payload.Characters) != 0 || len(payload.Characters2) != 2 {
		t.Fatalf("characters=%d characters_list=%d, want 0 and 2", len(payload.Characters), len(payload.Characters2))
	}
	lin := payload.Characters2[0]
	if lin.Identity != "北境守夜人；流亡者" {
		t.Fatalf("identity=%q", lin.Identity)
	}
	if !slices.Equal([]string(lin.Aliases), []string{"阿渊"}) {
		t.Fatalf("aliases=%#v", lin.Aliases)
	}
	if lin.RelationshipAttitudes != "" || lin.RelationshipAttitudes2 != "敬重；戒备" {
		t.Fatalf("relationship attitudes=%q / %q", lin.RelationshipAttitudes, lin.RelationshipAttitudes2)
	}
	if lin.personalMemory() != "旧事" {
		t.Fatalf("personalMemory=%q", lin.personalMemory())
	}
	su := payload.Characters2[1]
	if su.personalMemory() != "山中采药" {
		t.Fatalf("personalMemory fallback=%q", su.personalMemory())
	}
	if su.relationshipAttitudes() != "" {
		t.Fatalf("relationshipAttitudes=%q, want empty", su.relationshipAttitudes())
	}
	if payload.StyleNotes != "短句推进。；克制。" || payload.StyleNotes2 != "备用文风" {
		t.Fatalf("style notes=%q / %q", payload.StyleNotes, payload.StyleNotes2)
	}
	if payload.PlotEvents != "石门开启" || payload.PlotEvents2 != "备用字段" {
		t.Fatalf("plot events=%q / %q", payload.PlotEvents, payload.PlotEvents2)
	}
	if !strings.Contains(string(payload.StyleNotes), "；") {
		t.Fatalf("expected Chinese semicolon join: %q", payload.StyleNotes)
	}
}

func TestWorldRefreshCharacterPrefersPrimaryMemoryFields(t *testing.T) {
	character := WorldRefreshCharacter{
		PersonalMemory:         "主字段",
		PersonalMemory2:        "备用字段",
		RelationshipAttitudes:  "主态度",
		RelationshipAttitudes2: "备态度",
	}
	if got := character.personalMemory(); got != "主字段" {
		t.Fatalf("personalMemory=%q, want 主字段", got)
	}
	if got := character.relationshipAttitudes(); got != "主态度" {
		t.Fatalf("relationshipAttitudes=%q, want 主态度", got)
	}
}

func TestMergeWorldRefreshSnapshotPreservesLiveEdits(t *testing.T) {
	card := NewCharacterCard("林渊")
	card.Identity = "少年"
	card.Aliases = []string{"阿渊"}
	world := WorldBook{
		Characters:  []CharacterCard{card},
		PlotOutline: "旧主线",
		StyleNotes:  "旧文风",
	}
	baseline := SnapshotWorldRefreshBaseline(world)

	refreshed := world
	refreshed.Characters = slices.Clone(world.Characters)
	MergeWorldRefresh(&refreshed, WorldRefreshPayload{Characters: []WorldRefreshCharacter{{
		Name:     "林渊",
		Aliases:  WorldAliases{"玄衣"},
		Identity: "剑客",
	}}})

	live := world
	live.Characters = slices.Clone(world.Characters)
	live.Characters[0].Identity = "少年\n作者新设定"
	live.Characters[0].Aliases = slices.Clone(world.Characters[0].Aliases)
	live.PlotOutline = "旧主线\n作者新线索"

	MergeWorldRefreshSnapshot(&live, refreshed, baseline)

	liveCard := live.Characters[0]
	if !strings.Contains(liveCard.Identity, "作者新设定") || !strings.Contains(liveCard.Identity, "剑客") {
		t.Fatalf("identity lost an edit or the refresh line: %q", liveCard.Identity)
	}
	if !slices.Contains(liveCard.Aliases, "玄衣") || !slices.Contains(liveCard.Aliases, "阿渊") {
		t.Fatalf("aliases=%#v", liveCard.Aliases)
	}
	if live.PlotOutline != "旧主线\n作者新线索" {
		t.Fatalf("plot outline=%q, want %q", live.PlotOutline, "旧主线\n作者新线索")
	}
	if strings.Count(liveCard.Identity, "少年") != 1 {
		t.Fatalf("baseline text was duplicated: %q", liveCard.Identity)
	}
}

func TestMergeWorldRefreshSnapshotRespectsDeletesAndAddsNewCards(t *testing.T) {
	card := NewCharacterCard("林渊")
	world := WorldBook{Characters: []CharacterCard{card}}
	baseline := SnapshotWorldRefreshBaseline(world)
	refreshed := world
	refreshed.Characters = slices.Clone(world.Characters)
	MergeWorldRefresh(&refreshed, WorldRefreshPayload{Characters: []WorldRefreshCharacter{
		{Name: "林渊", Identity: "剑客"},
		{Name: "苏晚", Identity: "医师"},
	}})

	live := WorldBook{}
	MergeWorldRefreshSnapshot(&live, refreshed, baseline)

	if len(live.Characters) != 1 || live.Characters[0].Name != "苏晚" {
		t.Fatalf("characters=%#v, want only the new card", live.Characters)
	}
}

func TestMergeConnectedCharactersTransitive(t *testing.T) {
	cards := []CharacterCard{
		{
			ID:           "c1",
			Name:         "林渊",
			Identity:     "剑修",
			VoiceSamples: []string{"拔剑吧。"},
			Memories:     []CharacterMemory{{Content: "雪夜启程"}},
		},
		{
			ID:            "c2",
			Name:          "玄衣",
			Personality:   "沉稳",
			CustomEntries: []CharacterCardCustomEntry{{Title: "佩剑", Body: "青霜"}},
		},
		{
			ID:           "c3",
			Name:         "阿渊",
			Aliases:      []string{"林渊", "玄衣"},
			Goals:        "守护北境",
			VoiceSamples: []string{"拔剑吧。", "我不退。"},
		},
		{
			ID:       "c4",
			Name:     "苏清",
			Identity: "医修",
		},
	}
	merged := MergeConnectedCharacters(cards)
	if len(merged) != 2 {
		t.Fatalf("expected 2 connected components, got %d: %+v", len(merged), merged)
	}
	lin := merged[0]
	if lin.ID != "c1" || lin.Name != "林渊" {
		t.Fatalf("unexpected primary card: %+v", lin)
	}
	if !slices.Contains(lin.Aliases, "玄衣") || !slices.Contains(lin.Aliases, "阿渊") {
		t.Fatalf("missing transitive aliases: %+v", lin.Aliases)
	}
	if lin.Identity != "剑修" || lin.Personality != "沉稳" || lin.Goals != "守护北境" {
		t.Fatalf("missing merged traits: %+v", lin)
	}
	if len(lin.VoiceSamples) != 2 || len(lin.Memories) != 1 || len(lin.CustomEntries) != 1 {
		t.Fatalf("missing merged slices: %+v", lin)
	}
	if merged[1].Name != "苏清" {
		t.Fatalf("unrelated card altered: %+v", merged[1])
	}
}

func TestWorldStringListUnmarshal(t *testing.T) {
	var list WorldStringList
	if err := json.Unmarshal([]byte(`[{"title":"决战","summary":"石桥交锋"},"余波未平","[NO_ADDITIONS]"]`), &list); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	want := []string{"决战：石桥交锋", "余波未平"}
	if !slices.Equal([]string(list), want) {
		t.Fatalf("got %#v, want %#v", list, want)
	}
}
