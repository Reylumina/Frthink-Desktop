package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// iOS keeps the manuscript and the translation work while clearing the archives,
// the plot, the rules and the chat. A reset that took the manuscript with it would
// destroy the author's only copy, so each side of the line is asserted.
func TestResetBookStateKeepsTheTextAndClearsTheState(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("重置的门")
	s := a.session
	s.Editor.Set("第一章 海雾\n\n灯亮着，风从窗缝里进来。")
	s.Payload.World = models.NewWorldBook()
	s.Payload.World.Setting = "雨夜与铁皮屋顶"
	s.Payload.ComposerDraft = "写了一半的话"
	s.Payload.ReaderOffset = 120
	s.Payload.ReaderBookmarkOffset = 80
	s.SourceEditor.Set("The lamp was on.")
	a.SaveAll()
	project := s.Project
	segments := []models.TranslationSegment{
		models.NewTranslationSegment(a.settings.OwnerID, project.ID, "", 0, "灯亮着。"),
	}
	if err := a.store.SaveTranslations(project.ID, segments); err != nil {
		t.Fatal(err)
	}

	a.resetBookState(project)

	payload, err := a.store.LoadPayload(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if payload.Manuscript != "第一章 海雾\n\n灯亮着，风从窗缝里进来。" {
		t.Fatalf("the manuscript became %q", payload.Manuscript)
	}
	if len(payload.Chapters) != 1 {
		t.Fatalf("the chapters became %+v", payload.Chapters)
	}
	if len(payload.Messages) != 0 || payload.World.Setting != "" {
		t.Fatalf("the state survived: %d messages, setting %q", len(payload.Messages), payload.World.Setting)
	}
	if payload.ComposerDraft != "" || payload.ReaderOffset != 0 || payload.ReaderBookmarkOffset != 0 {
		t.Fatalf("the draft or the reading position survived: %q %d %d",
			payload.ComposerDraft, payload.ReaderOffset, payload.ReaderBookmarkOffset)
	}
	source, err := a.store.LoadSource(project.ID)
	if err != nil || source != "The lamp was on." {
		t.Fatalf("the translation source became %q (%v)", source, err)
	}
	kept, err := a.store.LoadTranslations(project.ID)
	if err != nil || len(kept) != 1 {
		t.Fatalf("the translations became %+v (%v)", kept, err)
	}

	state, err := a.store.LoadNarrative(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	var materialized narrative.MaterializedNarrativeState
	if err := json.Unmarshal(state, &materialized); err != nil {
		t.Fatalf("the narrative file does not read back: %v", err)
	}
	if len(materialized.EntityPages) != 0 || len(materialized.ActiveFacts) != 0 {
		t.Fatalf("the plot survived: %d pages, %d facts",
			len(materialized.EntityPages), len(materialized.ActiveFacts))
	}
	graphData, err := a.store.LoadStoryGraph(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	var graph narrative.StoryGraph
	if err := json.Unmarshal(graphData, &graph); err != nil {
		t.Fatalf("the story graph does not read back: %v", err)
	}
	if len(graph.Nodes) != 1 {
		t.Fatalf("the graph kept %d nodes", len(graph.Nodes))
	}
}

// The shelf card reaches the same action through a confirmation, because it is
// destructive. The open book is reopened afterwards, so the writer does not land on
// a closed session.
func TestTheShelfCardResetsThroughAConfirmation(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("重置的架")
	a.session.Editor.Set("正文留着。")
	a.session.Payload.ComposerDraft = "草稿要清掉"
	a.SaveAll()
	project := a.session.Project
	a.router.Replace("/library")

	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	rightClickShelfCard(t, tt, "重置的架")
	if err := tt.ChooseMenuItem("重置本书…"); err != nil {
		t.Fatalf("the card menu has no reset item: %v", err)
	}
	waitFor(t, "the confirmation", func() bool { return a.confirmOpen })
	tt.Frame()
	if !strings.Contains(a.confirmMessage, "保留正文与章节") {
		t.Fatalf("the confirmation says %q", a.confirmMessage)
	}
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("the confirmation has no accept action: %v", err)
	}
	waitFor(t, "the reset to finish", func() bool { return a.toastShown("已重置「重置的架」") })

	if a.session == nil || a.session.Project.ID != project.ID {
		t.Fatalf("the book was not reopened: %+v", a.session)
	}
	if got := a.session.Editor.String(); got != "正文留着。" {
		t.Fatalf("the manuscript became %q", got)
	}
	if a.session.Payload.ComposerDraft != "" {
		t.Fatalf("the draft survived: %q", a.session.Payload.ComposerDraft)
	}
}
