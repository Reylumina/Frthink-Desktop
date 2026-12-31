package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"frthink/internal/app/settingsview"
	"frthink/internal/app/worldview"
	"frthink/internal/core/diagnostics"
	"frthink/internal/core/distill"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/core/workflow"
	"frthink/internal/engine/runtime"
	"frthink/internal/engine/workspace"
)

func (c *pcCoreController) ensureRemoteLoaded() {
	if c.remoteLoaded || c.app == nil || c.app.ws == nil {
		return
	}
	c.remoteLoaded = true
	cfg, err := c.app.ws.LoadRemoteCoreConfig()
	if err != nil {
		c.remoteErr = err.Error()
		return
	}
	c.remoteURL = cfg.BaseURL
	c.remoteToken = cfg.Token
	c.remoteEnabled = cfg.Enabled
	c.remoteMode = cfg.EffectiveMode()
	c.remoteLANProfiles = cfg.LANProfiles
	c.remoteActiveLANID = cfg.ActiveLANProfileID
	c.remoteTailscale = cfg.TailscaleBaseURL
	c.remoteRelay = cfg.RemoteBaseURL
	c.remoteLauncher = cfg.LauncherURL
	c.app.ai.SetRemoteCore(cfg.EffectiveBaseURL(), cfg.Token, cfg.Enabled)
}

func (c *pcCoreController) remoteConfig() workspace.RemoteCoreConfig {
	c.ensureRemoteLoaded()
	cfg := workspace.RemoteCoreConfig{
		BaseURL:            c.remoteURL,
		Token:              c.remoteToken,
		Mode:               c.remoteMode,
		LANProfiles:        slices.Clone(c.remoteLANProfiles),
		ActiveLANProfileID: c.remoteActiveLANID,
		TailscaleBaseURL:   c.remoteTailscale,
		RemoteBaseURL:      c.remoteRelay,
		LauncherURL:        c.remoteLauncher,
	}.Normalized()
	cfg.Enabled = c.remoteEnabled || cfg.EffectiveBaseURL() != ""
	return cfg
}

func (c *pcCoreController) saveRemoteConfig() {
	cfg := c.remoteConfig()
	c.remoteURL = cfg.BaseURL
	c.remoteToken = cfg.Token
	c.remoteEnabled = cfg.Enabled
	c.remoteMode = cfg.EffectiveMode()
	c.remoteLANProfiles = cfg.LANProfiles
	c.remoteActiveLANID = cfg.ActiveLANProfileID
	c.remoteTailscale = cfg.TailscaleBaseURL
	c.remoteRelay = cfg.RemoteBaseURL
	c.remoteLauncher = cfg.LauncherURL
	if c.app.ws == nil {
		return
	}
	if err := c.app.ws.SaveRemoteCoreConfig(cfg); err != nil {
		c.remoteErr = "保存失败：" + err.Error()
		c.bumpRev()
		return
	}
	c.remoteErr = ""
	c.app.ai.SetRemoteCore(cfg.EffectiveBaseURL(), cfg.Token, cfg.Enabled)
	c.app.Toast("已保存远端 PC Core 连接")
	c.bumpRev()
}

func (c *pcCoreController) setRemoteMode(mode string) {
	c.ensureRemoteLoaded()
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "tailscale":
		c.remoteMode = "tailscale"
	case "remote":
		c.remoteMode = "remote"
	default:
		c.remoteMode = "lan"
	}
	c.bumpRev()
}

func (c *pcCoreController) addRemoteLANProfile() {
	c.ensureRemoteLoaded()
	url := strings.TrimRight(strings.TrimSpace(c.remoteURL), "/")
	if url == "" {
		c.remoteErr = "请先填写局域网地址后再添加"
		c.bumpRev()
		return
	}
	id := models.NewID()
	name := fmt.Sprintf("局域网 %d", len(c.remoteLANProfiles)+1)
	c.remoteLANProfiles = append(c.remoteLANProfiles, workspace.RemoteCoreProfile{
		ID:          id,
		Name:        name,
		BaseURL:     url,
		LauncherURL: strings.TrimRight(strings.TrimSpace(c.remoteLauncher), "/"),
	})
	c.remoteActiveLANID = id
	c.remoteErr = ""
	c.saveRemoteConfig()
}

func (c *pcCoreController) selectRemoteLANProfile(id string) {
	c.ensureRemoteLoaded()
	for _, p := range c.remoteLANProfiles {
		if p.ID == id {
			c.remoteActiveLANID = p.ID
			c.remoteURL = p.BaseURL
			if p.LauncherURL != "" {
				c.remoteLauncher = p.LauncherURL
			}
			c.remoteMode = "lan"
			c.saveRemoteConfig()
			return
		}
	}
}

func (c *pcCoreController) deleteRemoteLANProfile(id string) {
	c.ensureRemoteLoaded()
	c.remoteLANProfiles = slices.DeleteFunc(c.remoteLANProfiles, func(p workspace.RemoteCoreProfile) bool {
		return p.ID == id
	})
	if c.remoteActiveLANID == id {
		c.remoteActiveLANID = ""
		if len(c.remoteLANProfiles) > 0 {
			c.remoteActiveLANID = c.remoteLANProfiles[0].ID
			c.remoteURL = c.remoteLANProfiles[0].BaseURL
		}
	}
	c.saveRemoteConfig()
}

func (c *pcCoreController) remoteLANProfileItems() []settingsview.RemoteLANProfileItem {
	if len(c.remoteLANProfiles) == 0 {
		return nil
	}
	out := make([]settingsview.RemoteLANProfileItem, len(c.remoteLANProfiles))
	for i, p := range c.remoteLANProfiles {
		out[i] = settingsview.RemoteLANProfileItem{
			ID:          p.ID,
			Name:        p.Name,
			BaseURL:     p.BaseURL,
			LauncherURL: p.LauncherURL,
			Active:      p.ID == c.remoteActiveLANID,
		}
	}
	return out
}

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
		WorldModel:            state.settings.ResolveModel(models.ModelRoleWorld),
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
	preset := worldview.HeavyPresetByKey(c.app.world.heavyDistillState().presetKey)
	globalPersona := strings.TrimSpace(c.app.settings.WorldBuildInstruction)
	if preset.Persona != "" {
		if globalPersona != "" {
			globalPersona += "\n\n" + preset.Persona
		} else {
			globalPersona = preset.Persona
		}
	}
	baseline := &models.DistillationBaseline{
		SourceID:           s.Project.ID,
		BaselineRevision:   s.Project.Revision,
		Characters:         models.CloneCharacterCards(world.Characters),
		PlotEvents:         models.CloneEventCards(world.Events),
		ImitationTemplate:  world.StyleTemplate,
		MaxCharacters:      c.app.world.heavyDistillState().maxCharacters,
		GlobalPersona:      globalPersona,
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

	c.app.world.setWorldTaskState("正在执行"+label+"…", taskrun.KindDistillation, label)

	type heavyDistillResult struct {
		sourceHash     string
		patch          models.VerifiedPatch
		usedRemoteCore bool
		remoteCfg      workspace.RemoteCoreConfig
		earlyMsg       string
		earlyFail      bool
	}
	remoteCfg := c.remoteConfig()
	useRemote := backend == string(distillBackendPCCore) && remoteCfg.Enabled && remoteCfg.EffectiveBaseURL() != ""
	localRunning, _ := c.pcCore.Status()
	if useRemote && localRunning {
		// Prefer remote PC Core when explicitly enabled, keeping local fallback available.
		useRemote = true
	}
	distillModel := c.app.settings.ResolveModel(models.ModelRoleWorld)
	runSlotTask(c.app, worldTask, taskrun.KindDistillation, label, 0, func(ctx context.Context, run uint64) (heavyDistillResult, error) {
		manuscript, err := workspace.SnapshotManuscript(ws, projectID, bodySnapshot.String(), window)
		if err != nil {
			return heavyDistillResult{earlyMsg: "正文读取失败：" + err.Error(), earlyFail: true}, err
		}
		if strings.TrimSpace(manuscript) == "" {
			return heavyDistillResult{earlyMsg: "当前正文为空，无法执行重型蒸馏。"}, nil
		}
		if ctx.Err() != nil {
			return heavyDistillResult{earlyMsg: "已停止" + label}, ctx.Err()
		}
		sourceHash := workflow.SHA256Hex(manuscript)
		baseline.SourceSHA256 = sourceHash
		resuming := hasCheckpoint && checkpoint.SourceHash == sourceHash && checkpoint.Stage < 3 && (checkpoint.Index > 0 || checkpoint.Start > 0)
		baseOffset := 0
		baseIndex := 0
		if resuming {
			baseline.Cursor.ProcessedUTF16 = checkpoint.Start
			baseOffset = checkpoint.Start
			baseIndex = checkpoint.Index
		}
		accWorld := models.WorldBook{
			Characters:    models.CloneCharacterCards(checkpoint.Characters),
			Events:        models.CloneEventCards(checkpoint.Events),
			StyleTemplate: checkpoint.Style,
		}
		if !resuming {
			accWorld = models.WorldBook{}
		}
		chunkCtx := workflow.WithOnChunkDone(ctx, func(chunkIdx int, chunkEndUTF16 int, parsed models.WorldRefreshPayload) {
			if !resuming {
				// First chunk of a fresh run starts clean.
				if chunkIdx == 0 && baseIndex == 0 {
					accWorld = models.WorldBook{}
				}
			}
			models.MergeWorldRefresh(&accWorld, parsed)
			nextStart := max(baseOffset, chunkEndUTF16)
			nextIndex := baseIndex + chunkIdx + 1
			savedChars := models.CloneCharacterCards(accWorld.Characters)
			savedEvents := models.CloneEventCards(accWorld.Events)
			savedStyle := accWorld.StyleNotes
			c.app.Update(func() {
				if c.app.session != s || !worldTask.Current(run) {
					return
				}
				s.Payload.OnlineDistillationCheckpoint = &models.OnlineDistillationCheckpoint{
					SourceHash: sourceHash,
					Start:      nextStart,
					Stage:      1,
					Index:      nextIndex,
					Characters: savedChars,
					Style:      savedStyle,
					Events:     savedEvents,
				}
				s.scheduleSave(c.app)
			})
		})
		onProgress := func(done, total int, stage string) {
			c.app.Update(func() {
				if c.app.session != s || !worldTask.Current(run) {
					return
				}
				msg := fmt.Sprintf("正在%s %d/%d（%s）…", label, done, total, stage)
				c.app.world.setWorldRefresh(msg)
				c.app.tasks.Progress(taskrun.KindDistillation, run, done, total, stage, msg)
			})
		}
		onFallback := func(msg string) {
			c.app.Update(func() {
				c.app.Toast(msg)
			})
		}
		if useRemote {
			patch, err := c.app.ai.RunRemoteDistillation(chunkCtx, remoteCfg, projectID, manuscript, distillModel, baseline, onProgress)
			if err == nil || chunkCtx.Err() != nil {
				return heavyDistillResult{sourceHash: sourceHash, patch: patch, usedRemoteCore: true, remoteCfg: remoteCfg}, err
			}
			onFallback("远端 PC Core 蒸馏失败，已回退本地/在线模式：" + err.Error())
		}
		patch, err := c.pcCore.RunDistillation(
			chunkCtx,
			backend,
			deviceToken,
			manuscript,
			baseline,
			onProgress,
			onFallback,
		)
		return heavyDistillResult{sourceHash: sourceHash, patch: patch}, err
	}, func(res slotTaskResult[heavyDistillResult]) {
		if c.app.session != s || !res.Current {
			return
		}
		if res.Value.earlyMsg != "" {
			c.app.world.setWorldTaskState("", "", "")
			switch {
			case res.Canceled:
				c.app.tasks.Cancel(taskrun.KindDistillation, res.Run)
			case res.Value.earlyFail:
				c.app.tasks.Fail(taskrun.KindDistillation, res.Run, res.Value.earlyMsg)
			default:
				c.app.tasks.Complete(taskrun.KindDistillation, res.Run, res.Value.earlyMsg)
			}
			c.app.Toast(res.Value.earlyMsg)
			return
		}
		c.finishHeavyDistillation(s, res.Run, label, res.Value.sourceHash, res.Value.patch, res.Value.usedRemoteCore, res.Value.remoteCfg, res.Canceled, res.Err)
	})
}

func (c *pcCoreController) finishHeavyDistillation(
	s *Session,
	run uint64,
	label string,
	sourceHash string,
	patch models.VerifiedPatch,
	usedRemoteCore bool,
	remoteCfg workspace.RemoteCoreConfig,
	canceled bool,
	err error,
) {
	c.app.world.setWorldTaskState("", "", "")

	if canceled {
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
	if len(patch.Characters) == 0 && len(patch.PlotEvents) == 0 && patch.Imitation == nil {
		updateCheckpoint()
		s.SaveNow(c.app)
		c.app.tasks.Complete(taskrun.KindDistillation, run, label+"已完成，正文无新增变更")
		c.app.Toast(label + "已完成，正文无新增变更")
		return
	}
	c.app.tasks.Complete(taskrun.KindDistillation, run, label+"已完成，待审核合入")
	c.app.world.openHeavyReview(s, label, sourceHash, patch, usedRemoteCore, remoteCfg)
	c.app.Toast(label + "已完成，待审核合入")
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

	c.app.world.setWorldTaskState("正在执行"+label+"…", taskrun.KindDistillation, label)

	runSlotTask(c.app, worldTask, taskrun.KindDistillation, label, 0, func(ctx context.Context, run uint64) (distill.QuickResult, error) {
		manuscript, err := workspace.SnapshotManuscript(ws, projectID, bodySnapshot.String(), window)
		if err == nil && strings.TrimSpace(manuscript) == "" {
			err = errors.New("当前正文为空，无法执行快速蒸馏")
		}
		if err != nil {
			return distill.QuickResult{}, err
		}
		return c.app.ai.RunQuickDistill(ctx, settingsCopy, providerCopy, apiKey, runtime.QuickDistillInput{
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
	}, func(outcome slotTaskResult[distill.QuickResult]) {
		if c.app.session != s || !outcome.Current {
			return
		}
		c.app.world.setWorldTaskState("", "", "")
		res := outcome.Value
		c.app.world.quickRequestCount = res.Checkpoint.RequestCount
		c.app.world.quickStageLabel = quickStageName(res.Checkpoint.Stage)
		if outcome.Canceled {
			c.app.tasks.Cancel(taskrun.KindDistillation, outcome.Run)
			c.app.Toast("已停止" + label + "，断点已保存")
			c.app.world.invalidateWorld()
			return
		}
		if outcome.Err != nil {
			c.app.tasks.Fail(taskrun.KindDistillation, outcome.Run, outcome.Err.Error())
			c.app.Toast(label + "失败：" + outcome.Err.Error())
			c.app.world.invalidateWorld()
			return
		}
		s.Payload.World.EvidenceFacts = models.CloneWorldEvidenceFacts(res.Facts)
		c.app.world.quickDraft = res.Checkpoint.Draft
		_ = cpStore.DeleteQuickDistill(taskID)
		s.SaveNow(c.app)
		msg := fmt.Sprintf("%s完成：已核验 %d，未通过 %d", label, res.Report.VerifiedCount, res.Report.UnverifiedCount)
		c.app.tasks.Complete(taskrun.KindDistillation, outcome.Run, msg)
		c.app.Toast(msg)
		c.app.world.invalidateWorld()
	})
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
