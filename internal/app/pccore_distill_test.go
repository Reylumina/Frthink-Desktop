package app

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/pccore"
	"frthink/internal/core/workflow"
)

func TestBuildVerifiedPatch(t *testing.T) {
	baseline := &models.DistillationBaseline{
		SourceID:         "src-1",
		BaselineRevision: 2,
		SourceSHA256:     "deadbeef",
		Characters: []models.CharacterCard{
			{ID: "card-lin", Name: "林渊", Identity: "北境守夜人"},
		},
	}
	results := []models.WorldRefreshPayload{
		{
			Characters: []models.WorldRefreshCharacter{
				{Name: "林渊", Identity: "南境流亡者", Goals: "寻找真相"},
				{Name: "苏清", Identity: "剑修", Aliases: []string{"阿清"}},
			},
			StyleNotes: "短句推进，少形容词。",
			PlotEvents: "林渊推开石门发现密室。",
		},
	}

	patch := pccore.BuildVerifiedPatch(results, baseline, 120)
	if patch.SchemaVersion != models.DistillationPatchSchemaVersion {
		t.Fatalf("unexpected schemaVersion %q", patch.SchemaVersion)
	}
	if len(patch.Characters) != 2 || len(patch.PlotEvents) != 1 || patch.Stats.NewAtoms != 3 || patch.Stats.HighOpenConflicts != 1 {
		t.Fatalf("unexpected stats: chars=%d events=%d stats=%+v", len(patch.Characters), len(patch.PlotEvents), patch.Stats)
	}
	if patch.Imitation == nil || patch.Imitation.TemplateAppend == "" {
		t.Fatalf("expected ImitationPatch.TemplateAppend")
	}
	if patch.Conflicts[0].Subject != "林渊" || patch.Conflicts[0].Priority != "high" {
		t.Fatalf("unexpected conflict: %+v", patch.Conflicts[0])
	}

	// Verify applyVerifiedPatch merges characters, events, and style template.
	world := models.NewWorldBook()
	ac, ae := pccore.ApplyVerifiedPatch(&world, patch, true)
	if ac != 2 || ae != 1 || len(world.Characters) != 2 || len(world.Events) != 1 || world.StyleTemplate == "" {
		t.Fatalf("unexpected applyVerifiedPatch result: ac=%d ae=%d chars=%d events=%d style=%q",
			ac, ae, len(world.Characters), len(world.Events), world.StyleTemplate)
	}
}

func TestApplyVerifiedPatchMatchesAliasesAndDedupesLines(t *testing.T) {
	world := models.NewWorldBook()
	existing := models.NewCharacterCard("林渊")
	existing.Aliases = []string{"阿渊"}
	existing.Identity = "北境守夜人"
	world.Characters = append(world.Characters, existing)

	patch := models.VerifiedPatch{Characters: []models.CharacterPatch{{
		Name:     "阿渊",
		Aliases:  []string{"阿渊", "守夜人"},
		Identity: "北境守夜人\n南境流亡者",
	}}}
	added, _ := pccore.ApplyVerifiedPatch(&world, patch, true)
	if added != 0 || len(world.Characters) != 1 {
		t.Fatalf("alias match added a duplicate: added=%d chars=%d", added, len(world.Characters))
	}
	got := world.Characters[0]
	if got.Identity != "北境守夜人\n南境流亡者" {
		t.Fatalf("identity = %q", got.Identity)
	}
	if strings.Join(got.Aliases, ",") != "阿渊,守夜人" {
		t.Fatalf("aliases = %v", got.Aliases)
	}
}

func TestLocalQuoteRatioEvidencesAndLoopback(t *testing.T) {
	sample := "第一章 初遇\n林渊说道：「你好。」\n苏清点头。"
	ratio := pccore.ComputeLocalQuoteRatio(sample)
	if ratio <= 0 || ratio >= 1 {
		t.Fatalf("expected 0 < quoteRatio < 1, got %v", ratio)
	}
	refs := pccore.ExtractChapterEvidences(sample)
	if len(refs) == 0 || refs[0].Quote == "" {
		t.Fatalf("expected non-empty chapter evidences, got %+v", refs)
	}
	if !workflow.IsLoopbackBaseURL("http://127.0.0.1:11434/v1") || !workflow.IsLoopbackBaseURL("http://localhost:1234/v1") {
		t.Fatalf("expected loopback URLs to be recognized")
	}
	if workflow.IsLoopbackBaseURL("https://api.deepseek.com") {
		t.Fatalf("did not expect remote URL to be loopback")
	}
}
