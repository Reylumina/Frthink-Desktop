package narrative

import (
	"encoding/json"
	"fmt"
	"sort"

	"frthink/internal/core/models"
)

// PlotNode is one beat in the story graph. Delta is replayed in lineage
// order to rebuild state at any node.
type PlotNode struct {
	ID                       string          `json:"id"`
	ParentID                 *string         `json:"parentID,omitempty"`
	SecondaryCausalParentIDs []string        `json:"secondaryCausalParentIDs"`
	BranchLabel              string          `json:"branchLabel"`
	Summary                  string          `json:"summary"`
	ManuscriptAnchor         *TextSpanAnchor `json:"manuscriptAnchor,omitempty"`
	SourceMessageID          *string         `json:"sourceMessageID,omitempty"`
	Delta                    PlotNodeDelta   `json:"delta"`
	CreatedAt                models.Date     `json:"createdAt"`
}

func (n PlotNode) AllParentIDs() []string {
	out := make([]string, 0, 1+len(n.SecondaryCausalParentIDs))
	if n.ParentID != nil && *n.ParentID != "" {
		out = append(out, *n.ParentID)
	}
	for _, id := range n.SecondaryCausalParentIDs {
		if id == "" {
			continue
		}
		found := false
		for _, existing := range out {
			if existing == id {
				found = true
				break
			}
		}
		if !found {
			out = append(out, id)
		}
	}
	return out
}

// ReplayCheckpoint caches a materialized state at one node.
type ReplayCheckpoint struct {
	NodeID    string                     `json:"nodeID"`
	State     MaterializedNarrativeState `json:"state"`
	CreatedAt models.Date                `json:"createdAt"`
}

// StoryGraph is an acyclic set of plot nodes with a movable head.
type StoryGraph struct {
	RootNodeID  string                      `json:"rootNodeID"`
	HeadNodeID  string                      `json:"headNodeID"`
	Nodes       map[string]PlotNode         `json:"nodes"`
	Checkpoints map[string]ReplayCheckpoint `json:"checkpoints"`
}

// NewStoryGraph creates the root node with an empty delta.
func NewStoryGraph(rootID, branchLabel, summary string, now models.Date) StoryGraph {
	if rootID == "" {
		rootID = "root"
	}
	if branchLabel == "" {
		branchLabel = "主线"
	}
	if summary == "" {
		summary = "初始节点"
	}
	if now.IsZero() {
		now = models.Now()
	}
	root := PlotNode{
		ID: rootID, BranchLabel: branchLabel, Summary: summary,
		SecondaryCausalParentIDs: []string{}, Delta: PlotNodeDelta{}, CreatedAt: now,
	}
	return StoryGraph{
		RootNodeID: rootID, HeadNodeID: rootID,
		Nodes: map[string]PlotNode{rootID: root}, Checkpoints: map[string]ReplayCheckpoint{},
	}
}

func (g *StoryGraph) normalize() {
	if g.RootNodeID == "" {
		g.RootNodeID = "root"
	}
	if g.HeadNodeID == "" {
		g.HeadNodeID = g.RootNodeID
	}
	if g.Nodes == nil {
		g.Nodes = map[string]PlotNode{}
	}
	if g.Checkpoints == nil {
		g.Checkpoints = map[string]ReplayCheckpoint{}
	}
	if len(g.Nodes) == 0 {
		g.Nodes[g.RootNodeID] = PlotNode{
			ID: g.RootNodeID, BranchLabel: "主线", Summary: "初始节点",
			SecondaryCausalParentIDs: []string{}, Delta: PlotNodeDelta{}, CreatedAt: models.Now(),
		}
	}
	if _, ok := g.Nodes[g.HeadNodeID]; !ok {
		g.HeadNodeID = g.RootNodeID
	}
}

// ValidateAcyclic checks root, parents and cycles with a three-color DFS.
func (g StoryGraph) ValidateAcyclic() error {
	g.normalize()
	if _, ok := g.Nodes[g.RootNodeID]; !ok {
		return fmt.Errorf("故事图缺少根节点 %s", g.RootNodeID)
	}
	state := map[string]int{}
	var visit func(string) error
	visit = func(id string) error {
		switch state[id] {
		case 2:
			return nil
		case 1:
			return fmt.Errorf("故事图存在环：%s", id)
		}
		node, ok := g.Nodes[id]
		if !ok {
			return fmt.Errorf("故事图缺少节点 %s", id)
		}
		state[id] = 1
		for _, parentID := range node.AllParentIDs() {
			if parentID == id {
				return fmt.Errorf("故事图存在自环：%s", id)
			}
			if _, ok := g.Nodes[parentID]; !ok {
				return fmt.Errorf("节点 %s 缺少父节点 %s", id, parentID)
			}
			if state[parentID] == 1 {
				return fmt.Errorf("故事图存在环：%s -> %s", id, parentID)
			}
			if state[parentID] == 0 {
				if err := visit(parentID); err != nil {
					return err
				}
			}
		}
		state[id] = 2
		return nil
	}
	ids := make([]string, 0, len(g.Nodes))
	for id := range g.Nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if state[id] == 0 {
			if err := visit(id); err != nil {
				return err
			}
		}
	}
	return nil
}

// AppendNode adds a node and moves the head unless moveHead is false.
func (g *StoryGraph) AppendNode(node PlotNode, moveHead bool) error {
	g.normalize()
	if node.ID == "" {
		return fmt.Errorf("节点 id 不能为空")
	}
	if _, ok := g.Nodes[node.ID]; ok {
		return fmt.Errorf("重复的节点 id：%s", node.ID)
	}
	for _, parentID := range node.AllParentIDs() {
		if parentID == node.ID {
			return fmt.Errorf("节点 %s 不能以自身为父节点", node.ID)
		}
		if _, ok := g.Nodes[parentID]; !ok {
			return fmt.Errorf("节点 %s 缺少父节点 %s", node.ID, parentID)
		}
	}
	if node.CreatedAt.IsZero() {
		node.CreatedAt = models.Now()
	}
	g.Nodes[node.ID] = node
	if err := g.ValidateAcyclic(); err != nil {
		delete(g.Nodes, node.ID)
		return err
	}
	if moveHead {
		g.HeadNodeID = node.ID
	}
	return nil
}

// AddCausalEdge adds a secondary parent and invalidates downstream
// checkpoints. A rejected edge leaves the graph unchanged.
func (g *StoryGraph) AddCausalEdge(parentID, childID string) error {
	g.normalize()
	if _, ok := g.Nodes[parentID]; !ok {
		return fmt.Errorf("找不到父节点 %s", parentID)
	}
	child, ok := g.Nodes[childID]
	if !ok {
		return fmt.Errorf("找不到子节点 %s", childID)
	}
	if parentID == childID {
		return fmt.Errorf("节点 %s 不能以自身为因果父节点", childID)
	}
	original := child
	found := false
	for _, id := range child.AllParentIDs() {
		if id == parentID {
			found = true
			break
		}
	}
	if !found {
		child.SecondaryCausalParentIDs = append(child.SecondaryCausalParentIDs, parentID)
		g.Nodes[childID] = child
	}
	if err := g.ValidateAcyclic(); err != nil {
		g.Nodes[childID] = original
		return err
	}
	g.invalidateCheckpoints(childID)
	return nil
}

// UpdateNodeDelta replaces a node's delta and invalidates cached replays at
// that node and downstream.
func (g *StoryGraph) UpdateNodeDelta(nodeID string, delta PlotNodeDelta) error {
	g.normalize()
	node, ok := g.Nodes[nodeID]
	if !ok {
		return fmt.Errorf("找不到节点 %s", nodeID)
	}
	node.Delta = delta
	g.Nodes[nodeID] = node
	g.invalidateCheckpoints(nodeID)
	return nil
}

// RemoveLeafNode removes a node with no children and its checkpoint. It is
// used to undo a just-committed prose insertion without rewriting ancestry.
func (g *StoryGraph) RemoveLeafNode(nodeID string) error {
	g.normalize()
	if nodeID == "" || nodeID == g.RootNodeID {
		return fmt.Errorf("不能删除根节点")
	}
	if _, ok := g.Nodes[nodeID]; !ok {
		return nil
	}
	for _, node := range g.Nodes {
		for _, parent := range node.AllParentIDs() {
			if parent == nodeID {
				return fmt.Errorf("节点 %s 仍有后继", nodeID)
			}
		}
	}
	delete(g.Nodes, nodeID)
	delete(g.Checkpoints, nodeID)
	if g.HeadNodeID == nodeID {
		g.HeadNodeID = g.RootNodeID
	}
	return nil
}

// Checkout moves the head without changing topology.
func (g *StoryGraph) Checkout(nodeID string) error {
	if _, ok := g.Nodes[nodeID]; !ok {
		return fmt.Errorf("找不到节点 %s", nodeID)
	}
	g.HeadNodeID = nodeID
	return nil
}

// Lineage returns the ancestor closure in deterministic topological order.
func (g *StoryGraph) Lineage(targetID string) ([]PlotNode, error) {
	g.normalize()
	if targetID == "" {
		targetID = g.HeadNodeID
	}
	if _, ok := g.Nodes[targetID]; !ok {
		return nil, fmt.Errorf("找不到节点 %s", targetID)
	}
	if _, ok := g.Nodes[g.RootNodeID]; !ok {
		return nil, fmt.Errorf("故事图缺少根节点 %s", g.RootNodeID)
	}
	closure := map[string]bool{}
	stack := []string{targetID}
	for len(stack) > 0 {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if closure[id] {
			continue
		}
		closure[id] = true
		node, ok := g.Nodes[id]
		if !ok {
			return nil, fmt.Errorf("找不到节点 %s", id)
		}
		for _, parentID := range node.AllParentIDs() {
			if !g.hasNode(parentID) {
				return nil, fmt.Errorf("节点 %s 缺少父节点 %s", id, parentID)
			}
			stack = append(stack, parentID)
		}
	}

	inDegree := map[string]int{}
	children := map[string][]string{}
	for id := range closure {
		inDegree[id] = 0
	}
	for id := range closure {
		for _, parentID := range g.Nodes[id].AllParentIDs() {
			if closure[parentID] {
				inDegree[id]++
				children[parentID] = append(children[parentID], id)
			}
		}
	}
	ready := make([]PlotNode, 0)
	for id := range closure {
		if inDegree[id] == 0 {
			ready = append(ready, g.Nodes[id])
		}
	}
	sortNodes(ready, g.RootNodeID)
	ordered := make([]PlotNode, 0, len(closure))
	seen := map[string]bool{}
	for len(ready) > 0 {
		current := ready[0]
		ready = ready[1:]
		ordered = append(ordered, current)
		seen[current.ID] = true
		for _, childID := range children[current.ID] {
			inDegree[childID]--
			if inDegree[childID] == 0 {
				ready = append(ready, g.Nodes[childID])
				sortNodes(ready, g.RootNodeID)
			}
		}
	}
	if len(ordered) != len(closure) {
		return nil, fmt.Errorf("故事图存在环")
	}
	return ordered, nil
}

// Replay rebuilds state at the target, reusing the nearest prefix checkpoint.
func (g *StoryGraph) Replay(targetID string) (MaterializedNarrativeState, error) {
	if targetID == "" {
		targetID = g.HeadNodeID
	}
	path, err := g.Lineage(targetID)
	if err != nil {
		return MaterializedNarrativeState{}, err
	}
	pathIDs := make([]string, 0, len(path))
	for _, node := range path {
		pathIDs = append(pathIDs, node.ID)
	}
	if exact, ok := g.Checkpoints[targetID]; ok && equalStrings(exact.State.PathNodeIDs, pathIDs) {
		return exact.State, nil
	}
	start := 0
	state := NewMaterializedState(g.RootNodeID)
	for i := len(path) - 1; i >= 0; i-- {
		checkpoint, ok := g.Checkpoints[path[i].ID]
		if !ok || !equalStrings(checkpoint.State.PathNodeIDs, pathIDs[:i+1]) {
			continue
		}
		state = checkpoint.State
		start = i + 1
		break
	}
	for _, node := range path[start:] {
		Apply(node.Delta, node.ID, &state)
	}
	return state, nil
}

// RecordCheckpoint snapshots the target state and prunes old checkpoints.
func (g *StoryGraph) RecordCheckpoint(targetID string, now models.Date) (ReplayCheckpoint, error) {
	if targetID == "" {
		targetID = g.HeadNodeID
	}
	state, err := g.Replay(targetID)
	if err != nil {
		return ReplayCheckpoint{}, err
	}
	if now.IsZero() {
		now = models.Now()
	}
	checkpoint := ReplayCheckpoint{NodeID: targetID, State: state, CreatedAt: now}
	g.Checkpoints[targetID] = checkpoint
	g.pruneCheckpoints(12)
	return checkpoint, nil
}
func (g *StoryGraph) hasNode(id string) bool {
	_, ok := g.Nodes[id]
	return ok
}

func sortNodes(nodes []PlotNode, rootID string) {
	sort.SliceStable(nodes, func(i, j int) bool {
		if nodes[i].ID == rootID && nodes[j].ID != rootID {
			return true
		}
		if nodes[j].ID == rootID && nodes[i].ID != rootID {
			return false
		}
		if !nodes[i].CreatedAt.Equal(nodes[j].CreatedAt.Time) {
			return nodes[i].CreatedAt.Before(nodes[j].CreatedAt.Time)
		}
		return nodes[i].ID < nodes[j].ID
	})
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

// UnmarshalJSON tolerates older graphs that omitted collections.
func (g *StoryGraph) UnmarshalJSON(data []byte) error {
	type plain StoryGraph
	var raw plain
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*g = StoryGraph(raw)
	g.normalize()
	return nil
}
