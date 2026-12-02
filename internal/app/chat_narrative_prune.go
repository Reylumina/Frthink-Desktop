package app

import (
	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// snapshotGraphForUndo copies the graph before a withdrawal prunes it, so the undo
// restores the plot along with the conversation. iOS keeps a StoryRollbackSnapshot for
// the same reason.
func (s *Session) snapshotGraphForUndo() *narrative.StoryGraph {
	if s == nil || len(s.NarrativeGraph.Nodes) == 0 {
		return nil
	}
	copied := s.NarrativeGraph
	copied.Nodes = make(map[string]narrative.PlotNode, len(s.NarrativeGraph.Nodes))
	for id, node := range s.NarrativeGraph.Nodes {
		copied.Nodes[id] = node
	}
	return &copied
}

// pruneNarrativeForMessages drops the beats the removed turns produced and rewrites the
// workspace from the surviving head. A message the graph never referenced changes
// nothing.
func (s *Session) pruneNarrativeForMessages(a *App, removed []models.ChatMessage) {
	if s == nil || len(removed) == 0 || len(s.NarrativeGraph.Nodes) == 0 {
		return
	}
	ids := make(map[string]bool, len(removed))
	for _, message := range removed {
		ids[message.ID] = true
	}
	dropped := s.NarrativeGraph.RemoveNodesForMessages(ids)
	if len(dropped) == 0 {
		return
	}
	if state, err := s.NarrativeGraph.Replay(s.NarrativeGraph.HeadNodeID); err == nil {
		s.adoptReplayedState(state)
	}
	s.NarrativeGraphDirty = true
	s.SaveStoryGraphNow(a)
}

// restoreGraphAfterUndo puts back the graph a withdrawal pruned, together with the state
// that belongs to its head.
func (s *Session) restoreGraphAfterUndo(a *App, graph *narrative.StoryGraph) {
	if s == nil || graph == nil {
		return
	}
	s.NarrativeGraph = *graph
	if state, err := s.NarrativeGraph.Replay(s.NarrativeGraph.HeadNodeID); err == nil {
		s.adoptReplayedState(state)
	}
	s.NarrativeGraphDirty = true
	s.SaveStoryGraphNow(a)
}
