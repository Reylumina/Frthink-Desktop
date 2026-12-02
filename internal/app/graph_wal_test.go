package app

import (
	"encoding/json"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
	"frthink/internal/core/store"
)

// commitNode appends one plot node the way the workspace does, and writes the graph.
func commitNode(t *testing.T, a *App, summary string) narrative.PlotNode {
	t.Helper()
	s := a.session
	parent := s.NarrativeGraph.HeadNodeID
	node := narrative.PlotNode{
		ID: models.NewID(), ParentID: &parent, BranchLabel: "手记", Summary: summary,
		SecondaryCausalParentIDs: []string{}, Delta: narrative.PlotNodeDelta{}, CreatedAt: models.Now(),
	}
	s.ApplyNarrativeNode(a, node)
	s.SaveStoryGraphNow(a)
	return node
}

// establishBaseline writes the first baseline of a fresh book, which is what every
// later commit appends to.
func establishBaseline(t *testing.T, a *App) {
	t.Helper()
	commitNode(t, a, "第一个节点")
	data, err := a.store.LoadStoryGraph(a.session.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 {
		t.Fatal("the first save wrote no baseline")
	}
}

// A commit appends to the log instead of rewriting the whole graph, so the baseline file
// keeps its bytes while the log grows.
func TestACommitAppendsToTheLog(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("增量剧情线")
	establishBaseline(t, a)
	baseline, err := a.store.LoadStoryGraph(a.session.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	node := commitNode(t, a, "码头夜审")

	after, err := a.store.LoadStoryGraph(a.session.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if string(baseline) != string(after) {
		t.Fatalf("the baseline was rewritten on a plain commit")
	}
	log, err := a.store.LoadStoryGraphWAL(a.session.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	count, garbage := narrative.InspectGraphWAL(log)
	if count != 2 || garbage {
		t.Fatalf("the log holds %d frames, garbage=%v", count, garbage)
	}
	graph, err := openStoryGraph(a.store, a.session.Project.ID, after)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := graph.Nodes[node.ID]; !ok {
		t.Fatalf("the specified node is not in the replayed graph: %+v", graph.Nodes)
	}
	if graph.HeadNodeID != node.ID {
		t.Fatalf("head = %q", graph.HeadNodeID)
	}
}

// Reopening a book replays the log, so a commit that only reached the log is not lost.
func TestOpeningABookReplaysTheLog(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("增量剧情线")
	establishBaseline(t, a)
	node := commitNode(t, a, "码头夜审")
	project := a.session.Project
	a.session.SaveNow(a)
	a.CloseProject()

	snapshot := readProjectSnapshot(a.store, project)
	if snapshot.failed != nil {
		t.Fatal(snapshot.failed)
	}
	if len(snapshot.graphLog) == 0 {
		t.Fatal("the open did not read the log")
	}
	other := New(a.store)
	other.settings = a.settings
	other.applyProjectSnapshot(snapshot)
	if _, ok := other.session.NarrativeGraph.Nodes[node.ID]; !ok {
		t.Fatalf("the reopened book lost the commit: %+v", other.session.NarrativeGraph.Nodes)
	}
	if other.session.NarrativeGraph.HeadNodeID != node.ID {
		t.Fatalf("head = %q", other.session.NarrativeGraph.HeadNodeID)
	}
}

// Once the log would reach its threshold, the save folds it into the baseline and the
// log is gone, so the file count stays bounded.
func TestTheLogCompactsAtTheThreshold(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("增量剧情线")
	// Each commit appends a node record and a head record, so half the threshold in
	// commits is enough to cross it.
	commits := narrative.GraphWALCompactionThreshold/2 + 1
	for index := 0; index < commits; index++ {
		commitNode(t, a, "节点")
	}
	log, err := a.store.LoadStoryGraphWAL(a.session.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != 0 {
		count, _ := narrative.InspectGraphWAL(log)
		t.Fatalf("the log still holds %d frames after compaction", count)
	}
	baseline, err := a.store.LoadStoryGraph(a.session.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	var graph narrative.StoryGraph
	if err := json.Unmarshal(baseline, &graph); err != nil {
		t.Fatal(err)
	}
	if len(graph.Nodes) != commits+1 {
		t.Fatalf("the baseline holds %d nodes, want %d", len(graph.Nodes), commits+1)
	}
}

// A change the log cannot express, such as a pruned node, rewrites the baseline and
// clears the log rather than leaving a log that would resurrect what was removed.
func TestAPrunedGraphRewritesTheBaseline(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("增量剧情线")
	node := commitNode(t, a, "会被删掉的节点")
	s := a.session
	if err := s.NarrativeGraph.RemoveLeafNode(node.ID); err != nil {
		t.Fatal(err)
	}
	s.NarrativeGraphDirty = true
	s.SaveStoryGraphNow(a)

	log, err := a.store.LoadStoryGraphWAL(s.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != 0 {
		t.Fatalf("the log survived a pruning: %s", log)
	}
	graph, err := openStoryGraph(a.store, s.Project.ID, mustGraphData(t, a))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := graph.Nodes[node.ID]; ok {
		t.Fatalf("the pruned node came back")
	}
}

// A pruned book that keeps its old log would replay the removed node on open, so the
// reset path clears the log with the baseline.
func TestResettingTheBookClearsTheLog(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("增量剧情线")
	commitNode(t, a, "码头夜审")
	project := a.session.Project
	if err := resetBookStateIn(a.store, project); err != nil {
		t.Fatal(err)
	}
	log, err := a.store.LoadStoryGraphWAL(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != 0 {
		t.Fatalf("the log survived the reset: %s", log)
	}
	graph, err := openStoryGraph(a.store, project.ID, mustGraphData(t, a))
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Nodes) != 1 {
		t.Fatalf("the reset book holds %d nodes", len(graph.Nodes))
	}
}

// A store with a cipher seals every frame with it, so the log on disk is not readable
// text; the same key replays it.
func TestTheLogIsEncryptedWithTheStoreKey(t *testing.T) {
	root := t.TempDir()
	cipher, err := store.NewCipher([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.New(root, cipher)
	if err != nil {
		t.Fatal(err)
	}
	a := New(st)
	t.Cleanup(func() { a.stopSettingsTimer() })
	a.NewProject("加密剧情线")
	establishBaseline(t, a)
	commitNode(t, a, "码头夜审")
	log, err := st.LoadStoryGraphWAL(a.session.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(log) == 0 {
		t.Fatal("no log was written")
	}
	if !store.IsEncrypted(log[len("FRWL")+4:]) {
		t.Fatalf("the frame payload is not encrypted: %q", log[:16])
	}
	graph, err := openStoryGraph(st, a.session.Project.ID, mustGraphData(t, a))
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Nodes) != 3 {
		t.Fatalf("nodes = %d", len(graph.Nodes))
	}
}

// mustGraphData reads the baseline graph of the open book.
func mustGraphData(t *testing.T, a *App) []byte {
	t.Helper()
	data, err := a.store.LoadStoryGraph(a.session.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
