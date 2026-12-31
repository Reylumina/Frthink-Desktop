package pccore

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"frthink/internal/core/models"
)

func TestBuildVerifiedPatchMergesPayloads(t *testing.T) {
	baseline := &models.DistillationBaseline{
		SourceID:         "src-1",
		BaselineRevision: 2,
		SourceSHA256:     "deadbeef",
		Characters: []models.CharacterCard{
			{ID: "card-lin", Name: "林渊", Identity: "北境守夜人"},
		},
	}
	longEvent := "苏清在雪夜追上林渊并交出一枚刻着旧王朝纹样的铜印林渊沉默良久"
	results := []models.WorldRefreshPayload{
		{
			Characters: []models.WorldRefreshCharacter{
				{Name: " 林渊 ", Identity: "南境流亡者", Goals: "寻找真相"},
				{Name: "苏清", Identity: " 剑修 ", Aliases: []string{"阿清"}},
			},
			StyleNotes: "短句推进，少形容词。",
			PlotEvents: "林渊推开石门发现密室。",
		},
		{
			Characters2: []models.WorldRefreshCharacter{
				{Name: "林渊", Aliases: []string{"阿渊"}, Goals: "寻找真相", Voice: "低沉"},
			},
			StyleNotes2: "对白克制。",
			PlotEvents2: models.WorldProse(longEvent),
		},
		{NoAdditions: true},
	}

	patch := BuildVerifiedPatch(results, baseline, 120)
	if patch.SchemaVersion != models.DistillationPatchSchemaVersion {
		t.Fatalf("schemaVersion = %q, want %q", patch.SchemaVersion, models.DistillationPatchSchemaVersion)
	}
	if patch.SourceID != "src-1" || patch.BaselineRevision != 2 || patch.BaselineSHA256 != "deadbeef" {
		t.Fatalf("baseline refs = %q/%d/%q", patch.SourceID, patch.BaselineRevision, patch.BaselineSHA256)
	}
	if patch.Cursor.ProcessedUTF16 != 120 {
		t.Fatalf("cursor = %d, want 120", patch.Cursor.ProcessedUTF16)
	}
	if len(patch.Characters) != 2 {
		t.Fatalf("characters = %d, want 2", len(patch.Characters))
	}
	lin := patch.Characters[0]
	if lin.ID != "card-lin" || lin.Name != "林渊" || !lin.AppendOnly {
		t.Fatalf("unexpected 林渊 patch: %+v", lin)
	}
	if lin.Identity != "南境流亡者" || lin.Goals != "寻找真相" || lin.Voice != "低沉" {
		t.Fatalf("unexpected 林渊 fields: %+v", lin)
	}
	if !slices.Equal(lin.Aliases, []string{"阿渊"}) {
		t.Fatalf("林渊 aliases = %v", lin.Aliases)
	}
	su := patch.Characters[1]
	if su.ID == "" || su.ID == "card-lin" || su.Name != "苏清" || su.Identity != "剑修" || !su.AppendOnly {
		t.Fatalf("unexpected 苏清 patch: %+v", su)
	}
	if !slices.Equal(su.Aliases, []string{"阿清"}) {
		t.Fatalf("苏清 aliases = %v", su.Aliases)
	}
	if len(patch.Conflicts) != 1 {
		t.Fatalf("conflicts = %d, want 1", len(patch.Conflicts))
	}
	conflict := patch.Conflicts[0]
	if conflict.ConflictID == "" || conflict.Kind != "character_identity" || conflict.Priority != "high" || conflict.Subject != "林渊" {
		t.Fatalf("unexpected conflict: %+v", conflict)
	}
	if !strings.Contains(conflict.Detail, "北境守夜人") || !strings.Contains(conflict.Detail, "南境流亡者") {
		t.Fatalf("conflict detail = %q", conflict.Detail)
	}
	if len(patch.PlotEvents) != 2 {
		t.Fatalf("plot events = %d, want 2", len(patch.PlotEvents))
	}
	first := patch.PlotEvents[0]
	if first.ID == "" || first.Title != "林渊推开石门发现密室。" || first.Development != "林渊推开石门发现密室。" || !first.AppendOnly {
		t.Fatalf("unexpected first event: %+v", first)
	}
	second := patch.PlotEvents[1]
	if second.ID == "" || second.Title != string([]rune(longEvent)[:24]) || second.Development != longEvent || !second.AppendOnly {
		t.Fatalf("unexpected second event: %+v", second)
	}
	if patch.Imitation == nil || patch.Imitation.TemplateAppend != "短句推进，少形容词。\n对白克制。" {
		t.Fatalf("imitation = %+v", patch.Imitation)
	}
	if patch.Stats.Rounds != 1 || patch.Stats.VerifiedAtoms != 4 || patch.Stats.NewAtoms != 4 ||
		patch.Stats.EvidenceCoverage != 1.0 || patch.Stats.HighOpenConflicts != 1 {
		t.Fatalf("unexpected stats: %+v", patch.Stats)
	}
	if patch.Stats.TotalChunkCount != 3 || patch.Stats.ValidChunkCount != 2 || patch.Stats.EmptyChunkCount != 1 {
		t.Fatalf("unexpected chunk stats: %+v", patch.Stats)
	}
	if patch.Stats.EffectiveChunkCoverage < 0.66 || patch.Stats.EffectiveChunkCoverage > 0.67 {
		t.Fatalf("unexpected effective coverage: %v", patch.Stats.EffectiveChunkCoverage)
	}
	if !strings.Contains(patch.PlotOverview, "林渊推开石门发现密室。") {
		t.Fatalf("unexpected plotOverview: %q", patch.PlotOverview)
	}
	if _, err := time.Parse(time.RFC3339, patch.Stats.GeneratedAt); err != nil {
		t.Fatalf("generatedAt %q: %v", patch.Stats.GeneratedAt, err)
	}
}

func TestBuildVerifiedPatchEdgeCases(t *testing.T) {
	empty := BuildVerifiedPatch(nil, nil, 7)
	if empty.SchemaVersion != models.DistillationPatchSchemaVersion || empty.Cursor.ProcessedUTF16 != 7 {
		t.Fatalf("unexpected empty patch: %+v", empty)
	}
	if empty.Characters != nil || empty.PlotEvents != nil || empty.Conflicts != nil || empty.Imitation != nil {
		t.Fatalf("expected nil collections, got %+v", empty)
	}
	if empty.Stats.NewAtoms != 0 || empty.Stats.HighOpenConflicts != 0 || empty.Stats.GeneratedAt == "" {
		t.Fatalf("unexpected empty stats: %+v", empty.Stats)
	}

	baseline := &models.DistillationBaseline{
		Characters: []models.CharacterCard{
			{ID: "card-qing", Name: "阿青", Identity: ""},
		},
	}
	results := []models.WorldRefreshPayload{{
		Characters2: []models.WorldRefreshCharacter{
			{Name: "阿青", Identity: "药阁弟子"},
		},
		StyleNotes2: "白描。",
		PlotEvents2: "阿青采药归来。",
	}}
	patch := BuildVerifiedPatch(results, baseline, 42)
	if len(patch.Characters) != 1 || patch.Characters[0].ID != "card-qing" || patch.Characters[0].Identity != "药阁弟子" {
		t.Fatalf("unexpected fallback character: %+v", patch.Characters)
	}
	if len(patch.Conflicts) != 0 {
		t.Fatalf("empty baseline identity should not conflict: %+v", patch.Conflicts)
	}
	if patch.Imitation == nil || patch.Imitation.TemplateAppend != "白描。" {
		t.Fatalf("fallback style = %+v", patch.Imitation)
	}
	if len(patch.PlotEvents) != 1 || patch.PlotEvents[0].Title != "阿青采药归来。" {
		t.Fatalf("fallback events = %+v", patch.PlotEvents)
	}
	if patch.Stats.VerifiedAtoms != 2 || patch.Stats.NewAtoms != 2 || patch.Stats.HighOpenConflicts != 0 {
		t.Fatalf("unexpected stats: %+v", patch.Stats)
	}
}

func TestApplyVerifiedPatchMergesAndAdds(t *testing.T) {
	world := models.NewWorldBook()
	world.Characters = append(world.Characters, models.CharacterCard{
		ID:       "card-lin",
		Name:     "林渊",
		Aliases:  []string{"阿渊"},
		Identity: "北境守夜人",
		Goals:    "守门",
	})
	world.Events = append(world.Events, models.EventCard{ID: "ev-old", Title: "旧事"})
	world.StyleTemplate = "短句。"

	eventChars := []string{"林渊", "苏清"}
	patch := models.VerifiedPatch{
		Characters: []models.CharacterPatch{
			{
				Name:                  "阿渊",
				Aliases:               []string{"阿渊", "守夜人"},
				Identity:              "北境守夜人\n南境流亡者",
				Personality:           "冷静",
				Voice:                 "低沉",
				Goals:                 "守门\n寻找真相",
				PersonalMemory:        "记得雪夜",
				RelationshipAttitudes: "信任苏清",
			},
			{
				Name:     " 苏清 ",
				Aliases:  []string{"苏清", "阿清"},
				Identity: "剑修",
			},
			{Name: "   ", Identity: "ignored"},
		},
		PlotEvents: []models.PlotEventPatch{
			{Title: "旧事", Development: "duplicate"},
			{
				Title:       " 新事 ",
				Scene:       "雪夜",
				Characters:  eventChars,
				Cause:       "寻印",
				Development: "二人入山",
				Consequence: "得印",
			},
			{Title: " ", Development: "ignored"},
		},
		Imitation: &models.ImitationPatch{TemplateAppend: "短句。\n对白克制。"},
	}

	addedChars, addedEvents := ApplyVerifiedPatch(&world, patch, true)
	if addedChars != 1 || addedEvents != 1 {
		t.Fatalf("added = %d/%d, want 1/1", addedChars, addedEvents)
	}
	if len(world.Characters) != 2 || len(world.Events) != 2 {
		t.Fatalf("world sizes = %d/%d, want 2/2", len(world.Characters), len(world.Events))
	}
	lin := world.Characters[0]
	if lin.ID != "card-lin" || lin.Name != "林渊" {
		t.Fatalf("existing card identity changed: %+v", lin)
	}
	if !slices.Equal(lin.Aliases, []string{"阿渊", "守夜人"}) {
		t.Fatalf("林渊 aliases = %v", lin.Aliases)
	}
	if lin.Identity != "北境守夜人\n南境流亡者" || lin.Goals != "守门\n寻找真相" ||
		lin.Personality != "冷静" || lin.Voice != "低沉" ||
		lin.PersonalMemory != "记得雪夜" || lin.RelationshipAttitudes != "信任苏清" {
		t.Fatalf("林渊 fields = %+v", lin)
	}
	if lin.UpdatedAt.IsZero() {
		t.Fatalf("林渊 UpdatedAt was not refreshed")
	}
	su := world.Characters[1]
	if su.ID == "" || su.Name != "苏清" || su.Identity != "剑修" || !slices.Equal(su.Aliases, []string{"阿清"}) {
		t.Fatalf("unexpected 苏清 card: %+v", su)
	}
	if su.UpdatedAt.IsZero() {
		t.Fatalf("苏清 UpdatedAt was not set")
	}
	ev := world.Events[1]
	if ev.ID == "" || ev.Title != "新事" || ev.Scene != "雪夜" || ev.Cause != "寻印" ||
		ev.Development != "二人入山" || ev.Consequence != "得印" {
		t.Fatalf("unexpected event: %+v", ev)
	}
	if !slices.Equal(ev.Characters, []string{"林渊", "苏清"}) {
		t.Fatalf("event characters = %v", ev.Characters)
	}
	patch.PlotEvents[1].Characters[0] = "changed"
	if ev.Characters[0] != "林渊" {
		t.Fatalf("event characters share patch slice: %v", ev.Characters)
	}
	if world.StyleTemplate != "短句。\n对白克制。" {
		t.Fatalf("style template = %q", world.StyleTemplate)
	}
}

func TestApplyVerifiedPatchConflictGate(t *testing.T) {
	buildWorld := func() models.WorldBook {
		world := models.NewWorldBook()
		world.Characters = append(world.Characters, models.CharacterCard{
			ID:       "card-lin",
			Name:     "林渊",
			Aliases:  []string{"阿渊"},
			Identity: "北境守夜人",
			Goals:    "守门",
		})
		return world
	}
	patch := models.VerifiedPatch{
		Conflicts: []models.ConflictCase{
			{ConflictID: "cf-1", Kind: "character_identity", Priority: "high", Subject: "林渊"},
		},
		Characters: []models.CharacterPatch{
			{Name: "阿渊", Aliases: []string{"林渊"}, Identity: "南境流亡者", Goals: "寻找真相"},
		},
		PlotEvents: []models.PlotEventPatch{
			{Title: "新事", Development: "二人入山"},
		},
		Imitation: &models.ImitationPatch{TemplateAppend: "对白克制。"},
	}

	held := buildWorld()
	addedChars, addedEvents := ApplyVerifiedPatch(&held, patch, false)
	if addedChars != 0 || addedEvents != 1 {
		t.Fatalf("held added = %d/%d, want 0/1", addedChars, addedEvents)
	}
	if held.Characters[0].Identity != "北境守夜人" || held.Characters[0].Goals != "守门" {
		t.Fatalf("conflict character changed while held: %+v", held.Characters[0])
	}
	if len(held.Events) != 1 || held.StyleTemplate != "对白克制。" {
		t.Fatalf("non-conflict fields were not applied: events=%d style=%q", len(held.Events), held.StyleTemplate)
	}

	merged := buildWorld()
	addedChars, addedEvents = ApplyVerifiedPatch(&merged, patch, true)
	if addedChars != 0 || addedEvents != 1 {
		t.Fatalf("merged added = %d/%d, want 0/1", addedChars, addedEvents)
	}
	if merged.Characters[0].Identity != "北境守夜人\n南境流亡者" || merged.Characters[0].Goals != "守门\n寻找真相" {
		t.Fatalf("conflict character not merged: %+v", merged.Characters[0])
	}
	if !slices.Equal(merged.Characters[0].Aliases, []string{"阿渊"}) {
		t.Fatalf("alias list = %v", merged.Characters[0].Aliases)
	}
}

func TestUTF16OffsetConversions(t *testing.T) {
	text := "A😀林B"
	for _, tc := range []struct {
		offset int
		want   int
	}{
		{-3, 0}, {0, 0}, {1, 1}, {2, 2}, {3, 2}, {4, 3}, {5, 4}, {9, 4},
	} {
		if got := RuneIndexForUTF16Offset(text, tc.offset); got != tc.want {
			t.Errorf("RuneIndexForUTF16Offset(%q, %d) = %d, want %d", text, tc.offset, got, tc.want)
		}
	}
	for _, tc := range []struct {
		runeIdx int
		want    int
	}{
		{-1, 0}, {0, 0}, {1, 1}, {2, 3}, {3, 4}, {4, 5}, {8, 5},
	} {
		if got := UTF16OffsetForRuneIndex(text, tc.runeIdx); got != tc.want {
			t.Errorf("UTF16OffsetForRuneIndex(%q, %d) = %d, want %d", text, tc.runeIdx, got, tc.want)
		}
	}
}

func TestComputeLocalQuoteRatio(t *testing.T) {
	for _, tc := range []struct {
		name string
		text string
		want float64
	}{
		{"empty", "", 0},
		{"whitespace", " \t\n\r ", 0},
		{"unquoted", "林渊点头。", 0},
		{"corner quotes", "林渊说：「你好。」", 3.0 / 9.0},
		{"newline resets quote", "「未闭合\n之后不引用", 3.0 / 9.0},
		{"ascii and guillemets", `"你好" «世界»`, 4.0 / 8.0},
		{"double corner quotes", "『小声』", 2.0 / 4.0},
		{"straight double quote", `"hi"`, 2.0 / 4.0},
		{"spaces skipped", " 「你好」 ", 2.0 / 4.0},
		{"unclosed quote", "「你好", 2.0 / 3.0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ComputeLocalQuoteRatio(tc.text)
			if math.Abs(got-tc.want) > 1e-12 {
				t.Fatalf("ComputeLocalQuoteRatio(%q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}

func TestExtractChapterEvidences(t *testing.T) {
	if refs := ExtractChapterEvidences(""); refs != nil {
		t.Fatalf("empty text refs = %+v, want nil", refs)
	}

	short := "  一段开头。\n第二段。  "
	refs := ExtractChapterEvidences(short)
	if len(refs) != 1 {
		t.Fatalf("short refs = %d, want 1", len(refs))
	}
	if refs[0].EvidenceID == "" || refs[0].StartUTF16 != 0 || refs[0].EndUTF16 != models.UTF16Length(short) {
		t.Fatalf("unexpected short ref: %+v", refs[0])
	}
	if refs[0].Quote != "一段开头。\n第二段。" {
		t.Fatalf("short quote = %q", refs[0].Quote)
	}

	long := strings.Repeat("甲", 100)
	refs = ExtractChapterEvidences(long)
	if len(refs) != 1 || refs[0].StartUTF16 != 0 || refs[0].EndUTF16 != 80 || refs[0].Quote != strings.Repeat("甲", 80) {
		t.Fatalf("unexpected leading window: %+v", refs)
	}

	withChapters := "前言😀\n第一章 启程\n正文内容😀。\n第二章 风雪\n收尾。"
	firstPrefix := "前言😀\n"
	secondPrefix := "前言😀\n第一章 启程\n正文内容😀。\n"
	refs = ExtractChapterEvidences(withChapters)
	if len(refs) != 2 {
		t.Fatalf("chapter refs = %d, want 2", len(refs))
	}
	if refs[0].StartUTF16 != models.UTF16Length(firstPrefix) {
		t.Fatalf("first start = %d, want %d", refs[0].StartUTF16, models.UTF16Length(firstPrefix))
	}
	if refs[0].Quote != strings.TrimSpace(withChapters[len(firstPrefix):]) {
		t.Fatalf("first quote = %q", refs[0].Quote)
	}
	if refs[1].StartUTF16 != models.UTF16Length(secondPrefix) {
		t.Fatalf("second start = %d, want %d", refs[1].StartUTF16, models.UTF16Length(secondPrefix))
	}
	if refs[1].Quote != strings.TrimSpace(withChapters[len(secondPrefix):]) {
		t.Fatalf("second quote = %q", refs[1].Quote)
	}
	if refs[0].EndUTF16 <= refs[0].StartUTF16 || refs[0].EvidenceID == refs[1].EvidenceID {
		t.Fatalf("unexpected evidence bounds/ids: %+v", refs)
	}

	var b strings.Builder
	for i := range 25 {
		fmt.Fprintf(&b, "第%d章 标题%d\n正文%d\n", i+1, i+1, i+1)
	}
	many := b.String()
	chapters := models.ScanChapters(many)
	if len(chapters) != 25 {
		t.Fatalf("fixture chapters = %d, want 25", len(chapters))
	}
	refs = ExtractChapterEvidences(many)
	if len(refs) != 24 {
		t.Fatalf("many refs = %d, want 24", len(refs))
	}
	if refs[0].StartUTF16 != chapters[0].Location || refs[23].StartUTF16 != chapters[23].Location {
		t.Fatalf("many starts = %d/%d, want %d/%d",
			refs[0].StartUTF16, refs[23].StartUTF16, chapters[0].Location, chapters[23].Location)
	}
}

func TestBuildVerifiedPatchMultiProductAndMaxCharacters(t *testing.T) {
	baseline := &models.DistillationBaseline{
		MaxCharacters: 2,
		Characters: []models.CharacterCard{
			{ID: "c-lin", Name: "林渊"},
		},
	}
	results := []models.WorldRefreshPayload{
		{
			Characters: []models.WorldRefreshCharacter{
				{Name: "甲", Identity: "路人"},
				{Name: "林渊", Identity: "剑修"},
				{Name: "苏清", Identity: "医修", Personality: "冷静果断", Goals: "查明真相"},
			},
			Relations:  models.WorldStringList{"林渊-苏清：互相扶持", "林渊-苏清：互相扶持"},
			Events:     models.WorldStringList{"石桥立誓"},
			Techniques: models.WorldStringList{"白描克制"},
			Promises:   models.WorldStringList{"十日后重逢"},
			Unresolved: models.WorldStringList{"玉佩来历"},
		},
	}
	patch := BuildVerifiedPatch(results, baseline, 100)
	if len(patch.Characters) != 2 {
		t.Fatalf("expected 2 capped characters, got %d: %+v", len(patch.Characters), patch.Characters)
	}
	if patch.Characters[0].Name != "林渊" || patch.Characters[1].Name != "苏清" {
		t.Fatalf("expected baseline 林渊 + detailed 苏清 kept, got %+v", patch.Characters)
	}
	if len(patch.Relationships) != 1 || patch.Relationships[0] != "林渊-苏清：互相扶持" {
		t.Fatalf("unexpected deduped relationships: %+v", patch.Relationships)
	}
	if len(patch.PlotEvents) != 3 {
		t.Fatalf("expected 3 events (event+promise+unresolved), got %+v", patch.PlotEvents)
	}
	if patch.Imitation == nil || !strings.Contains(patch.Imitation.TemplateAppend, "技法：白描克制") {
		t.Fatalf("unexpected imitation patch: %+v", patch.Imitation)
	}
}
