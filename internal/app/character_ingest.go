package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/distill"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/core/workflow"
	"frthink/internal/kit"
)

// stopCharacterIngest cancels the in-flight extraction and invalidates its
// callback so a late reply cannot land after the stop.
func (c *worldController) stopCharacterIngest() {
	c.ingestTask.Stop()
	c.setIngestActive(false)
	c.app.tasks.Cancel(taskrun.KindCharacterIngest, 0)
	c.app.Toast("已停止人物卡入库")
}

// characterIngestRow shows the in-flight extraction above the composer.
func (c *worldController) characterIngestRow() {
	ui.Show(func() bool {
		return c.ingestActiveSig.Get()
	}, func() {
		ctx := ui.Current()
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
			ui.Icon(iconSpark).Style(
				style.Width(12),
				style.Height(12),
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.Accent })),
			)
			ui.Text("人物卡入库中…").Style(
				style.FontSize(TypeCaptionSize),
				style.Grow(1),
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			)
			kit.TextAction("停止").OnClick(func() {
				c.stopCharacterIngest()
			})
		})
	})
}

// ingestCharacterCard asks the active provider to turn one writer reply into
// a character card through the create_character_card tool.
func (c *worldController) ingestCharacterCard(s *Session, message models.ChatMessage) {
	if s == nil || c.ingestTask.Active() {
		return
	}
	content := strings.TrimSpace(message.Content())
	if content == "" {
		c.app.Toast("这条回复没有可提取的正文")
		return
	}
	provider := c.app.settings.ActiveProvider()
	if provider == nil {
		c.app.Toast("先在设置里添加 AI 服务商")
		return
	}
	key := c.app.providerCtrl.providerAPIKey(provider)
	if key == "" && !workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay()) {
		c.app.Toast("先在设置里填写 " + provider.DisplayTitle() + " 的 API Key")
		return
	}

	c.setIngestActive(true)
	providerCopy := provider.Clone()
	settingsCopy := c.app.settings.Clone()
	c.app.Toast("人物卡入库中…")

	runSlotTask(c.app, &c.ingestTask, taskrun.KindCharacterIngest, "人物卡入库", 0, func(ctx context.Context, _ uint64) (models.CharacterCard, error) {
		return c.app.providerRuntime().ExtractCharacterCard(ctx, settingsCopy, providerCopy, key, content)
	}, func(res slotTaskResult[models.CharacterCard]) {
		c.finishCharacterIngest(s, res)
	})
}

func (c *worldController) finishCharacterIngest(s *Session, res slotTaskResult[models.CharacterCard]) {
	if res.Current {
		c.setIngestActive(false)
	}
	if c.app.session != s || !res.Current {
		return
	}
	if res.Canceled {
		c.app.tasks.Cancel(taskrun.KindCharacterIngest, res.Run)
		return
	}
	if res.Err != nil {
		c.app.tasks.Fail(taskrun.KindCharacterIngest, res.Run, res.Err.Error())
		c.app.Error("人物卡提取失败：" + res.Err.Error())
		return
	}
	card := res.Value
	c.app.tasks.Complete(taskrun.KindCharacterIngest, res.Run, "已提取人物卡："+card.Name)
	summary := fmt.Sprintf("将从回复提取的人物卡「%s」写入世界书，是否批准？", card.Name)
	c.app.settingsCtrl.requestAgentApproval(agentApprovalWorld, summary, func() {
		c.applyCharacterCard(s, card)
	})
}

func (c *worldController) applyCharacterCard(s *Session, card models.CharacterCard) {
	if c.app.session != s {
		return
	}
	card, updated := workflow.MergeCharacterCard(&s.Payload.World, card)
	s.SaveNow(c.app)
	c.invalidateWorld()
	if updated {
		c.app.Toast("已更新人物卡：" + card.Name)
		return
	}
	c.app.Toast("已提取人物卡：" + card.Name)
}

type worldRefreshRun struct {
	session    *Session
	run        uint64
	baseline   models.WorldRefreshBaseline
	nextWorld  models.WorldBook
	result     workflow.WorldRefreshResult
	chunkCount int
	started    time.Time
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
		c.completeWorldRefresh(worldRefreshRun{
			session:    s,
			run:        run,
			baseline:   baseline,
			nextWorld:  nextWorld,
			result:     result,
			chunkCount: chunkCount,
			started:    started,
		})
	})
}

func (c *worldController) completeWorldRefresh(refresh worldRefreshRun) {
	a := c.app
	if a.session != refresh.session || !c.worldTask.Current(refresh.run) {
		return
	}
	if refresh.result.Processed > 0 {
		c.requestWorldRefreshApply(refresh)
	}
	if !c.finishWorldTask(refresh.run) {
		return
	}
	if refresh.result.Canceled {
		a.tasks.Cancel(taskrun.KindWorldRefresh, refresh.run)
		a.Toast("已停止刷新")
		return
	}
	if refresh.result.Failure != nil {
		c.failWorldRefresh(refresh)
		return
	}
	c.completeWorldRefreshSuccess(refresh)
}

func (c *worldController) requestWorldRefreshApply(refresh worldRefreshRun) {
	summary := fmt.Sprintf("将从正文提取的设定写入世界书（新增 %d 项、更新 %d 项），是否批准？", refresh.result.Added, refresh.result.Updated)
	c.app.settingsCtrl.requestAgentApproval(agentApprovalWorld, summary, func() {
		if c.app.session != refresh.session {
			return
		}
		refresh.session.Payload.PushWorldVersion("世界刷新前")
		models.MergeWorldRefreshSnapshot(&refresh.session.Payload.World, refresh.nextWorld, refresh.baseline)
		refresh.session.SaveNow(c.app)
	})
}

func (c *worldController) failWorldRefresh(refresh worldRefreshRun) {
	a := c.app
	a.tasks.Fail(taskrun.KindWorldRefresh, refresh.run, refresh.result.Failure.Error())
	a.recordDiagnostic(models.DiagnosticEvent{
		Operation: "world_refresh",
		Stage:     "extract",
		Result:    "error",
		Failure:   refresh.result.Failure.Error(),
		Completed: refresh.result.Processed,
		Total:     refresh.chunkCount,
		ElapsedMs: time.Since(refresh.started).Milliseconds(),
	})
	a.Toast(refresh.result.Failure.Error())
}

func (c *worldController) completeWorldRefreshSuccess(refresh worldRefreshRun) {
	a := c.app
	if refresh.result.Processed == 0 {
		a.tasks.Complete(taskrun.KindWorldRefresh, refresh.run, "当前正文已完成世界刷新。")
		a.Toast("当前正文已完成世界刷新。")
		return
	}
	summaryText := workflow.WorldRefreshSummary(refresh.result.Added, refresh.result.Updated)
	a.tasks.Complete(taskrun.KindWorldRefresh, refresh.run, summaryText)
	a.recordDiagnostic(models.DiagnosticEvent{
		Operation: "world_refresh",
		Stage:     "complete",
		Result:    "ok",
		Completed: refresh.result.Processed,
		Total:     refresh.chunkCount,
		ElapsedMs: time.Since(refresh.started).Milliseconds(),
	})
	a.Toast(summaryText)
}

func (c *pcCoreController) reportQuickDistillProgress(progress quickDistillProgress, cp *distill.QuickCheckpoint) {
	stageLabel := quickStageName(cp.Stage)
	reqCount := cp.RequestCount
	stage := cp.Stage
	c.app.Update(func() {
		if c.app.session != progress.session || !progress.worldTask.Current(progress.run) {
			return
		}
		c.app.world.quickRequestCount = reqCount
		c.app.world.quickStageLabel = stageLabel
		msg := fmt.Sprintf("正在%s（%d/%d）…", stageLabel, reqCount, distill.MaxQuickRequests)
		c.app.world.setWorldRefresh(msg)
		c.app.tasks.Progress(taskrun.KindDistillation, progress.run, stage, 4, stageLabel, msg)
	})
}

func (c *pcCoreController) finishQuickDistillation(target quickDistillFinish, outcome slotTaskResult[distill.QuickResult]) {
	s := target.session
	if c.app.session != s || !outcome.Current {
		return
	}
	c.app.world.setWorldTaskState("", "", "")
	res := outcome.Value
	c.app.world.quickRequestCount = res.Checkpoint.RequestCount
	c.app.world.quickStageLabel = quickStageName(res.Checkpoint.Stage)
	if outcome.Canceled {
		c.app.tasks.Cancel(taskrun.KindDistillation, outcome.Run)
		c.app.Toast("已停止" + target.label + "，断点已保存")
		c.app.world.invalidateWorld()
		return
	}
	if outcome.Err != nil {
		c.app.tasks.Fail(taskrun.KindDistillation, outcome.Run, outcome.Err.Error())
		c.app.Toast(target.label + "失败：" + outcome.Err.Error())
		c.app.world.invalidateWorld()
		return
	}
	s.Payload.World.EvidenceFacts = models.CloneWorldEvidenceFacts(res.Facts)
	c.app.world.quickDraft = res.Checkpoint.Draft
	_ = target.cpStore.DeleteQuickDistill(target.taskID)
	s.SaveNow(c.app)
	msg := fmt.Sprintf("%s完成：已核验 %d，未通过 %d", target.label, res.Report.VerifiedCount, res.Report.UnverifiedCount)
	c.app.tasks.Complete(taskrun.KindDistillation, outcome.Run, msg)
	c.app.Toast(msg)
	c.app.world.invalidateWorld()
}
