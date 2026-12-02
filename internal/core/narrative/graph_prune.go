package narrative

import "sort"

// RemoveNodesForMessages drops the beats that the given chat turns produced, together
// with everything that descends from them, and returns the ids it removed in creation
// order. iOS does the same through `pruneStoryNodes(forMessageIDs:removedUserContents:)`
// so a withdrawn instruction does not leave plot behind that nothing introduced.
func (g *StoryGraph) RemoveNodesForMessages(messageIDs map[string]bool) []string {
	if g == nil || len(g.Nodes) == 0 || len(messageIDs) == 0 {
		return nil
	}
	roots := make([]string, 0, 2)
	for id, node := range g.Nodes {
		if id == g.RootNodeID || node.SourceMessageID == nil {
			continue
		}
		if messageIDs[*node.SourceMessageID] {
			roots = append(roots, id)
		}
	}
	if len(roots) == 0 {
		return nil
	}
	sort.SliceStable(roots, func(i, j int) bool {
		left, right := g.Nodes[roots[i]], g.Nodes[roots[j]]
		if left.CreatedAt != right.CreatedAt {
			return left.CreatedAt.Time.Before(right.CreatedAt.Time)
		}
		return roots[i] < roots[j]
	})

	children := g.childrenByParent()
	doomed := make(map[string]bool, len(roots))
	queue := append([]string(nil), roots...)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if doomed[id] {
			continue
		}
		doomed[id] = true
		queue = append(queue, children[id]...)
	}

	removed := make([]string, 0, len(doomed))
	for id := range doomed {
		removed = append(removed, id)
	}
	sort.SliceStable(removed, func(i, j int) bool {
		left, right := g.Nodes[removed[i]], g.Nodes[removed[j]]
		if left.CreatedAt != right.CreatedAt {
			return left.CreatedAt.Time.Before(right.CreatedAt.Time)
		}
		return removed[i] < removed[j]
	})

	// The head moves to the nearest surviving ancestor of the earliest removed beat, so
	// the workspace keeps a state the author can keep writing from.
	if doomed[g.HeadNodeID] {
		g.HeadNodeID = g.survivingAncestor(roots[0], doomed)
	}
	for id := range doomed {
		delete(g.Nodes, id)
	}
	for id := range g.Checkpoints {
		if doomed[id] {
			delete(g.Checkpoints, id)
		}
	}
	for _, id := range removed {
		g.invalidateCheckpoints(id)
	}
	g.normalize()
	return removed
}

// childrenByParent indexes the graph by every causal parent, so a subtree walk follows
// secondary edges as well as the primary one.
func (g *StoryGraph) childrenByParent() map[string][]string {
	children := make(map[string][]string, len(g.Nodes))
	for id, node := range g.Nodes {
		for _, parent := range node.AllParentIDs() {
			children[parent] = append(children[parent], id)
		}
	}
	return children
}

// survivingAncestor walks up from a removed node until it finds one that stays.
func (g *StoryGraph) survivingAncestor(id string, doomed map[string]bool) string {
	node, ok := g.Nodes[id]
	for ok {
		if node.ParentID == nil || *node.ParentID == "" {
			break
		}
		parent := *node.ParentID
		if !doomed[parent] {
			return parent
		}
		node, ok = g.Nodes[parent]
	}
	return g.RootNodeID
}
