package app

import (
	"bytes"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/engine/workspace"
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
	a.sharedSources.docs = []models.LocalSourceDocument{{
		ID: "s1", Name: "旧", Content: "旧内容", ImportedAt: 1,
		SendWholeSource: true, PromptStartCodePoint: -1, PromptEndCodePoint: -1,
	}}
	a.sharedSources.draft = a.sharedSources.docs[0]
	a.sharedSources.isNew = false
	a.sharedSources.draft.Name = "新"
	a.sharedSources.draft.Content = "新内容"

	a.sharedSources.saveDraft()

	if len(a.sharedSources.docs) != 1 || a.sharedSources.docs[0].Name != "新" || a.sharedSources.docs[0].Content != "" {
		t.Fatalf("shared sources = %+v", a.sharedSources.docs)
	}
	if a.sharedSources.docs[0].ImportedAt <= 1 {
		t.Fatalf("ImportedAt did not advance: %d", a.sharedSources.docs[0].ImportedAt)
	}
	content, err := a.ws.Store().LoadSharedSourceContent(a.sharedSources.docs[0].ID)
	if err != nil || content != "新内容" {
		t.Fatalf("stored shared source = %q err=%v", content, err)
	}
	if got := a.sharedSources.runeCount(&a.sharedSources.docs[0]); got != 3 {
		t.Fatalf("cached rune count = %d, want 3", got)
	}
}

func TestSharedSourceContentLoadsOnDemandAfterRestart(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("资料书")
	a.sharedSources.docs = []models.LocalSourceDocument{{
		ID: "s1", Name: "设定", Content: "海雾常年不散。", ImportedAt: 1,
		SendWholeSource: true, PromptStartCodePoint: -1, PromptEndCodePoint: -1,
	}}
	if !a.sharedSources.save() {
		t.Fatal("saving shared source failed")
	}
	if len(a.sharedSources.docs) != 1 || a.sharedSources.docs[0].Content != "" {
		t.Fatalf("saving kept inline content: %+v", a.sharedSources.docs)
	}

	restarted := New(a.ws)
	if restarted.sharedSources.err != "" || len(restarted.sharedSources.docs) != 1 {
		t.Fatalf("restart library = %+v err=%q", restarted.sharedSources.docs, restarted.sharedSources.err)
	}
	doc := &restarted.sharedSources.docs[0]
	if doc.Content != "" {
		t.Fatalf("startup retained shared content: %+v", doc)
	}
	if got := restarted.sharedSources.runeCount(doc); got != 7 {
		t.Fatalf("metadata rune count = %d, want 7", got)
	}
	if got := restarted.sharedSources.previewText(doc); got != "海雾常年不散。" {
		t.Fatalf("metadata preview = %q", got)
	}
	s := &Session{Payload: models.ProjectPayload{SharedSourceIDs: []string{"s1"}}}
	docs := restarted.sharedSources.documentsFor(s)
	if len(docs) != 1 || docs[0].Content != "海雾常年不散。" || !docs[0].EnabledForPrompt {
		t.Fatalf("prompt documents = %+v", docs)
	}
	restarted.sharedSources.openModal(doc)
	if !restarted.sharedSources.open.Peek() || restarted.sharedSources.draft.Content != "海雾常年不散。" {
		t.Fatalf("editor draft = %+v open=%v", restarted.sharedSources.draft, restarted.sharedSources.open.Peek())
	}
}

func TestSharedSourceBlocksOverwrite(t *testing.T) {
	root := t.TempDir()
	cipherA, err := store.NewCipher(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	sealedA, err := store.New(root, cipherA)
	if err != nil {
		t.Fatal(err)
	}
	doc := models.LocalSourceDocument{ID: "doc-1", Name: "资料", Content: "原文"}
	if err := sealedA.SaveSharedSources([]models.LocalSourceDocument{doc}); err != nil {
		t.Fatal(err)
	}

	cipherB, err := store.NewCipher(bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatal(err)
	}
	wrongKey, err := store.New(root, cipherB)
	if err != nil {
		t.Fatal(err)
	}
	a := New(workspace.New(wrongKey))
	if a.sharedSources.err == "" {
		t.Fatal("expected the unreadable shared library to be recorded")
	}
	if a.sharedSources.save() {
		t.Fatal("saving over an unreadable shared library must be refused")
	}
	loaded, err := sealedA.LoadSharedSources()
	if err != nil || len(loaded.Documents) != 1 || loaded.Documents[0].ID != "doc-1" {
		t.Fatalf("original shared library was overwritten: %+v err=%v", loaded, err)
	}
}
