package app

import (
	"testing"

	"frthink/internal/core/models"
)

func TestMergeSharedSourcesKeepsNewest(t *testing.T) {
	local := []models.LocalSourceDocument{
		{ID: "a", Name: "旧", Content: "old", ImportedAt: 1},
		{ID: "b", Name: "保留", Content: "keep", ImportedAt: 5},
	}
	incoming := []models.LocalSourceDocument{
		{ID: "a", Name: "新", Content: "new", ImportedAt: 2},
		{ID: "c", Name: "新增", Content: "added", ImportedAt: 3},
	}
	merged := mergeSharedSources(local, incoming)
	if len(merged) != 3 {
		t.Fatalf("merged = %+v", merged)
	}
	byID := map[string]models.LocalSourceDocument{}
	for _, doc := range merged {
		byID[doc.ID] = doc
	}
	if byID["a"].Content != "new" || byID["b"].Content != "keep" || byID["c"].Content != "added" {
		t.Fatalf("merged = %+v", merged)
	}

	merged = mergeSharedSources(merged, []models.LocalSourceDocument{
		{ID: "a", Name: "更旧", Content: "older", ImportedAt: 0},
	})
	for _, doc := range merged {
		if doc.ID == "a" && doc.Content != "new" {
			t.Fatalf("older document replaced the newer one: %+v", doc)
		}
	}

	// Equal stamps keep the local copy, so an archive cannot undo an edit
	// whose clock landed on the same millisecond.
	tied := mergeSharedSources(
		[]models.LocalSourceDocument{{ID: "a", Content: "local", ImportedAt: 5}},
		[]models.LocalSourceDocument{{ID: "a", Content: "archive", ImportedAt: 5}},
	)
	if tied[0].Content != "local" {
		t.Fatalf("the archive won a tie: %+v", tied[0])
	}
}

// Saving an edit advances the stamp used by the archive merge.
func TestEditingASharedSourceAdvancesItsTimestamp(t *testing.T) {
	a := newTestApp(t)
	a.sharedSources = []models.LocalSourceDocument{{
		ID: "s1", Name: "旧", Content: "旧内容", ImportedAt: 1,
		SendWholeSource: true, PromptStartCodePoint: -1, PromptEndCodePoint: -1,
	}}
	a.sharedSourceDraft = a.sharedSources[0]
	a.sharedSourceIsNew = false
	a.sharedSourceDraft.Name = "新"
	a.sharedSourceDraft.Content = "新内容"

	a.saveSharedSourceDraft()

	if len(a.sharedSources) != 1 || a.sharedSources[0].Content != "新内容" {
		t.Fatalf("shared sources = %+v", a.sharedSources)
	}
	if a.sharedSources[0].ImportedAt <= 1 {
		t.Fatalf("ImportedAt did not advance: %d", a.sharedSources[0].ImportedAt)
	}
}
