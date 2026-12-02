package app

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// commitInsertNarrative records the accepted prose as a local plot node. The
// node anchors the prose to the graph so undo can return to the previous head;
// when 采纳正文后自动更新世界与伏笔 is on, a background extraction then fills
// in the narrative delta for the passage.
func (s *Session) commitInsertNarrative(a *App, receipt *models.BodyAppendReceipt, messageID string) {
	if s.NarrativeError != "" || s.NarrativeGraphError != "" {
		return
	}
	previous := s.NarrativeGraph.HeadNodeID
	if previous == "" {
		previous = s.NarrativeGraph.RootNodeID
	}
	if previous == "" {
		return
	}
	nodeID := models.NewID()
	anchor := narrative.NewTextSpanAnchor(0, receipt.Location, utf16Length(receipt.Text), receipt.Text, "")
	source := messageID
	node := narrative.PlotNode{
		ID:                       nodeID,
		ParentID:                 &previous,
		SecondaryCausalParentIDs: []string{},
		BranchLabel:              "采纳",
		Summary:                  "插入正文",
		ManuscriptAnchor:         &anchor,
		SourceMessageID:          &source,
		Delta:                    narrative.PlotNodeDelta{},
		CreatedAt:                models.Now(),
	}
	s.ApplyNarrativeNode(a, node)
	if s.NarrativeGraph.HeadNodeID != nodeID {
		return
	}
	receipt.GraphPreviousHeadID = previous
	receipt.GraphNodeID = nodeID
	if a.settings.SleepTimeStateSync && utf8.RuneCountInString(strings.TrimSpace(receipt.Text)) >= 40 {
		a.startCommitExtraction(s, *receipt, messageID)
	}
}

// startCommitExtraction enriches the just-committed prose node with the
// narrative delta of that passage. It runs in the background and skips when
// the node was undone before the model answered.
func (a *App) startCommitExtraction(s *Session, receipt models.BodyAppendReceipt, sourceMessageID string) {
	if a.commitExtracting || a.narrativeExtracting || a.entityExtracting || a.narrativeSyncing {
		return
	}
	if receipt.GraphNodeID == "" || strings.TrimSpace(receipt.Text) == "" {
		return
	}
	provider := a.narrativeSyncProvider()
	if provider == nil {
		return
	}
	key := a.providerAPIKey(provider)
	if key == "" {
		return
	}
	pages := sortedEntityPages(s.NarrativeState)
	threads := make([]narrative.ProspectiveThread, 0)
	for _, thread := range s.NarrativeState.Threads {
		if !thread.State.IsTerminal() {
			threads = append(threads, thread)
		}
	}
	excerpt := strings.TrimSpace(receipt.Text)
	nodeID := receipt.GraphNodeID
	a.commitExtracting = true
	a.commitExtractRun++
	run := a.commitExtractRun
	a.commitExtractStatus = "正在补记采纳正文…"
	client := a.newProviderClient(provider, key)
	request := llm.NewRequest(provider.ResolvedModel(), narrative.BuildExtractionMessages(excerpt, pages, threads))
	request.Stream = false
	request.Temperature = provider.Temperature
	request.MaxTokens = provider.MaxTokens
	if request.MaxTokens <= 0 {
		request.MaxTokens = 4096
	}
	request.FailOnLength = true

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		raw, err := client.Complete(ctx, request)
		a.Update(func() {
			if a.session != s || a.commitExtractRun != run {
				return
			}
			a.commitExtracting = false
			if err != nil {
				a.commitExtractStatus = "补记失败：" + err.Error()
				a.Invalidate()
				return
			}
			result, parseErr := narrative.ParseDelta(raw, excerpt, nodeID, 0, receipt.Location, pages, models.Now())
			if parseErr != nil {
				a.commitExtractStatus = "补记失败：" + parseErr.Error()
				a.Invalidate()
				return
			}
			if _, exists := s.NarrativeGraph.Nodes[nodeID]; !exists {
				a.commitExtractStatus = "采纳已被撤销，补记结果未写入"
				a.Invalidate()
				return
			}
			a.applySceneShift(s, receipt.Location, sourceMessageID, result.SceneTransition)
			if len(result.Delta.FactEvents) == 0 && len(result.Delta.EpistemicBeliefs) == 0 &&
				len(result.Delta.ThreadEvents) == 0 && len(result.Delta.EntityPageUpserts) == 0 {
				a.commitExtractStatus = fmt.Sprintf("采纳正文没有新增事实，未采用计划 %d 条", result.DroppedSpeculative)
				a.Invalidate()
				return
			}
			if err := s.NarrativeGraph.UpdateNodeDelta(nodeID, result.Delta); err != nil {
				a.commitExtractStatus = "补记失败：" + err.Error()
				a.Invalidate()
				return
			}
			state, err := s.NarrativeGraph.Replay(s.NarrativeGraph.HeadNodeID)
			if err != nil {
				a.commitExtractStatus = "补记重放失败：" + err.Error()
				a.Invalidate()
				return
			}
			s.adoptReplayedState(state)
			s.NarrativeDirty = true
			s.NarrativeGraphDirty = true
			s.SaveNarrativeNow(a)
			s.SaveStoryGraphNow(a)
			a.commitExtractStatus = fmt.Sprintf("采纳补记：事实 %d，认知 %d，伏笔 %d",
				len(result.Delta.FactEvents), len(result.Delta.EpistemicBeliefs), len(result.Delta.ThreadEvents))
			a.Invalidate()
		})
	}()
}

func (s *Session) replayGraphHead(a *App) {
	state, err := s.NarrativeGraph.Replay(s.NarrativeGraph.HeadNodeID)
	if err != nil {
		a.Toast("重放剧情线失败：" + err.Error())
		return
	}
	s.adoptReplayedState(state)
	s.NarrativeDirty = true
	s.NarrativeGraphDirty = true
	s.SaveNarrativeNow(a)
	s.SaveStoryGraphNow(a)
}

// undoInsertNarrative removes the local commit node and returns the graph to
// the head it had before the accepted prose.
func (s *Session) undoInsertNarrative(a *App, receipt *models.BodyAppendReceipt) {
	if receipt == nil || receipt.GraphNodeID == "" {
		return
	}
	if s.NarrativeError != "" || s.NarrativeGraphError != "" {
		return
	}
	_ = s.NarrativeGraph.RemoveLeafNode(receipt.GraphNodeID)
	if receipt.GraphPreviousHeadID != "" {
		if err := s.NarrativeGraph.Checkout(receipt.GraphPreviousHeadID); err != nil {
			return
		}
	}
	s.replayGraphHead(a)
}

// redoInsertNarrative restores the local commit node, reusing its id when it
// still exists and rebuilding it from the body receipt otherwise.
func (s *Session) redoInsertNarrative(a *App, receipt *models.BodyAppendReceipt) {
	if receipt == nil || receipt.GraphNodeID == "" {
		return
	}
	if s.NarrativeError != "" || s.NarrativeGraphError != "" {
		return
	}
	if _, ok := s.NarrativeGraph.Nodes[receipt.GraphNodeID]; ok {
		if err := s.NarrativeGraph.Checkout(receipt.GraphNodeID); err != nil {
			return
		}
	} else {
		parent := receipt.GraphPreviousHeadID
		if parent == "" {
			parent = s.NarrativeGraph.RootNodeID
		}
		anchor := narrative.NewTextSpanAnchor(0, receipt.Location, utf16Length(receipt.Text), receipt.Text, "")
		node := narrative.PlotNode{
			ID:                       receipt.GraphNodeID,
			ParentID:                 &parent,
			SecondaryCausalParentIDs: []string{},
			BranchLabel:              "采纳",
			Summary:                  "插入正文",
			ManuscriptAnchor:         &anchor,
			Delta:                    narrative.PlotNodeDelta{},
			CreatedAt:                models.Now(),
		}
		if err := s.NarrativeGraph.AppendNode(node, true); err != nil {
			return
		}
	}
	s.replayGraphHead(a)
}
