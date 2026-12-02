package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// extractNarrativeEntities asks the active provider for entity-page updates
// from the manuscript tail. Existing ids and names are resolved by the core
// parser before any new page is created.
func (a *App) extractNarrativeEntities(s *Session) {
	if a.entityExtracting || a.narrativeExtracting || a.narrativeSyncing {
		return
	}
	if s.NarrativeError != "" || s.NarrativeGraphError != "" {
		a.Toast("剧情线读取失败，先修好再补设定")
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
	excerpt := tailRunes(s.Editor.String(), 6000)
	if strings.TrimSpace(excerpt) == "" {
		a.Toast("正文还空着，先写一段再补设定")
		return
	}
	pages := sortedEntityPages(s.NarrativeState)
	a.entityExtracting = true
	a.entityExtractRun++
	run := a.entityExtractRun
	a.entityExtractStatus = "正在补人物与设定…"

	client := a.newProviderClient(provider, a.APIKey(provider.ID))
	request := llm.NewRequest(provider.ResolvedModel(), narrative.BuildEntityExtractionMessages(excerpt, pages, nil))
	request.Stream = false
	request.Temperature = 0.2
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
				if a.session != s || a.entityExtractRun != run {
					return
				}
				a.entityExtracting = false
				a.entityExtractStatus = "补设定失败：" + err.Error()
				a.Invalidate()
			})
			return
		}
		a.runOnUI(func() {
			if a.session != s || a.entityExtractRun != run {
				return
			}
			result, parseErr := narrative.ParseEntities(raw, sortedEntityPages(s.NarrativeState), nil, models.Now())
			if parseErr != nil {
				a.entityExtracting = false
				a.entityExtractStatus = "补设定失败：" + parseErr.Error()
				a.Invalidate()
				return
			}
			if len(result.Upserts) == 0 {
				a.entityExtracting = false
				a.entityExtractStatus = "没有需要新增或更新的设定"
				a.Invalidate()
				return
			}
			if s.NarrativeError != "" || s.NarrativeGraphError != "" {
				a.entityExtracting = false
				a.entityExtractStatus = "剧情线读取失败，结果未写入"
				a.Invalidate()
				return
			}
			parent := s.NarrativeGraph.HeadNodeID
			s.ApplyNarrativeNode(a, narrative.PlotNode{
				ID: models.NewID(), ParentID: &parent, BranchLabel: "补设定",
				Summary:                  fmt.Sprintf("补设定：新增 %d，更新 %d", result.Added, result.Updated),
				SecondaryCausalParentIDs: []string{},
				Delta:                    narrative.PlotNodeDelta{EntityPageUpserts: result.Upserts},
				CreatedAt:                models.Now(),
			})
			a.entityExtracting = false
			a.entityExtractStatus = fmt.Sprintf("已记录：新增 %d，更新 %d", result.Added, result.Updated)
			a.Invalidate()
		})
	}()
}
