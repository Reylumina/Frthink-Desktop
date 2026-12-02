package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

func (a *App) narrativePyramid(c *ui.Context, s *Session) {
	theme := c.Theme()
	pyramid := s.NarrativeState.Pyramid
	ui.Text(c, fmt.Sprintf("场拍 %d · 阶段 %d · 卷纲 %d",
		len(pyramid.RecentSceneCards), len(pyramid.ClosedPlotlines), len(pyramid.VolumeOneLiners))).
		TextColor(theme.TextMuted).FontSize(TypeCaptionSize)
	ui.Row(c).Gap(Space2).Children(func() {
		sceneNeeded := narrative.SceneRollupNeeded(pyramid)
		volumeNeeded := narrative.VolumeRollupNeeded(pyramid)
		if sceneNeeded && quietButton(c, "巩固场拍").Disabled(a.pyramidConsolidating).Clicked() {
			a.consolidatePyramid(s, false)
		}
		if volumeNeeded && quietButton(c, "巩固卷纲").Disabled(a.pyramidConsolidating).Clicked() {
			a.consolidatePyramid(s, true)
		}
		if !sceneNeeded && !volumeNeeded {
			ui.Text(c, "场拍达到 6 条或阶段达到 10 条后可以滚动巩固。").TextColor(theme.TextMuted).FontSize(TypeCaptionSize)
		}
	})
	if a.pyramidConsolidateStatus != "" {
		ui.Text(c, a.pyramidConsolidateStatus).TextColor(theme.Text).FontSize(TypeCaptionSize)
	}
}

func (a *App) consolidatePyramid(s *Session, volume bool) {
	if a.pyramidConsolidating {
		return
	}
	if s.NarrativeError != "" || s.NarrativeGraphError != "" {
		a.Toast("剧情线读取失败，先修好再整理")
		return
	}
	var items []string
	if volume {
		items = narrative.PendingPlotlines(s.NarrativeState.Pyramid)
	} else {
		items = narrative.PendingSceneCards(s.NarrativeState.Pyramid)
	}
	if len(items) == 0 {
		a.Toast("当前没有可巩固的条目")
		return
	}
	fallback := narrative.DeterministicRollupSummary(items, 120)
	if volume {
		fallback = narrative.DeterministicRollupSummary(items, 150)
	}
	provider := a.settings.ActiveProvider()
	if provider == nil || a.providerAPIKey(provider) == "" {
		a.applyPyramidSummary(s, volume, fallback, len(items), "已用离线摘要巩固")
		return
	}

	messages := narrative.BuildSceneRollupMessages(items)
	if volume {
		messages = narrative.BuildVolumeRollupMessages(items)
	}
	client := a.newProviderClient(provider, a.providerAPIKey(provider))
	request := llm.NewRequest(provider.ResolvedModel(), messages)
	request.Stream = false
	request.Temperature = 0.2
	request.MaxTokens = 2048
	request.FailOnLength = true

	a.pyramidConsolidating = true
	a.pyramidConsolidateRun++
	run := a.pyramidConsolidateRun
	a.pyramidConsolidateStatus = "正在整理长篇记忆…"
	a.Invalidate()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		raw, err := client.Complete(ctx, request)
		a.runOnUI(func() {
			if a.session != s || a.pyramidConsolidateRun != run {
				return
			}
			a.pyramidConsolidating = false
			if err != nil {
				a.applyPyramidSummary(s, volume, fallback, len(items), "模型调用失败，已用离线摘要巩固")
				return
			}
			summary := strings.TrimSpace(raw)
			status := "已巩固"
			if summary == "" {
				summary = fallback
				status = "模型返回为空，已用离线摘要巩固"
			}
			a.applyPyramidSummary(s, volume, summary, len(items), status)
		})
	}()
}

func (a *App) applyPyramidSummary(s *Session, volume bool, summary string, consumed int, status string) {
	patch := narrative.SceneRollupPatch(summary, consumed)
	if volume {
		patch = narrative.VolumeRollupPatch(summary, consumed)
	}
	nodeID := models.NewID()
	parent := s.NarrativeGraph.HeadNodeID
	s.ApplyNarrativeNode(a, narrative.PlotNode{
		ID: nodeID, ParentID: &parent, BranchLabel: "长篇记忆",
		Summary:                  fmt.Sprintf("整理长篇记忆：%d 条", consumed),
		SecondaryCausalParentIDs: []string{},
		Delta:                    narrative.PlotNodeDelta{PyramidPatch: &patch},
		CreatedAt:                models.Now(),
	})
	a.pyramidConsolidateStatus = status
	a.Invalidate()
}
