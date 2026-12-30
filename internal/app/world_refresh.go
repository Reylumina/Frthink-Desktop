package app

import (
	"cmp"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/richtext"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/core/taskrun"
	"frthink/internal/core/workflow"
)

// startWorldRefresh sends the manuscript to the active provider in overlapping
// chunks. The source hash and saved offset decide whether to resume; cards and
// prose merge append-only so a later chunk cannot overwrite earlier facts.
func (c *worldController) startWorldRefresh(s *Session) {
	if s == nil || c.worldTask.Active() {
		return
	}
	settings := &c.app.settings
	provider, _, ok := c.app.readyProvider(settings.ActiveProvider())
	if !ok {
		return
	}
	world := s.Payload.World
	baseline := models.SnapshotWorldRefreshBaseline(world)
	world = models.CloneWorldBook(world)
	model := cmp.Or(strings.TrimSpace(settings.SummaryModel), provider.ResolvedModel())
	worldBuildInstruction := settings.WorldBuildInstruction
	chunkRunes, overlapRunes, err := c.worldRefreshWindow(model, world.Characters, world.StyleTemplate, worldBuildInstruction)
	if err != nil {
		c.app.Toast("世界刷新无法开始：" + err.Error())
		return
	}
	bodySnapshot := s.Body.Snapshot()
	var window *BodyWindow
	if s.BodyWindow != nil {
		copied := *s.BodyWindow
		window = &copied
	}
	projectID := s.Project.ID
	providerCopy := *provider
	apiKey := c.app.providerAPIKey(provider)

	refreshCtx, run, stop := c.worldTask.Start(c.app.lifecycleContext())
	c.setWorldTaskState("正在刷新世界…", taskrun.KindWorldRefresh, "刷新")
	c.app.tasks.Start(taskrun.KindWorldRefresh, run, "刷新")

	go func() {
		defer stop()
		started := time.Now()
		plan, earlyMessage := planWorldRefresh(c.app.store, projectID, bodySnapshot, window, &world, chunkRunes, overlapRunes)
		if earlyMessage != "" {
			c.finishWorldRefreshEarly(s, run, earlyMessage)
			return
		}
		client := c.app.newProviderClient(&providerCopy, apiKey)
		request := llm.NewRequest(model, nil)
		request.Stream = false
		request.Temperature = 0.2
		request.MaxTokens = max(providerCopy.MaxTokens, workflow.MinCompletionTokens)
		request.FailOnLength = true
		result := workflow.RunWorldRefreshChunks(workflow.WorldRefreshJob{
			Ctx:                   refreshCtx,
			Client:                client,
			Request:               request,
			World:                 &world,
			Manuscript:            plan.manuscript,
			Chunks:                plan.chunks,
			TotalRunes:            plan.totalRunes,
			SourceHash:            plan.sourceHash,
			WorldBuildInstruction: worldBuildInstruction,
			OnProgress: func(done, total int) {
				c.app.Update(func() {
					if c.app.session != s || !c.worldTask.Current(run) {
						return
					}
					msg := fmt.Sprintf("正在刷新世界 %d/%d…", done, total)
					c.setWorldRefresh(msg)
					c.app.tasks.Progress(taskrun.KindWorldRefresh, run, done, total, "extract", msg)
				})
			},
		})
		c.finishWorldRefresh(s, run, baseline, world, result, len(plan.chunks), started)
	}()
}

type worldRefreshPlan struct {
	manuscript string
	totalRunes int
	sourceHash string
	chunks     []workflow.Chunk
}

func planWorldRefresh(
	st *store.Store,
	projectID string,
	bodySnapshot richtext.Text,
	window *BodyWindow,
	world *models.WorldBook,
	chunkRunes, overlapRunes int,
) (worldRefreshPlan, string) {
	manuscript, err := snapshotManuscript(st, projectID, bodySnapshot, window)
	if err != nil {
		return worldRefreshPlan{}, "正文读取失败：" + err.Error()
	}
	if strings.TrimSpace(manuscript) == "" {
		return worldRefreshPlan{}, "当前正文为空，无法刷新人物卡。"
	}
	totalRunes := utf8.RuneCountInString(manuscript)
	sourceHash := workflow.SHA256Hex(manuscript)
	if world.AnalysisSourceHash != sourceHash {
		workflow.ResetWorldAnalysisState(world)
	}
	start := 0
	if world.AnalysisSourceHash == sourceHash && world.RefreshedUpTo > 0 && world.RefreshedUpTo <= totalRunes {
		start = world.RefreshedUpTo
	}
	if start >= totalRunes {
		return worldRefreshPlan{}, "当前正文已完成世界刷新。"
	}
	chunks := workflow.PlanChunks(manuscript, start, chunkRunes, overlapRunes)
	if len(chunks) == 0 {
		return worldRefreshPlan{}, "当前正文已完成世界刷新。"
	}
	return worldRefreshPlan{
		manuscript: manuscript,
		totalRunes: totalRunes,
		sourceHash: sourceHash,
		chunks:     chunks,
	}, ""
}

func (c *worldController) finishWorldRefreshEarly(s *Session, run uint64, message string) {
	c.app.runOnUI(func() {
		if c.app.session != s || !c.finishWorldTask(run) {
			return
		}
		c.app.tasks.Complete(taskrun.KindWorldRefresh, run, message)
		c.app.Toast(message)
	})
}

func (c *worldController) finishWorldTask(run uint64) bool {
	if !c.worldTask.Finish(run) {
		return false
	}
	c.setWorldTaskState("", "", "")
	return true
}

func (c *worldController) finishWorldRefresh(
	s *Session,
	run uint64,
	baseline models.WorldRefreshBaseline,
	nextWorld models.WorldBook,
	result workflow.WorldRefreshResult,
	chunkCount int,
	started time.Time,
) {
	c.app.runOnUI(func() {
		if c.app.session != s || !c.worldTask.Current(run) {
			return
		}
		if result.Processed > 0 {
			summary := fmt.Sprintf("将从正文提取的设定写入世界书（新增 %d 项、更新 %d 项），是否批准？", result.Added, result.Updated)
			c.app.requestAgentApproval(agentApprovalWorld, summary, func() {
				if c.app.session != s {
					return
				}
				models.MergeWorldRefreshSnapshot(&s.Payload.World, nextWorld, baseline)
				s.SaveNow(c.app)
			})
		}
		if !c.finishWorldTask(run) {
			return
		}
		if result.Canceled {
			c.app.tasks.Cancel(taskrun.KindWorldRefresh, run)
			c.app.Toast("已停止刷新")
			return
		}
		if result.Failure != nil {
			c.app.tasks.Fail(taskrun.KindWorldRefresh, run, result.Failure.Error())
			c.app.recordDiagnostic(models.DiagnosticEvent{
				Operation: "world_refresh",
				Stage:     "extract",
				Result:    "error",
				Failure:   result.Failure.Error(),
				Completed: result.Processed,
				Total:     chunkCount,
				ElapsedMs: time.Since(started).Milliseconds(),
			})
			c.app.Toast(result.Failure.Error())
			return
		}
		if result.Processed == 0 {
			c.app.tasks.Complete(taskrun.KindWorldRefresh, run, "当前正文已完成世界刷新。")
			c.app.Toast("当前正文已完成世界刷新。")
			return
		}
		summaryText := workflow.WorldRefreshSummary(result.Added, result.Updated)
		c.app.tasks.Complete(taskrun.KindWorldRefresh, run, summaryText)
		c.app.recordDiagnostic(models.DiagnosticEvent{
			Operation: "world_refresh",
			Stage:     "complete",
			Result:    "ok",
			Completed: result.Processed,
			Total:     chunkCount,
			ElapsedMs: time.Since(started).Milliseconds(),
		})
		c.app.Toast(summaryText)
	})
}

func (c *worldController) cancelWorldRefresh() {
	if !c.worldTask.Active() {
		return
	}
	kind := c.worldTaskKind
	if kind == "" {
		kind = taskrun.KindWorldRefresh
	}
	label := c.worldTaskLabel
	if label == "" {
		label = "刷新"
	}
	c.worldTask.Stop()
	c.app.tasks.Cancel(kind, 0)
	c.setWorldTaskState("", "", "")
	c.app.Toast("已停止" + label)
}

// worldRefreshWindow derives the chunk size from the effective input budget,
// not from a fixed character count. The prompt overhead is measured with the
// current character baseline, so a large world book also shrinks the chunks.
func (c *worldController) worldRefreshWindow(model string, characters []models.CharacterCard, styleTemplate, instruction string) (int, int, error) {
	settings := &c.app.settings
	return workflow.WindowSize(workflow.WindowParams{
		Settings:      *settings,
		ContextWindow: settings.ContextWindowTokens,
		Model:         model,
		Characters:    characters,
		StyleTemplate: styleTemplate,
		Instruction:   instruction,
	})
}
