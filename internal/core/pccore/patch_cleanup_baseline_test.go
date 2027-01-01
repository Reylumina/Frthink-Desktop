package pccore

import (
	"reflect"
	"testing"
	"time"

	"frthink/internal/core/models"
)

func TestBaselineVerifiedPatchFallbacksAndDedup(t *testing.T) {
	patch := BuildVerifiedPatch(baselinePatchFallbackResults(), nil, 9)
	checkVerifiedPatchFallbackIdentity(t, patch)
	checkVerifiedPatchFallbackCollections(t, patch)
	checkVerifiedPatchFallbackStats(t, patch)
}

func baselinePatchFallbackResults() []models.WorldRefreshPayload {
	return []models.WorldRefreshPayload{
		{
			Characters2: []models.WorldRefreshCharacter{{
				Name:                  " Bob ",
				PersonalMemory:        "旧记忆",
				PersonalMemory2:       "新记忆",
				RelationshipAttitudes: " 朋友 ",
			}},
			StyleNotes:  models.WorldProse(""),
			StyleNotes2: models.WorldProse(" 克制 "),
			PlotEvents:  models.WorldProse(""),
			PlotEvents2: models.WorldProse("事件一"),
			Relations:   models.WorldStringList{" 朋友 ", "Bob: 朋友", "朋友", ""},
			Techniques:  models.WorldStringList{" 留白 ", "留白", ""},
			Events:      models.WorldStringList{"事件二", "事件一"},
			Promises:    models.WorldStringList{"承诺"},
			Unresolved:  models.WorldStringList{"疑点"},
		},
		{NoAdditions: true},
	}
}

func checkVerifiedPatchFallbackIdentity(t *testing.T, patch models.VerifiedPatch) {
	t.Helper()
	if patch.Cursor.ProcessedUTF16 != 9 {
		t.Fatalf("cursor = %+v", patch.Cursor)
	}
	if len(patch.Characters) != 1 || patch.Characters[0].Name != "Bob" ||
		patch.Characters[0].PersonalMemory != "旧记忆新记忆" ||
		patch.Characters[0].RelationshipAttitudes != "朋友" {
		t.Fatalf("characters = %+v", patch.Characters)
	}
}

func checkVerifiedPatchFallbackCollections(t *testing.T, patch models.VerifiedPatch) {
	t.Helper()
	if want := []string{"朋友", "Bob: 朋友"}; !reflect.DeepEqual(patch.Relationships, want) {
		t.Fatalf("relationships = %#v, want %#v", patch.Relationships, want)
	}
	if patch.Imitation == nil || patch.Imitation.TemplateAppend != "克制\n技法：留白" {
		t.Fatalf("imitation = %+v", patch.Imitation)
	}
	if patch.PlotOverview != "事件一；事件二；[伏笔/承诺] 承诺；[未解疑点] 疑点" || len(patch.PlotEvents) != 4 {
		t.Fatalf("plot overview = %q events = %+v", patch.PlotOverview, patch.PlotEvents)
	}
}

func checkVerifiedPatchFallbackStats(t *testing.T, patch models.VerifiedPatch) {
	t.Helper()
	if patch.Stats.TotalChunkCount != 2 || patch.Stats.ValidChunkCount != 1 ||
		patch.Stats.EmptyChunkCount != 1 || patch.Stats.EffectiveChunkCoverage != 0.5 ||
		patch.Stats.VerifiedAtoms != 5 || patch.Stats.NewAtoms != 5 {
		t.Fatalf("stats = %+v", patch.Stats)
	}
	if _, err := time.Parse(time.RFC3339, patch.Stats.GeneratedAt); err != nil {
		t.Fatalf("GeneratedAt = %q: %v", patch.Stats.GeneratedAt, err)
	}
}

func TestBaselineVerifiedPatchCharacterRelationshipsAfterCap(t *testing.T) {
	baseline := &models.DistillationBaseline{
		Characters:    []models.CharacterCard{{ID: "old-1", Name: "Alice"}},
		MaxCharacters: 1,
	}
	results := []models.WorldRefreshPayload{{
		Characters: []models.WorldRefreshCharacter{
			{Name: "Bob", RelationshipAttitudes: "疏远"},
			{Name: "Alice", RelationshipAttitudes: "信任"},
		},
		Relations: models.WorldStringList{"旧关系"},
	}}
	patch := BuildVerifiedPatch(results, baseline, 0)
	if len(patch.Characters) != 1 || patch.Characters[0].Name != "Alice" {
		t.Fatalf("characters = %+v", patch.Characters)
	}
	want := []string{"旧关系", "Alice: 信任"}
	if !reflect.DeepEqual(patch.Relationships, want) {
		t.Fatalf("relationships = %#v, want %#v", patch.Relationships, want)
	}
}
