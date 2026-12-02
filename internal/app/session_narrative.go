package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// LoadNarrative replaces the workspace from its encrypted file.
func (s *Session) LoadNarrative(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	var state narrative.MaterializedNarrativeState
	if err := json.Unmarshal(data, &state); err != nil {
		return err
	}
	if state.AtNodeID == "" {
		state.AtNodeID = "root"
	}
	if state.EntityPages == nil {
		state.EntityPages = map[string]narrative.EntityPage{}
	}
	if state.ActiveFacts == nil {
		state.ActiveFacts = map[string]narrative.WorldFactEvent{}
	}
	if state.EpistemicBeliefs == nil {
		state.EpistemicBeliefs = map[string]narrative.EpistemicBelief{}
	}
	if state.Threads == nil {
		state.Threads = map[string]narrative.ProspectiveThread{}
	}
	if state.ConflictWarnings == nil {
		state.ConflictWarnings = []narrative.StateConflictWarning{}
	}
	if state.FactHistory == nil {
		state.FactHistory = []narrative.WorldFactEvent{}
	}
	if state.PathNodeIDs == nil {
		state.PathNodeIDs = []string{}
	}
	if state.PreservedStyle.Exemplars == nil {
		state.PreservedStyle.Exemplars = []models.CorpusEntry{}
	}
	if strings.TrimSpace(state.PreservedStyle.StyleTemplate) == "" {
		state.PreservedStyle.StyleTemplate = s.Payload.World.StyleTemplate
	}
	if strings.TrimSpace(state.PreservedStyle.StyleNotes) == "" {
		state.PreservedStyle.StyleNotes = s.Payload.World.StyleNotes
	}
	s.NarrativeState = state
	s.StyleReport = state.LatestStyleLint
	s.NarrativeDirty = false
	return nil
}

// LoadStoryGraph replaces the graph from its encrypted file.
func (s *Session) LoadStoryGraph(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	var graph narrative.StoryGraph
	if err := json.Unmarshal(data, &graph); err != nil {
		return err
	}
	s.NarrativeGraph = graph
	s.NarrativeGraphDirty = false
	return nil
}

// LoadStoryGraphLog applies the write-ahead log onto the loaded baseline, so a book
// whose last commits were appended rather than written whole opens at its head. A torn
// tail is ignored: the next save cuts it off before appending.
func (s *Session) LoadStoryGraphLog(wal []byte, open func([]byte) ([]byte, error)) (narrative.GraphWALReplay, error) {
	replay, err := narrative.ReplayGraphWAL(wal, open, &s.NarrativeGraph)
	if err != nil {
		return replay, err
	}
	s.NarrativeGraphDirty = false
	return replay, nil
}

// EnsureNarrativeGraph seeds a root snapshot when the workspace predates
// graph persistence, or replays the graph when nodes already exist.
func (s *Session) EnsureNarrativeGraph(a *App) {
	if s.NarrativeGraphError != "" || s.NarrativeGraph.Nodes == nil {
		return
	}
	if len(s.NarrativeGraph.Nodes) > 1 {
		state, err := s.NarrativeGraph.Replay(s.NarrativeGraph.HeadNodeID)
		if err != nil {
			s.NarrativeGraphError = err.Error()
			return
		}
		s.adoptReplayedState(state)
		s.NarrativeDirty = false
		return
	}
	if !hasNarrativeData(s.NarrativeState) {
		if s.seedLegacyNarrative(a) {
			return
		}
		return
	}
	root, ok := s.NarrativeGraph.Nodes[s.NarrativeGraph.RootNodeID]
	if !ok {
		return
	}
	root.Delta = narrative.SnapshotDelta(s.NarrativeState)
	root.Summary = "迁移快照"
	root.BranchLabel = "主线"
	s.NarrativeGraph.Nodes[root.ID] = root
	s.NarrativeGraph.HeadNodeID = root.ID
	s.NarrativeGraphDirty = true
	s.SaveStoryGraphNow(a)
}

// SaveNarrativeNow writes the workspace when it changed.
func (s *Session) SaveNarrativeNow(a *App) {
	if s == nil || !s.NarrativeDirty {
		return
	}
	data, err := json.Marshal(s.NarrativeState)
	if err != nil {
		a.Error("保存剧情线失败：" + err.Error())
		return
	}
	if err := a.store.SaveNarrative(s.Project.ID, data); err != nil {
		a.Error("保存剧情线失败：" + err.Error())
		return
	}
	s.NarrativeDirty = false
	s.NarrativeError = ""
}

// SaveStoryGraphNow writes topology without checkpoints. Checkpoints are a
// replay cache and can be rebuilt from the graph. The write goes through the
// write-ahead log, so a commit appends instead of rewriting the whole graph.
func (s *Session) SaveStoryGraphNow(a *App) {
	if s == nil || !s.NarrativeGraphDirty {
		return
	}
	graph := s.NarrativeGraph.WithoutCheckpoints()
	data, err := json.Marshal(graph)
	if err != nil {
		a.Error("保存剧情线失败：" + err.Error())
		return
	}
	if err := persistStoryGraph(a.store, s.Project.ID, data); err != nil {
		a.Error("保存剧情线失败：" + err.Error())
		return
	}
	s.NarrativeGraphDirty = false
}

// ApplyNarrative appends one plot node and rebuilds the materialized state
// from the graph. A graph failure leaves the old state untouched.
func (s *Session) ApplyNarrative(a *App, delta narrative.PlotNodeDelta) {
	parent := s.NarrativeGraph.HeadNodeID
	s.ApplyNarrativeNode(a, narrative.PlotNode{
		ID: models.NewID(), ParentID: &parent, BranchLabel: "手记", Summary: narrativeSummary(delta),
		SecondaryCausalParentIDs: []string{}, Delta: delta, CreatedAt: models.Now(),
	})
}

// ApplyNarrativeNode appends an already-built node and replays its branch.
func (s *Session) ApplyNarrativeNode(a *App, node narrative.PlotNode) {
	if s.NarrativeError != "" {
		a.Toast("剧情线读取失败，已停止写回，请先修复 narrative.json")
		return
	}
	if s.NarrativeGraphError != "" {
		a.Toast("剧情线读取失败，已停止写回，请先修复 story_graph.json")
		return
	}
	if node.ID == "" {
		node.ID = models.NewID()
	}
	if node.ParentID == nil {
		parent := s.NarrativeGraph.HeadNodeID
		node.ParentID = &parent
	}
	if node.CreatedAt.IsZero() {
		node.CreatedAt = models.Now()
	}
	if err := s.NarrativeGraph.AppendNode(node, true); err != nil {
		a.Error("写入剧情线失败：" + err.Error())
		return
	}
	state, err := s.NarrativeGraph.Replay(node.ID)
	if err != nil {
		a.Error("重放剧情线失败：" + err.Error())
		return
	}
	if _, err := s.NarrativeGraph.RecordCheckpoint(node.ID, models.Now()); err != nil {
		a.Error("记录剧情线检查点失败：" + err.Error())
		return
	}
	s.adoptReplayedState(state)
	s.NarrativeDirty = true
	s.NarrativeGraphDirty = true
	s.SaveNarrativeNow(a)
	s.SaveStoryGraphNow(a)
}

// CheckoutNarrative moves the head and replays that branch.
func (s *Session) CheckoutNarrative(a *App, nodeID string) {
	if err := s.NarrativeGraph.Checkout(nodeID); err != nil {
		a.Error("回到那个节点失败：" + err.Error())
		return
	}
	state, err := s.NarrativeGraph.Replay(nodeID)
	if err != nil {
		a.Error("重放那个节点失败：" + err.Error())
		return
	}
	s.adoptReplayedState(state)
	s.NarrativeDirty = true
	s.NarrativeGraphDirty = true
	s.SaveNarrativeNow(a)
	s.SaveStoryGraphNow(a)
}

// BranchNarrative creates a new child of parentID, moves the head there and
// replays the branch. The branch starts with an empty delta.
func (s *Session) BranchNarrative(a *App, parentID, label, summary string) {
	if s.NarrativeGraphError != "" {
		a.Toast("剧情线读取失败，已停止写回，请先修复 story_graph.json")
		return
	}
	if parentID == "" {
		parentID = s.NarrativeGraph.HeadNodeID
	}
	if _, ok := s.NarrativeGraph.Nodes[parentID]; !ok {
		a.Error("找不到分叉的起点")
		return
	}
	label = strings.TrimSpace(label)
	if label == "" {
		label = "分支"
	}
	summary = strings.TrimSpace(summary)
	if summary == "" {
		summary = "分支起点"
	}
	parent := parentID
	node := narrative.PlotNode{
		ID: models.NewID(), ParentID: &parent, BranchLabel: label, Summary: summary,
		SecondaryCausalParentIDs: []string{}, Delta: narrative.PlotNodeDelta{}, CreatedAt: models.Now(),
	}
	if err := s.NarrativeGraph.AppendNode(node, true); err != nil {
		a.Error("创建分支失败：" + err.Error())
		return
	}
	state, err := s.NarrativeGraph.Replay(node.ID)
	if err != nil {
		a.Error("重放分支失败：" + err.Error())
		return
	}
	s.adoptReplayedState(state)
	s.NarrativeDirty = true
	s.NarrativeGraphDirty = true
	s.SaveNarrativeNow(a)
	s.SaveStoryGraphNow(a)
}

// ToggleActivePOV sets or clears the active POV character without replaying a
// plot delta. The selection is workspace metadata and survives graph replay.
func (s *Session) ToggleActivePOV(a *App, entityID string) {
	if s.NarrativeState.ActivePOVCharacterID != nil && *s.NarrativeState.ActivePOVCharacterID == entityID {
		s.NarrativeState.ActivePOVCharacterID = nil
	} else {
		value := entityID
		s.NarrativeState.ActivePOVCharacterID = &value
	}
	s.NarrativeDirty = true
	s.SaveNarrativeNow(a)
	a.Invalidate()
}

// seedLegacyNarrative converts the world book into the initial narrative
// workspace when the project predates narrative storage. It writes both the
// root delta and the materialized state so a replay reconstructs the same base.
func (s *Session) seedLegacyNarrative(a *App) bool {
	rootID := s.NarrativeGraph.RootNodeID
	if rootID == "" {
		rootID = "root"
	}
	delta, style, report := narrative.SeedLegacyWorld(
		s.Payload.World, s.Payload.AssistantSupplement, rootID, models.Now(),
	)
	if report.EntityCount == 0 && report.DirectiveCount == 0 &&
		report.FactCount == 0 && report.ThreadCount == 0 && style.IsEmpty() {
		return false
	}
	state := narrative.NewMaterializedState(rootID)
	narrative.Apply(delta, rootID, &state)
	state.PreservedStyle = style
	s.NarrativeState = state
	s.NarrativeError = ""
	s.NarrativeDirty = true

	root, ok := s.NarrativeGraph.Nodes[rootID]
	if !ok {
		return false
	}
	root.Delta = delta
	root.Summary = "旧存档导入基线"
	root.BranchLabel = "主线"
	s.NarrativeGraph.Nodes[rootID] = root
	s.NarrativeGraph.HeadNodeID = rootID
	s.NarrativeGraphDirty = true
	s.SaveNarrativeNow(a)
	s.SaveStoryGraphNow(a)
	return true
}

func (s *Session) adoptReplayedState(state narrative.MaterializedNarrativeState) {
	if state.LatestStyleLint == nil {
		state.LatestStyleLint = s.NarrativeState.LatestStyleLint
	}
	if state.PreservedStyle.IsEmpty() {
		state.PreservedStyle = s.NarrativeState.PreservedStyle
	}
	if state.ActivePOVCharacterID == nil {
		state.ActivePOVCharacterID = s.NarrativeState.ActivePOVCharacterID
	}
	s.NarrativeState = state
	s.StyleReport = state.LatestStyleLint
}

func hasNarrativeData(state narrative.MaterializedNarrativeState) bool {
	return len(state.EntityPages) > 0 || len(state.ActiveFacts) > 0 ||
		len(state.EpistemicBeliefs) > 0 || len(state.Threads) > 0 ||
		len(state.DirectiveLedger.Directives) > 0 || len(state.Pyramid.VolumeOneLiners) > 0 ||
		!state.PreservedStyle.IsEmpty()
}

func narrativeSummary(delta narrative.PlotNodeDelta) string {
	switch {
	case len(delta.DirectiveAdds) > 0 || len(delta.DirectiveSupersedes) > 0:
		return "写作规则"
	case len(delta.FactEvents) > 0:
		return "事实变更"
	case len(delta.ThreadEvents) > 0:
		return "伏笔推进"
	case len(delta.EntityPageUpserts) > 0 || len(delta.EntityPageReplacements) > 0:
		return fmt.Sprintf("词条 %d", len(delta.EntityPageUpserts)+len(delta.EntityPageReplacements))
	default:
		return "手动改动"
	}
}
