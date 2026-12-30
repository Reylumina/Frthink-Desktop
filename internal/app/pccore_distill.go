package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"frthink/internal/core/diagnostics"
	"frthink/internal/core/distill"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/core/workflow"
	"frthink/internal/engine/runtime"
	"frthink/internal/engine/workspace"
)

func newPCCoreController(a *App) *pcCoreController {
	diagPath := ""
	if root := a.ws.Root(); root != "" {
		diagPath = filepath.Join(root, "task-diagnostics.json")
	}
	a.diagnostics = diagnostics.NewRecorder(diagPath)
	ctrl := &pcCoreController{app: a}
	ctrl.initServer()
	return ctrl
}

type distillBackend string

const (
	distillBackendOnline distillBackend = "online"
	distillBackendPCCore distillBackend = "pc_core"
)

func configuredDistillBackend(settings models.AppSettings) distillBackend {
	if distillBackend(settings.HeavyDistillationBackend) == distillBackendPCCore {
		return distillBackendPCCore
	}
	return distillBackendOnline
}

func (c *pcCoreController) loadCoreDistillConfig() (workflow.DistillConfig, error) {
	state := c.coreState.Load()
	if state == nil || !state.hasProvider {
		return workflow.DistillConfig{}, errors.New("未配置可用的 AI 服务商")
	}
	return workflow.DistillConfig{
		Provider:              state.provider,
		APIKey:                state.apiKey,
		SummaryModel:          state.summaryModel,
		WorldBuildInstruction: state.worldBuildInstruction,
		InputBudgetTokens:     state.inputBudgetTokens,
		ReservedOutputTokens:  state.reservedOutputTokens,
		ContextWindowTokens:   state.contextWindowTokens,
		NewClient:             c.app.ai.NewClient,
	}, nil
}

func (c *pcCoreController) startHeavyDistillation(s *Session) {
	worldTask := c.app.world.worldTaskSlot()
	if s == nil || worldTask.Active() {
		return
	}
	const label = "重型蒸馏"
	world := s.Payload.World
	baseline := &models.DistillationBaseline{
		SourceID:           s.Project.ID,
		BaselineRevision:   s.Project.Revision,
		Characters:         models.CloneCharacterCards(world.Characters),
		PlotEvents:         models.CloneEventCards(world.Events),
		ImitationTemplate:  world.StyleTemplate,
		GlobalPersona:      c.app.settings.WorldBuildInstruction,
		DistillInstruction: world.DistillInstruction,
	}
	var checkpoint models.OnlineDistillationCheckpoint
	hasCheckpoint := false
	if saved := s.Payload.OnlineDistillationCheckpoint; saved != nil {
		checkpoint = *saved
		checkpoint.Characters = models.CloneCharacterCards(saved.Characters)
		checkpoint.Events = models.CloneEventCards(saved.Events)
		hasCheckpoint = true
	}
	bodySnapshot := s.Body.Snapshot()
	var window *workspace.BodyWindow
	if s.BodyWindow != nil {
		copied := s.BodyWindow.Clone()
		window = &copied
	}
	ws := c.app.ws
	projectID := s.Project.ID
	backend := string(configuredDistillBackend(c.app.settings))
	deviceToken := c.app.settings.CoreDeviceToken

	ctx, run, stop := worldTask.Start(c.app.lifecycleContext())
	c.app.world.setWorldTaskState("正在执行"+label+"…", taskrun.KindDistillation, label)
	c.app.tasks.Start(taskrun.KindDistillation, run, label)

	go func() {
		defer stop()
		finishEarly := func(message string, canceled bool, failed bool) {
			c.app.runOnUI(func() {
				if c.app.session != s || !worldTask.Current(run) {
					return
				}
				worldTask.Finish(run)
				c.app.world.setWorldTaskState("", "", "")
				switch {
				case canceled:
					c.app.tasks.Cancel(taskrun.KindDistillation, run)
				case failed:
					c.app.tasks.Fail(taskrun.KindDistillation, run, message)
				default:
					c.app.tasks.Complete(taskrun.KindDistillation, run, message)
				}
				c.app.Toast(message)
			})
		}
		manuscript, err := workspace.SnapshotManuscript(ws, projectID, bodySnapshot.String(), window)
		if err != nil {
			finishEarly("正文读取失败："+err.Error(), false, true)
			return
		}
		if strings.TrimSpace(manuscript) == "" {
			finishEarly("当前正文为空，无法执行重型蒸馏。", false, false)
			return
		}
		if ctx.Err() != nil {
			finishEarly("已停止"+label, true, false)
			return
		}
		sourceHash := workflow.SHA256Hex(manuscript)
		baseline.SourceSHA256 = sourceHash
		if hasCheckpoint && checkpoint.SourceHash == sourceHash && checkpoint.Start > 0 {
			baseline.Cursor.ProcessedUTF16 = checkpoint.Start
		}
		patch, err := c.pcCore.RunDistillation(
			ctx,
			backend,
			deviceToken,
			manuscript,
			baseline,
			func(done, total int, stage string) {
				c.app.Update(func() {
					if c.app.session != s || !worldTask.Current(run) {
						return
					}
					msg := fmt.Sprintf("正在%s %d/%d（%s）…", label, done, total, stage)
					c.app.world.setWorldRefresh(msg)
					c.app.tasks.Progress(taskrun.KindDistillation, run, done, total, stage, msg)
				})
			},
			func(msg string) {
				c.app.Update(func() {
					c.app.Toast(msg)
				})
			},
		)
		c.finishHeavyDistillation(ctx, s, run, label, sourceHash, patch, err)
	}()
}

func (c *pcCoreController) finishHeavyDistillation(
	ctx context.Context,
	s *Session,
	run uint64,
	label string,
	sourceHash string,
	patch models.VerifiedPatch,
	err error,
) {
	worldTask := c.app.world.worldTaskSlot()
	c.app.runOnUI(func() {
		if c.app.session != s || !worldTask.Current(run) {
			return
		}
		worldTask.Finish(run)
		c.app.world.setWorldTaskState("", "", "")

		if ctx.Err() == context.Canceled {
			c.app.tasks.Cancel(taskrun.KindDistillation, run)
			c.app.Toast("已停止" + label)
			return
		}
		if err != nil {
			c.app.tasks.Fail(taskrun.KindDistillation, run, err.Error())
			c.app.Toast(label + "失败：" + err.Error())
			return
		}
		updateCheckpoint := func() {
			s.Payload.OnlineDistillationCheckpoint = &models.OnlineDistillationCheckpoint{
				SourceHash: sourceHash,
				Start:      patch.Cursor.ProcessedUTF16,
				Stage:      3,
			}
		}
		applyPatch := func() (int, int) {
			ac, ae := runtime.ApplyVerifiedPatch(&s.Payload.World, patch, true)
			updateCheckpoint()
			s.SaveNow(c.app)
			return ac, ae
		}
		if len(patch.Characters) == 0 && len(patch.PlotEvents) == 0 && patch.Imitation == nil {
			updateCheckpoint()
			s.SaveNow(c.app)
			c.app.tasks.Complete(taskrun.KindDistillation, run, label+"已完成，正文无新增变更")
			c.app.Toast(label + "已完成，正文无新增变更")
			return
		}
		c.app.tasks.Complete(taskrun.KindDistillation, run, label+"已完成，待确认合入")
		if len(patch.Conflicts) > 0 {
			c.app.confirm.ask(
				label+"发现设定冲突",
				fmt.Sprintf("检测到 %d 处人物设定差异（例如「%s」）。\n确定 = 合并全部新设定（含冲突项），取消 = 暂不合入本次蒸馏结果。", len(patch.Conflicts), patch.Conflicts[0].Subject),
				false,
				func() {
					if c.app.session != s {
						return
					}
					ac, ae := applyPatch()
					c.app.Toast(fmt.Sprintf("%s完成：新增 %d 人物、%d 事件", label, ac, ae))
					c.app.world.invalidateWorld()
				},
			)
			return
		}
		summary := fmt.Sprintf("将%s结果合入世界书（预计变更 %d 处），是否批准？", label, len(patch.Characters)+len(patch.PlotEvents))
		c.app.settingsCtrl.requestAgentApproval(agentApprovalWorld, summary, func() {
			if c.app.session != s {
				return
			}
			ac, ae := applyPatch()
			quotePct := 0.0
			if patch.Imitation != nil {
				quotePct = patch.Imitation.QuoteRatio * 100
			}
			c.app.Toast(fmt.Sprintf("%s完成：新增 %d 人物、%d 事件（对白占比 %.1f%%）", label, ac, ae, quotePct))
			c.app.world.invalidateWorld()
		})
	})
}

func quickDistillTaskID(s *Session) string {
	if s == nil {
		return ""
	}
	return "quick-" + s.Project.ID
}

func quickStageName(stage int) string {
	switch stage {
	case 0:
		return "正在提取"
	case 1:
		return "正在筛选候选"
	case 2:
		return "正在定向补读"
	case 3:
		return "正在综合推敲"
	case 4:
		return "已完成"
	default:
		return "正在校验"
	}
}

func (c *pcCoreController) startQuickDistillation(s *Session) {
	worldTask := c.app.world.worldTaskSlot()
	if s == nil || worldTask.Active() {
		return
	}
	provider, _, ok := c.app.readyProvider(c.app.settings.ActiveProvider())
	if !ok {
		return
	}
	const label = "快速蒸馏"
	bodySnapshot := s.Body.Snapshot()
	var window *workspace.BodyWindow
	if s.BodyWindow != nil {
		copied := s.BodyWindow.Clone()
		window = &copied
	}
	ws := c.app.ws
	projectID := s.Project.ID
	bodyRev := s.Project.Revision
	instruction := s.Payload.World.DistillInstruction
	settingsCopy := models.CloneAppSettings(c.app.settings)
	providerCopy := *provider
	apiKey := c.app.providerCtrl.providerAPIKey(provider)
	cpStore := c.app.world.quickStore
	taskID := quickDistillTaskID(s)

	ctx, run, stop := worldTask.Start(c.app.lifecycleContext())
	c.app.world.setWorldTaskState("正在执行"+label+"…", taskrun.KindDistillation, label)
	c.app.tasks.Start(taskrun.KindDistillation, run, label)

	go func() {
		defer stop()
		manuscript, err := workspace.SnapshotManuscript(ws, projectID, bodySnapshot.String(), window)
		if err == nil && strings.TrimSpace(manuscript) == "" {
			err = errors.New("当前正文为空，无法执行快速蒸馏")
		}
		if err != nil {
			c.app.runOnUI(func() {
				if c.app.session != s || !worldTask.Current(run) {
					return
				}
				worldTask.Finish(run)
				c.app.world.setWorldTaskState("", "", "")
				c.app.tasks.Fail(taskrun.KindDistillation, run, err.Error())
				c.app.Toast(err.Error())
			})
			return
		}
		res, runErr := c.app.ai.RunQuickDistill(ctx, settingsCopy, providerCopy, apiKey, runtime.QuickDistillInput{
			TaskID:             taskID,
			Manuscript:         manuscript,
			BodyRevision:       bodyRev,
			DistillInstruction: instruction,
			IncludeEvidence:    true,
			EnableReread:       true,
			CheckpointStore:    cpStore,
		}, func(cp *distill.QuickCheckpoint) {
			stageLabel := quickStageName(cp.Stage)
			reqCount := cp.RequestCount
			stage := cp.Stage
			c.app.Update(func() {
				if c.app.session != s || !worldTask.Current(run) {
					return
				}
				c.app.world.quickRequestCount = reqCount
				c.app.world.quickStageLabel = stageLabel
				msg := fmt.Sprintf("正在%s（%d/%d）…", stageLabel, reqCount, distill.MaxQuickRequests)
				c.app.world.setWorldRefresh(msg)
				c.app.tasks.Progress(taskrun.KindDistillation, run, stage, 4, stageLabel, msg)
			})
		})
		c.app.runOnUI(func() {
			if c.app.session != s || !worldTask.Current(run) {
				return
			}
			worldTask.Finish(run)
			c.app.world.setWorldTaskState("", "", "")
			c.app.world.quickRequestCount = res.Checkpoint.RequestCount
			c.app.world.quickStageLabel = quickStageName(res.Checkpoint.Stage)
			if ctx.Err() == context.Canceled {
				c.app.tasks.Cancel(taskrun.KindDistillation, run)
				c.app.Toast("已停止" + label + "，断点已保存")
				c.app.world.invalidateWorld()
				return
			}
			if runErr != nil {
				c.app.tasks.Fail(taskrun.KindDistillation, run, runErr.Error())
				c.app.Toast(label + "失败：" + runErr.Error())
				c.app.world.invalidateWorld()
				return
			}
			s.Payload.World.EvidenceFacts = models.CloneWorldEvidenceFacts(res.Facts)
			_ = cpStore.DeleteQuickDistillCheckpoint(taskID)
			s.SaveNow(c.app)
			msg := fmt.Sprintf("%s完成：已核验 %d，未通过 %d", label, res.Report.VerifiedCount, res.Report.UnverifiedCount)
			c.app.tasks.Complete(taskrun.KindDistillation, run, msg)
			c.app.Toast(msg)
			c.app.world.invalidateWorld()
		})
	}()
}

func (c *pcCoreController) verifyWorldEvidence(s *Session) {
	if s == nil || len(s.Payload.World.EvidenceFacts) == 0 {
		return
	}
	bodySnapshot := s.Body.Snapshot()
	var window *workspace.BodyWindow
	if s.BodyWindow != nil {
		copied := s.BodyWindow.Clone()
		window = &copied
	}
	manuscript, err := workspace.SnapshotManuscript(c.app.ws, s.Project.ID, bodySnapshot.String(), window)
	if err != nil {
		c.app.Toast("正文读取失败：" + err.Error())
		return
	}
	report := runtime.VerifyWorldEvidence(manuscript, s.Payload.World.EvidenceFacts, s.Project.Revision)
	s.Payload.World.EvidenceFacts = report.Facts
	s.scheduleSave(c.app)
	c.app.Toast(fmt.Sprintf("核验完成：已核验 %d，证据未通过 %d", report.VerifiedCount, report.UnverifiedCount))
	c.app.world.invalidateWorld()
}
