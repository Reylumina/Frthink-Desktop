package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"frthink/internal/core/diagnostics"
	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/pccore"
	"frthink/internal/core/taskrun"
	"frthink/internal/core/workflow"
)

func newPCCoreController(a *App) *pcCoreController {
	diagPath := ""
	if a.store != nil && a.store.Root != "" {
		diagPath = filepath.Join(a.store.Root, "task-diagnostics.json")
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
		NewClient: func(provider models.ProviderSetting, apiKey string) llm.Client {
			return c.app.newProviderClient(&provider, apiKey)
		},
	}, nil
}

func (c *pcCoreController) coreDistillFunc() pccore.DistillChunkFunc {
	return workflow.NewDistillFunc(c.loadCoreDistillConfig, c.recordDiagnostic)
}

// distillRunner selects the configured backend. When pc_core
// is selected but its server is not listening, the online in-process path is
// used, so a stopped server never blocks a distillation.
func (c *pcCoreController) distillRunner() pccore.DistillChunkFunc {
	online := c.coreDistillFunc()
	settings := &c.app.settings
	if configuredDistillBackend(*settings) != distillBackendPCCore {
		return online
	}
	running, addr := false, ""
	if c.pcCore != nil {
		running, addr = c.pcCore.Status()
	}
	if !running || strings.TrimSpace(addr) == "" {
		c.app.Toast("本地 PC Core 未运行，已回退在线蒸馏")
		return online
	}
	client := pccore.NewDistillClient(addr, settings.CoreDeviceToken)
	return func(ctx context.Context, sourceText string, baseline *models.DistillationBaseline, onProgress func(done, total int, stage string)) (models.VerifiedPatch, error) {
		patch, err := client.Run(ctx, sourceText, baseline, onProgress)
		if err == nil || ctx.Err() != nil || errors.Is(err, pccore.ErrJobCancelled) {
			return patch, err
		}
		c.app.Update(func() {
			c.app.Toast("PC Core 蒸馏失败，已回退在线蒸馏：" + err.Error())
		})
		return online(ctx, sourceText, baseline, onProgress)
	}
}

func (c *pcCoreController) startHeavyDistillation(s *Session) {
	worldTask := c.app.world.worldTaskSlot()
	if s == nil || worldTask.Active() {
		return
	}
	const label = "重型蒸馏"
	world := s.Payload.World
	baseline := &models.DistillationBaseline{
		SourceID:          s.Project.ID,
		BaselineRevision:  s.Project.Revision,
		Characters:        models.CloneCharacterCards(world.Characters),
		PlotEvents:        models.CloneEventCards(world.Events),
		ImitationTemplate: world.StyleTemplate,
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
	var window *BodyWindow
	if s.BodyWindow != nil {
		copied := *s.BodyWindow
		window = &copied
	}
	st := c.app.store
	projectID := s.Project.ID

	ctx, run, stop := worldTask.Start(c.app.lifecycleContext())
	c.app.world.setWorldTaskState("正在执行"+label+"…", taskrun.KindDistillation, label)
	c.app.tasks.Start(taskrun.KindDistillation, run, label)

	runner := c.distillRunner()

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
		manuscript, err := snapshotManuscript(st, projectID, bodySnapshot, window)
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
		patch, err := runner(ctx, manuscript, baseline, func(done, total int, stage string) {
			c.app.Update(func() {
				if c.app.session != s || !worldTask.Current(run) {
					return
				}
				msg := fmt.Sprintf("正在%s %d/%d（%s）…", label, done, total, stage)
				c.app.world.setWorldRefresh(msg)
				c.app.tasks.Progress(taskrun.KindDistillation, run, done, total, stage, msg)
			})
		})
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
			ac, ae := pccore.ApplyVerifiedPatch(&s.Payload.World, patch, true)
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
		c.app.requestAgentApproval(agentApprovalWorld, summary, func() {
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
