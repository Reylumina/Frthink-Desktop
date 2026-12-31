package app

import (
	"cmp"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/richtext"

	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/core/workflow"
	"frthink/internal/engine/workspace"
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
	model := cmp.Or(strings.TrimSpace(settings.ResolveModel(models.ModelRoleWorld)), provider.ResolvedModel())
	worldBuildInstruction := settings.WorldBuildInstruction
	chunkRunes, overlapRunes, err := c.worldRefreshWindow(model, world.Characters, world.StyleTemplate, worldBuildInstruction)
	if err != nil {
		c.app.Toast("世界刷新无法开始：" + err.Error())
		return
	}
	bodySnapshot := s.Body.Snapshot()
	var window *workspace.BodyWindow
	if s.BodyWindow != nil {
		copied := s.BodyWindow.Clone()
		window = &copied
	}
	projectID := s.Project.ID
	providerCopy := *provider
	apiKey := c.app.providerCtrl.providerAPIKey(provider)

	refreshCtx, run, stop := c.worldTask.Start(c.app.lifecycleContext())
	c.setWorldTaskState("正在刷新世界…", taskrun.KindWorldRefresh, "刷新")
	c.app.tasks.Start(taskrun.KindWorldRefresh, run, "刷新")
	c.app.tasks.SetCancel(taskrun.KindWorldRefresh, run, stop)

	go func() {
		defer stop()
		started := time.Now()
		plan, earlyMessage := planWorldRefresh(c.app.ws, projectID, bodySnapshot, window, &world, chunkRunes, overlapRunes)
		if earlyMessage != "" {
			c.finishWorldRefreshEarly(s, run, earlyMessage)
			return
		}
		result := c.app.ai.RunWorldRefresh(
			refreshCtx,
			providerCopy,
			apiKey,
			model,
			&world,
			plan.manuscript,
			plan.chunks,
			plan.totalRunes,
			plan.sourceHash,
			worldBuildInstruction,
			func(done, total int) {
				c.app.Update(func() {
					if c.app.session != s || !c.worldTask.Current(run) {
						return
					}
					msg := fmt.Sprintf("正在刷新世界 %d/%d…", done, total)
					c.setWorldRefresh(msg)
					c.app.tasks.Progress(taskrun.KindWorldRefresh, run, done, total, "extract", msg)
				})
			},
		)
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
	ws *workspace.Service,
	projectID string,
	bodySnapshot richtext.Text,
	window *workspace.BodyWindow,
	world *models.WorldBook,
	chunkRunes, overlapRunes int,
) (worldRefreshPlan, string) {
	manuscript, err := workspace.SnapshotManuscript(ws, projectID, bodySnapshot.String(), window)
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
	if len(chunks) > workflow.MaxWorldRefreshChunks {
		chunks = chunks[:workflow.MaxWorldRefreshChunks]
	}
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
			c.app.settingsCtrl.requestAgentApproval(agentApprovalWorld, summary, func() {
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

// startMaterialExtract runs standalone plot-event or imitation-template
// extraction without overwriting world.PlotOutline or mis-routing to the
// character-only world refresh flow.
func (c *worldController) startMaterialExtract(s *Session, mode workflow.MaterialExtractMode) {
	if s == nil || c.worldTask.Active() {
		return
	}
	settings := &c.app.settings
	provider, _, ok := c.app.readyProvider(settings.ActiveProvider())
	if !ok {
		return
	}
	label := "剧情提炼"
	instruction := settings.PlotOutlineInstruction
	if mode == workflow.MaterialExtractImitation {
		label = "文风提炼"
		instruction = settings.ImitationInstruction
	}
	bodySnapshot := s.Body.Snapshot()
	var window *workspace.BodyWindow
	if s.BodyWindow != nil {
		copied := s.BodyWindow.Clone()
		window = &copied
	}
	projectID := s.Project.ID
	worldCopy := models.CloneWorldBook(s.Payload.World)
	settingsCopy := models.CloneAppSettings(*settings)
	providerCopy := *provider
	apiKey := c.app.providerCtrl.providerAPIKey(provider)

	extractCtx, run, stop := c.worldTask.Start(c.app.lifecycleContext())
	c.setWorldTaskState("正在执行"+label+"…", taskrun.KindWorldRefresh, label)
	c.app.tasks.Start(taskrun.KindWorldRefresh, run, label)
	c.app.tasks.SetCancel(taskrun.KindWorldRefresh, run, stop)

	go func() {
		defer stop()
		manuscript, err := workspace.SnapshotManuscript(c.app.ws, projectID, bodySnapshot.String(), window)
		if err != nil {
			c.finishWorldRefreshEarly(s, run, "正文读取失败："+err.Error())
			return
		}
		if strings.TrimSpace(manuscript) == "" {
			c.finishWorldRefreshEarly(s, run, "当前正文为空，无法执行"+label+"。")
			return
		}
		res := c.app.ai.RunMaterialExtract(extractCtx, settingsCopy, providerCopy, apiKey, mode, &worldCopy, manuscript, instruction, func(done, total int) {
			c.app.Update(func() {
				if c.app.session != s || !c.worldTask.Current(run) {
					return
				}
				msg := fmt.Sprintf("正在%s %d/%d…", label, done, total)
				c.setWorldRefresh(msg)
				c.app.tasks.Progress(taskrun.KindWorldRefresh, run, done, total, string(mode), msg)
			})
		})
		c.app.runOnUI(func() {
			if c.app.session != s || !c.finishWorldTask(run) {
				return
			}
			if res.Canceled {
				c.app.tasks.Cancel(taskrun.KindWorldRefresh, run)
				c.app.Toast("已停止" + label)
				return
			}
			if res.Failure != nil {
				c.app.tasks.Fail(taskrun.KindWorldRefresh, run, res.Failure.Error())
				c.app.Toast(res.Failure.Error())
				return
			}
			s.Payload.World.MaterialChunkHashes = worldCopy.MaterialChunkHashes
			s.Payload.World.MaterialSourceProgress = worldCopy.MaterialSourceProgress
			if mode == workflow.MaterialExtractPlot {
				s.Payload.World.Events = worldCopy.Events
			} else {
				s.Payload.World.StyleTemplate = worldCopy.StyleTemplate
			}
			s.SaveNow(c.app)
			msg := fmt.Sprintf("%s完成：新增 %d 条事件卡（跳过 %d 段）", label, res.AddedEvents, res.Skipped)
			if mode == workflow.MaterialExtractImitation {
				msg = fmt.Sprintf("%s完成：新增 %d 条文风规则（跳过 %d 段）", label, res.AddedRules, res.Skipped)
			}
			c.app.tasks.Complete(taskrun.KindWorldRefresh, run, msg)
			c.app.Toast(msg)
			c.invalidateWorld()
		})
	}()
}
