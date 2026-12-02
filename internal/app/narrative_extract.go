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

func (a *App) narrativeExtraction(c *ui.Context, s *Session) {
	theme := c.Theme()
	ui.Row(c).Gap(Space2).Children(func() {
		if primaryButton(c, "读正文，补记忆").Disabled(a.narrativeExtracting || a.entityExtracting || a.narrativeSyncing).Clicked() {
			a.extractNarrative(s)
		}
		if quietButton(c, "补人物与设定").Disabled(a.entityExtracting || a.narrativeExtracting || a.narrativeSyncing).Clicked() {
			a.extractNarrativeEntities(s)
		}
		// The whole-book pass belongs with the other extraction actions rather than on a row
		// of its own; its progress stays below.
		if a.narrativeSyncing {
			if quietButton(c, "停止同步").Clicked() {
				a.stopNarrativeSync()
			}
		} else if quietButton(c, "整本同步").Disabled(a.narrativeExtracting || a.entityExtracting).Clicked() {
			a.startNarrativeSync(s)
		}
	})
	a.narrativeSyncControl(c, s)
	if a.narrativeExtractStatus != "" {
		ui.Text(c, a.narrativeExtractStatus).TextColor(theme.Text).FontSize(TypeCaptionSize)
	}
	if a.entityExtractStatus != "" {
		ui.Text(c, a.entityExtractStatus).TextColor(theme.Text).FontSize(TypeCaptionSize)
	}
	if a.commitExtractStatus != "" {
		ui.Text(c, a.commitExtractStatus).TextColor(theme.TextMuted).FontSize(TypeCaptionSize)
	}
}

// extractNarrative reads the tail of the manuscript and asks the active
// provider for state changes that already happened. The returned delta is
// appended as a story-graph node, never applied outside the graph.
func (a *App) extractNarrative(s *Session) {
	if a.narrativeExtracting || a.entityExtracting || a.narrativeSyncing {
		return
	}
	if s.NarrativeError != "" || s.NarrativeGraphError != "" {
		a.Toast("剧情线读取失败，先修好再补记忆")
		return
	}
	provider := a.settings.ActiveProvider()
	if provider == nil {
		a.Toast("先在设置里添加 AI 服务商")
		return
	}
	if a.APIKey(provider.ID) == "" {
		a.Toast("先在设置里填写 " + provider.DisplayTitle() + " 的 API Key")
		return
	}
	manuscript := s.Editor.String()
	excerpt := tailRunes(manuscript, 4000)
	if strings.TrimSpace(excerpt) == "" {
		a.Toast("正文还没有新的变化")
		return
	}
	baseOffset := s.manuscriptOffset() + utf16Length(manuscript) - utf16Length(excerpt)
	pages := sortedEntityPages(s.NarrativeState)
	threads := make([]narrative.ProspectiveThread, 0)
	for _, thread := range s.NarrativeState.Threads {
		if !thread.State.IsTerminal() {
			threads = append(threads, thread)
		}
	}
	nodeID := models.NewID()
	a.narrativeExtracting = true
	a.narrativeExtractRun++
	run := a.narrativeExtractRun
	a.narrativeExtractStatus = "正在读正文，补记忆…"

	client := a.newProviderClient(provider, a.APIKey(provider.ID))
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
		if err != nil {
			a.runOnUI(func() {
				if a.session != s || a.narrativeExtractRun != run {
					return
				}
				a.narrativeExtracting = false
				a.narrativeExtractStatus = "补记忆失败：" + err.Error()
				a.Invalidate()
			})
			return
		}
		a.runOnUI(func() {
			if a.session != s || a.narrativeExtractRun != run {
				return
			}
			result, parseErr := narrative.ParseDelta(raw, excerpt, nodeID, 0, baseOffset, sortedEntityPages(s.NarrativeState), models.Now())
			if parseErr != nil {
				a.narrativeExtracting = false
				a.narrativeExtractStatus = "续记失败：" + parseErr.Error()
				a.Invalidate()
				return
			}
			if s.NarrativeError != "" || s.NarrativeGraphError != "" {
				a.narrativeExtracting = false
				a.narrativeExtractStatus = "剧情线读取失败，结果未写入"
				a.Invalidate()
				return
			}
			if len(result.Delta.FactEvents) == 0 && len(result.Delta.EpistemicBeliefs) == 0 &&
				len(result.Delta.ThreadEvents) == 0 && len(result.Delta.EntityPageUpserts) == 0 {
				a.narrativeExtracting = false
				a.narrativeExtractStatus = fmt.Sprintf(
					"正文没有新变化，未采用计划 %d 条，无出处 %d 条",
					result.DroppedSpeculative, result.UngroundedFacts,
				)
				a.Invalidate()
				return
			}
			parent := s.NarrativeGraph.HeadNodeID
			s.ApplyNarrativeNode(a, narrative.PlotNode{
				ID: nodeID, ParentID: &parent, BranchLabel: "续记",
				Summary: fmt.Sprintf("续记：%d 条事实 / %d 条认知 / %d 个伏笔",
					len(result.Delta.FactEvents), len(result.Delta.EpistemicBeliefs), len(result.Delta.ThreadEvents)),
				SecondaryCausalParentIDs: []string{}, Delta: result.Delta, CreatedAt: models.Now(),
			})
			a.narrativeExtracting = false
			a.narrativeExtractStatus = fmt.Sprintf(
				"续记完成：事实 %d，认知 %d，伏笔 %d，未采用计划 %d，无出处降为推测 %d",
				len(result.Delta.FactEvents), len(result.Delta.EpistemicBeliefs),
				len(result.Delta.ThreadEvents), result.DroppedSpeculative, result.UngroundedFacts,
			)
			a.Invalidate()
		})
	}()
}

func tailRunes(text string, limit int) string {
	runes := []rune(text)
	if limit <= 0 || len(runes) <= limit {
		return text
	}
	return string(runes[len(runes)-limit:])
}
