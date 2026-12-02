package app

import (
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// graphWithBeats builds a root plus one beat per message id, in the order given, and
// leaves the head on the last one.
func graphWithBeats(messageIDs ...string) narrative.StoryGraph {
	graph := narrative.NewStoryGraph("root", "主线", "初始节点", models.Now())
	parent := "root"
	for _, id := range messageIDs {
		source := id
		parentID := parent
		node := narrative.PlotNode{
			ID:              "n" + id,
			ParentID:        &parentID,
			BranchLabel:     "主线",
			Summary:         "第 " + id,
			SourceMessageID: &source,
			CreatedAt:       models.Now(),
		}
		_ = graph.AppendNode(node, true)
		parent = node.ID
	}
	return graph
}

// iOS prunes the beats a withdrawn turn produced, so the plot does not keep scenes that
// no msg introduces any more. The head has to move back to a surviving ancestor.
func TestWithdrawingPrunesTheBeatsOfTheRemovedTurns(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("剧情剪枝")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "第一句"),
		models.NewChatMessage(models.RoleAssistant, "第一段的回复"),
		models.NewChatMessage(models.RoleUser, "第二句"),
	}
	first := s.Payload.Messages[0].ID
	reply := s.Payload.Messages[1].ID
	s.NarrativeGraph = graphWithBeats(first, reply)
	if len(s.NarrativeGraph.Nodes) != 3 {
		t.Fatalf("the fixture built %d nodes", len(s.NarrativeGraph.Nodes))
	}
	headBefore := s.NarrativeGraph.HeadNodeID

	a.withdrawMessage(s, s.Payload.Messages[2].ID)
	if len(s.NarrativeGraph.Nodes) != 3 {
		t.Fatalf("a later turn pruned %d nodes", 3-len(s.NarrativeGraph.Nodes))
	}
	a.undoWithdraw(s)

	a.withdrawMessage(s, first)
	if len(s.NarrativeGraph.Nodes) != 1 {
		t.Fatalf("the withdrawal left %d nodes", len(s.NarrativeGraph.Nodes))
	}
	if s.NarrativeGraph.HeadNodeID != "root" {
		t.Fatalf("the head stayed on %q", s.NarrativeGraph.HeadNodeID)
	}

	a.undoWithdraw(s)
	if len(s.NarrativeGraph.Nodes) != 3 {
		t.Fatalf("the undo left %d nodes", len(s.NarrativeGraph.Nodes))
	}
	if s.NarrativeGraph.HeadNodeID != headBefore {
		t.Fatalf("the undo moved the head to %q, was %q", s.NarrativeGraph.HeadNodeID, headBefore)
	}
}

// A beat whose message is still in the conversation stays, even when a sibling is
// withdrawn.
func TestPruningKeepsUnrelatedBeats(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("保留剧情")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "第一句"),
		models.NewChatMessage(models.RoleUser, "第二句"),
	}
	first := s.Payload.Messages[0].ID
	second := s.Payload.Messages[1].ID
	graph := narrative.NewStoryGraph("root", "主线", "初始节点", models.Now())
	for _, id := range []string{first, second} {
		source := id
		parent := "root"
		_ = graph.AppendNode(narrative.PlotNode{
			ID: "n" + id, ParentID: &parent, BranchLabel: "主线",
			SourceMessageID: &source, CreatedAt: models.Now(),
		}, false)
	}
	s.NarrativeGraph = graph

	s.pruneNarrativeForMessages(a, []models.ChatMessage{s.Payload.Messages[0]})
	if len(s.NarrativeGraph.Nodes) != 2 {
		t.Fatalf("the graph holds %d nodes, want the root and the second beat", len(s.NarrativeGraph.Nodes))
	}
	if _, ok := s.NarrativeGraph.Nodes["n"+second]; !ok {
		t.Fatalf("the unrelated beat was dropped")
	}
}
