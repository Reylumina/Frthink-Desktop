package app

import (
	"context"
	"errors"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// One chunk's answer becomes exactly one node, and the pages it added are handed to the
// merge round so it compares this run's work against the rest of the archive.
func TestASyncChunkCommitsANodeAndNotesItsPages(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("整书同步")
	a.session.Editor.Set("雨落在某城的铁皮屋顶上。某人把灯芯压低，听见门外有人停下。")
	pages := []string{}
	seen := map[string]bool{}
	raw := `{"new_entities":[{"name":"某人","kind":"character","identity":"账房先生"}],
		"facts":[{"entity_id":"auto_character_1","attribute":"location","value":"栈桥","quote":"某人"}]}`

	err := a.applySyncChunk(a.session, a.narrativeSyncRun, models.NewID(), raw,
		"雨落在某城的铁皮屋顶上。某人把灯芯压低，听见门外有人停下。", 0, &pages, seen)
	if err != nil {
		t.Fatalf("apply = %v", err)
	}
	head := a.session.NarrativeGraph.Nodes[a.session.NarrativeGraph.HeadNodeID]
	if head.BranchLabel != "整书同步" {
		t.Fatalf("node = %+v", head)
	}
	if len(head.Delta.EntityPageUpserts) != 1 {
		t.Fatalf("delta = %+v", head.Delta)
	}
	if len(pages) != 1 || !seen[head.Delta.EntityPageUpserts[0].ID] {
		t.Fatalf("touched pages = %v", pages)
	}
	if a.session.Payload.NarrativeSyncOffset == 0 {
		t.Fatal("the sync offset did not advance")
	}
}

// An answer with nothing in it commits no node, so a chatty model cannot grow the graph.
func TestAnEmptySyncChunkCommitsNothing(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("整书同步")
	before := len(a.session.NarrativeGraph.Nodes)
	pages := []string{}
	seen := map[string]bool{}
	if err := a.applySyncChunk(a.session, a.narrativeSyncRun, models.NewID(), `{"scene_card":""}`, "正文", 0, &pages, seen); err != nil {
		t.Fatalf("apply = %v", err)
	}
	if len(a.session.NarrativeGraph.Nodes) != before {
		t.Fatalf("the graph grew by %d nodes", len(a.session.NarrativeGraph.Nodes)-before)
	}
	if len(pages) != 0 {
		t.Fatalf("pages = %v", pages)
	}
}

// A run that is no longer the current one must not write into the book.
func TestASupersededSyncChunkStopsSilently(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("整书同步")
	before := len(a.session.NarrativeGraph.Nodes)
	pages := []string{}
	seen := map[string]bool{}
	err := a.applySyncChunk(a.session, a.narrativeSyncRun+1, models.NewID(),
		`{"facts":[{"entity_id":"x","attribute":"location","value":"栈桥"}]}`, "正文", 0, &pages, seen)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if len(a.session.NarrativeGraph.Nodes) != before {
		t.Fatalf("a superseded run wrote into the graph")
	}
}

// Empty() is what the commit path asks, so it has to notice every kind of change.
func TestTheDeltaKnowsWhenItIsEmpty(t *testing.T) {
	if !(narrative.PlotNodeDelta{}).Empty() {
		t.Fatal("a zero delta is reported as non-empty")
	}
	for _, delta := range []narrative.PlotNodeDelta{
		{EntityPageRemovals: []string{"c1"}},
		{EpisodicEvents: []narrative.EpisodicEvent{narrative.NewEpisodicEvent("雾港码头夜审")}},
		{RemovedEpisodicEventIDs: []string{"evt_1"}},
		{DirectiveAdds: []narrative.AuthorDirective{{ID: "d1", VerbatimRule: "不要出现现代科技"}}},
		{PyramidPatch: &narrative.NarrativePyramidPatch{AddedRecentSceneCards: []string{"码头"}}},
	} {
		if delta.Empty() {
			t.Fatalf("a delta with content is reported as empty: %+v", delta)
		}
	}
}
