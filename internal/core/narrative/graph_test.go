package narrative

import (
	"encoding/json"
	"testing"

	"frthink/internal/core/models"
)

func TestStoryGraphLineageAndReplay(t *testing.T) {
	graph := NewStoryGraph("root", "主线", "初始节点", models.DateFromMillis(1000))
	value := "栈桥"
	root := graph.Nodes["root"]
	root.Delta.FactEvents = []WorldFactEvent{{
		ID: "f1", EntityID: "c_lin", Attribute: "location", Value: value,
		NodeID: "root", Authority: AuthorityCanon, CreatedAt: models.DateFromMillis(1000),
	}}
	graph.Nodes["root"] = root

	parent := "root"
	first := PlotNode{
		ID: "n1", ParentID: &parent, BranchLabel: "主线", Summary: "抵达栈桥",
		SecondaryCausalParentIDs: []string{}, CreatedAt: models.DateFromMillis(2000),
		Delta: PlotNodeDelta{FactEvents: []WorldFactEvent{{
			ID: "f2", EntityID: "c_lin", Attribute: "location", Value: "城门",
			NodeID: "n1", Authority: AuthorityCanon, CreatedAt: models.DateFromMillis(2000),
		}}},
	}
	if err := graph.AppendNode(first, true); err != nil {
		t.Fatal(err)
	}
	second := PlotNode{
		ID: "n2", ParentID: &parent, BranchLabel: "支线", Summary: "从栈桥转回城门",
		SecondaryCausalParentIDs: []string{}, CreatedAt: models.DateFromMillis(2500),
	}
	if err := graph.AppendNode(second, false); err != nil {
		t.Fatal(err)
	}
	if graph.HeadNodeID != "n1" {
		t.Fatalf("head = %s", graph.HeadNodeID)
	}
	lineage, err := graph.Lineage("n2")
	if err != nil {
		t.Fatal(err)
	}
	if len(lineage) != 2 || lineage[0].ID != "root" || lineage[1].ID != "n2" {
		t.Fatalf("lineage = %+v", lineage)
	}
	state, err := graph.Replay("n2")
	if err != nil {
		t.Fatal(err)
	}
	if state.FactsFor("c_lin")[0].Value != "栈桥" {
		t.Fatalf("branch inherited the wrong fact: %+v", state.ActiveFacts)
	}
	state, err = graph.Replay("n1")
	if err != nil || state.FactsFor("c_lin")[0].Value != "城门" {
		t.Fatalf("main state = %+v, err = %v", state.ActiveFacts, err)
	}
}

func TestStoryGraphRejectsCycles(t *testing.T) {
	graph := NewStoryGraph("root", "主线", "初始节点", models.Now())
	parent := "root"
	if err := graph.AppendNode(PlotNode{ID: "n1", ParentID: &parent, CreatedAt: models.Now()}, true); err != nil {
		t.Fatal(err)
	}
	bad := "n1"
	if err := graph.AppendNode(PlotNode{ID: "root", ParentID: &bad, CreatedAt: models.Now()}, false); err == nil {
		t.Fatal("duplicate root was accepted")
	}
	if err := graph.AddCausalEdge("n1", "root"); err == nil {
		t.Fatal("cycle was accepted")
	}
	if err := graph.ValidateAcyclic(); err != nil {
		t.Fatal(err)
	}
}

func TestStoryGraphCheckpointAndDownstream(t *testing.T) {
	graph := NewStoryGraph("root", "主线", "初始节点", models.Now())
	rootID := "root"
	if err := graph.AppendNode(PlotNode{ID: "n1", ParentID: &rootID, CreatedAt: models.DateFromMillis(2000)}, true); err != nil {
		t.Fatal(err)
	}
	n1ID := "n1"
	if err := graph.AppendNode(PlotNode{ID: "n2", ParentID: &n1ID, CreatedAt: models.DateFromMillis(3000)}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := graph.RecordCheckpoint("n1", models.DateFromMillis(4000)); err != nil {
		t.Fatal(err)
	}
	if _, ok := graph.Checkpoints["n1"]; !ok {
		t.Fatal("checkpoint missing")
	}
	downstream := graph.DownstreamImpactedNodes("root")
	if len(downstream) != 2 || downstream[0].ID != "n1" || downstream[1].ID != "n2" {
		t.Fatalf("downstream = %+v", downstream)
	}
	trimmed := graph.WithoutCheckpoints()
	if len(trimmed.Checkpoints) != 0 || len(trimmed.Nodes) != 3 {
		t.Fatalf("trimmed = %+v", trimmed)
	}
	data, err := json.Marshal(graph)
	if err != nil {
		t.Fatal(err)
	}
	var restored StoryGraph
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.HeadNodeID != "n2" || len(restored.Nodes) != 3 {
		t.Fatalf("restored = %+v", restored)
	}
}

func TestStoryGraphUpdateNodeDelta(t *testing.T) {
	graph := NewStoryGraph("root", "主线", "初始节点", models.Now())
	parent := graph.HeadNodeID
	child := PlotNode{ID: "n1", ParentID: &parent, BranchLabel: "采纳", Summary: "插入正文", SecondaryCausalParentIDs: []string{}, CreatedAt: models.Now()}
	if err := graph.AppendNode(child, true); err != nil {
		t.Fatal(err)
	}
	delta := PlotNodeDelta{FactEvents: []WorldFactEvent{{
		ID: "f1", EntityID: "c1", Attribute: "location", Value: "桥头", NodeID: "n1",
		Authority: AuthorityCanon, CreatedAt: models.Now(),
	}}}
	if err := graph.UpdateNodeDelta("n1", delta); err != nil {
		t.Fatal(err)
	}
	state, err := graph.Replay("n1")
	if err != nil {
		t.Fatal(err)
	}
	if len(state.ActiveFacts) != 1 {
		t.Fatalf("facts = %+v", state.ActiveFacts)
	}
}

func TestStoryGraphRemoveLeafNode(t *testing.T) {
	graph := NewStoryGraph("root", "主线", "初始节点", models.Now())
	parent := graph.HeadNodeID
	child := PlotNode{ID: "n1", ParentID: &parent, BranchLabel: "采纳", Summary: "插入正文", SecondaryCausalParentIDs: []string{}, CreatedAt: models.Now()}
	if err := graph.AppendNode(child, true); err != nil {
		t.Fatal(err)
	}
	if err := graph.RemoveLeafNode("n1"); err != nil {
		t.Fatal(err)
	}
	if _, ok := graph.Nodes["n1"]; ok || graph.HeadNodeID != "root" {
		t.Fatalf("node survived: %+v head=%s", graph.Nodes, graph.HeadNodeID)
	}
}
