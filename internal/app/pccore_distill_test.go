package app

import (
	"testing"

	"frthink/internal/core/models"
)

func TestBuildVerifiedPatchFromWorldRefresh(t *testing.T) {
	baseline := &models.DistillationBaseline{
		SourceID:         "src-1",
		BaselineRevision: 2,
		SourceSHA256:     "deadbeef",
		Characters: []models.CharacterCard{
			{ID: "card-lin", Name: "林渊", Identity: "北境守夜人"},
		},
	}
	results := []worldRefreshPayload{
		{
			Characters: []worldRefreshCharacter{
				{Name: "林渊", Identity: "南境流亡者", Goals: "寻找真相"},
				{Name: "苏清", Identity: "剑修", Aliases: []string{"阿清"}},
			},
			StyleNotes: "短句推进，少形容词。",
			PlotEvents: "林渊推开石门发现密室。",
		},
	}

	patch := buildVerifiedPatchFromWorldRefresh(results, baseline, 120)
	if patch.SchemaVersion != models.DistillationPatchSchemaVersion {
		t.Fatalf("unexpected schemaVersion %q", patch.SchemaVersion)
	}
	if patch.Stats.CharactersAdded != 2 || patch.Stats.EventsAdded != 1 || patch.Stats.ConflictsCount != 1 {
		t.Fatalf("unexpected stats: %+v", patch.Stats)
	}
	if patch.Imitation == nil || patch.Imitation.TemplateAppend == "" {
		t.Fatalf("expected ImitationPatch.TemplateAppend")
	}
	if patch.Conflicts[0].Subject != "林渊" || patch.Conflicts[0].Priority != "high" {
		t.Fatalf("unexpected conflict: %+v", patch.Conflicts[0])
	}
}
