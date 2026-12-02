package narrative

import (
	"sort"
	"strings"
)

// DownstreamImpactedNodes returns all nodes reachable through causal edges.
func (g *StoryGraph) DownstreamImpactedNodes(nodeID string) []PlotNode {
	if !g.hasNode(nodeID) {
		return nil
	}
	children := map[string][]string{}
	for _, node := range g.Nodes {
		for _, parentID := range node.AllParentIDs() {
			children[parentID] = append(children[parentID], node.ID)
		}
	}
	visited := map[string]bool{nodeID: true}
	queue := append([]string(nil), children[nodeID]...)
	out := make([]PlotNode, 0)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if visited[id] {
			continue
		}
		visited[id] = true
		if child, ok := g.Nodes[id]; ok {
			out = append(out, child)
			queue = append(queue, children[id]...)
		}
	}
	sortNodes(out, g.RootNodeID)
	return out
}

// CausalAncestorSummaries returns compact ancestor labels for prompt context.
func (g *StoryGraph) CausalAncestorSummaries(targetID string, limit int) []string {
	if limit <= 0 {
		return nil
	}
	path, err := g.Lineage(targetID)
	if err != nil {
		return nil
	}
	if targetID == "" {
		targetID = g.HeadNodeID
	}
	lines := make([]string, 0)
	seen := map[string]bool{}
	for _, node := range path {
		if node.ID == g.RootNodeID || node.ID == targetID {
			continue
		}
		summary := strings.TrimSpace(node.Summary)
		if summary == "" || summary == "初始节点" {
			continue
		}
		line := "[" + node.BranchLabel + "] " + summary
		if node.ManuscriptAnchor != nil {
			quote := strings.TrimSpace(node.ManuscriptAnchor.Quote)
			if quote != "" {
				runes := []rune(quote)
				if len(runes) > 28 {
					quote = string(runes[:28]) + "…"
				}
				line += "（" + quote + "）"
			}
		}
		if !seen[line] {
			seen[line] = true
			lines = append(lines, line)
		}
	}
	if len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}
	return lines
}

func (g *StoryGraph) PlannedBeatSummary(targetID string) string {
	if targetID == "" {
		targetID = g.HeadNodeID
	}
	node, ok := g.Nodes[targetID]
	if !ok || node.ID == g.RootNodeID || node.ManuscriptAnchor != nil {
		return ""
	}
	summary := strings.TrimSpace(node.Summary)
	if summary == "" || summary == "初始节点" {
		return ""
	}
	return "[" + node.BranchLabel + "] " + summary
}

func (g *StoryGraph) WithoutCheckpoints() StoryGraph {
	return StoryGraph{
		RootNodeID: g.RootNodeID, HeadNodeID: g.HeadNodeID,
		Nodes: g.Nodes, Checkpoints: map[string]ReplayCheckpoint{},
	}
}

func (g *StoryGraph) invalidateCheckpoints(startID string) {
	children := map[string][]string{}
	for _, node := range g.Nodes {
		for _, parentID := range node.AllParentIDs() {
			children[parentID] = append(children[parentID], node.ID)
		}
	}
	visited := map[string]bool{}
	queue := []string{startID}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if visited[id] {
			continue
		}
		visited[id] = true
		delete(g.Checkpoints, id)
		queue = append(queue, children[id]...)
	}
}

func (g *StoryGraph) pruneCheckpoints(limit int) {
	for id := range g.Checkpoints {
		if !g.hasNode(id) {
			delete(g.Checkpoints, id)
		}
	}
	if limit <= 0 || len(g.Checkpoints) <= limit {
		return
	}
	children := map[string]bool{}
	for _, node := range g.Nodes {
		for _, parentID := range node.AllParentIDs() {
			children[parentID] = true
		}
	}
	keep := make([]string, 0, limit)
	if _, ok := g.Checkpoints[g.HeadNodeID]; ok {
		keep = append(keep, g.HeadNodeID)
	}
	leaves := make([]string, 0)
	for id := range g.Checkpoints {
		if id != g.HeadNodeID && !children[id] {
			leaves = append(leaves, id)
		}
	}
	sort.SliceStable(leaves, func(i, j int) bool {
		left := g.Checkpoints[leaves[i]]
		right := g.Checkpoints[leaves[j]]
		if !left.CreatedAt.Equal(right.CreatedAt.Time) {
			return left.CreatedAt.After(right.CreatedAt.Time)
		}
		return leaves[i] > leaves[j]
	})
	keep = append(keep, leaves...)
	if len(keep) < limit {
		others := make([]string, 0)
		kept := map[string]bool{}
		for _, id := range keep {
			kept[id] = true
		}
		for id := range g.Checkpoints {
			if !kept[id] {
				others = append(others, id)
			}
		}
		sort.SliceStable(others, func(i, j int) bool {
			left := g.Checkpoints[others[i]]
			right := g.Checkpoints[others[j]]
			if !left.CreatedAt.Equal(right.CreatedAt.Time) {
				return left.CreatedAt.After(right.CreatedAt.Time)
			}
			return others[i] > others[j]
		})
		keep = append(keep, others...)
	}
	allowed := map[string]bool{}
	for i, id := range keep {
		if i >= limit {
			break
		}
		allowed[id] = true
	}
	for id := range g.Checkpoints {
		if !allowed[id] {
			delete(g.Checkpoints, id)
		}
	}
}
