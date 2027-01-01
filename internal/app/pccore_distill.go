package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui/richtext"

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
	c.app.providerRuntime().SetRemoteCore(cfg.EffectiveBaseURL(), cfg.Token, cfg.Enabled)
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

func (c *pcCoreController) SaveRemote() {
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
	c.app.providerRuntime().SetRemoteCore(cfg.EffectiveBaseURL(), cfg.Token, cfg.Enabled)
	c.app.Toast("已保存远端 PC Core 连接")
	c.bumpRev()
}

func (c *pcCoreController) ChangeRemoteMode(mode string) {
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

func (c *pcCoreController) AddRemoteLAN() {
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
	c.SaveRemote()
}

func (c *pcCoreController) SelectRemoteLAN(id string) {
	c.ensureRemoteLoaded()
	for _, p := range c.remoteLANProfiles {
		if p.ID == id {
			c.remoteActiveLANID = p.ID
			c.remoteURL = p.BaseURL
			if p.LauncherURL != "" {
				c.remoteLauncher = p.LauncherURL
			}
			c.remoteMode = "lan"
			c.SaveRemote()
			return
		}
	}
}

func (c *pcCoreController) DeleteRemoteLAN(id string) {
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
	c.SaveRemote()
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

func newPCCoreController(a *pcCorePort) *pcCoreController {
	diagPath := ""
	if root := a.ws.Root(); root != "" {
		diagPath = filepath.Join(root, "task-diagnostics.json")
	}
	a.diagnostics = diagnostics.NewRecorder(diagPath)
	ctrl := &pcCoreController{
		app:               a,
		remotePollCancels: map[string]context.CancelFunc{},
	}
	ctrl.initServer()
	return ctrl
}

func (c *pcCoreController) ChangeDistillBackend(label string) {
	backendValues := [...]distillBackend{distillBackendOnline, distillBackendPCCore}
	backendLabels := []string{"在线蒸馏（当前模型）", "本地 PC Core 服务"}
	next := backendValues[max(slices.Index(backendLabels, label), 0)]
	settings := &c.app.settings
	if string(next) == settings.HeavyDistillationBackend {
		return
	}
	settings.HeavyDistillationBackend = string(next)
	c.app.scheduleSettingsSave()
	c.bumpRev()
}

func (c *pcCoreController) SetServerEnabled(enabled bool) {
	c.app.settings.CoreServerEnabled = enabled
	c.syncServer()
	c.app.scheduleSettingsSave()
	c.bumpRev()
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
		NewClient:             c.app.providerRuntime().NewClient,
	}, nil
}

const heavyDistillLabel = "重型蒸馏"

type heavyDistillResult struct {
	sourceHash     string
	patch          models.VerifiedPatch
	usedRemoteCore bool
	remoteCfg      workspace.RemoteCoreConfig
	earlyMsg       string
	earlyFail      bool
}

type heavyDistillationJob struct {
	controller    *pcCoreController
	session       *Session
	worldTask     *taskrun.Slot
	baseline      *models.DistillationBaseline
	checkpoint    models.OnlineDistillationCheckpoint
	hasCheckpoint bool
	bodySnapshot  string
	window        *workspace.BodyWindow
	projectID     string
	backend       string
	deviceToken   string
	remoteCfg     workspace.RemoteCoreConfig
	useRemote     bool
	distillModel  string
}

type heavyDistillationAttempt struct {
	job        *heavyDistillationJob
	run        uint64
	sourceHash string
	resuming   bool
	baseOffset int
	baseIndex  int
	world      models.WorldBook
	manuscript string
}

func (c *pcCoreController) startHeavyDistillation(s *Session) {
	worldTask := c.app.world.worldTaskSlot()
	if s == nil || worldTask.Active() {
		return
	}
	job := c.newHeavyDistillationJob(s, worldTask)
	c.app.world.setWorldTaskState("正在执行"+heavyDistillLabel+"…", taskrun.KindDistillation, heavyDistillLabel)
	runSlotTask(c.app, worldTask, taskrun.KindDistillation, heavyDistillLabel, 0, job.run, job.finish)
}

func (c *pcCoreController) newHeavyDistillationJob(s *Session, worldTask *taskrun.Slot) *heavyDistillationJob {
	baseline, checkpoint, hasCheckpoint := c.heavyDistillationInputs(s)
	remoteCfg := c.remoteConfig()
	backend := string(configuredDistillBackend(c.app.settings))
	return &heavyDistillationJob{
		controller:    c,
		session:       s,
		worldTask:     worldTask,
		baseline:      baseline,
		checkpoint:    checkpoint,
		hasCheckpoint: hasCheckpoint,
		bodySnapshot:  s.Body.Snapshot().String(),
		window:        cloneHeavyBodyWindow(s.BodyWindow),
		projectID:     s.Project.ID,
		backend:       backend,
		deviceToken:   c.app.settings.CoreDeviceToken,
		remoteCfg:     remoteCfg,
		useRemote:     backend == string(distillBackendPCCore) && remoteCfg.Enabled && remoteCfg.EffectiveBaseURL() != "",
		distillModel:  c.app.settings.ResolveModel(models.ModelRoleWorld),
	}
}

func (c *pcCoreController) heavyDistillationInputs(
	s *Session,
) (*models.DistillationBaseline, models.OnlineDistillationCheckpoint, bool) {
	world := s.Payload.World
	preset := worldview.HeavyPresetByKey(c.app.world.heavyDistillState().presetKey)
	baseline := &models.DistillationBaseline{
		SourceID:           s.Project.ID,
		BaselineRevision:   s.Project.Revision,
		Characters:         models.CloneCharacterCards(world.Characters),
		PlotEvents:         models.CloneEventCards(world.Events),
		ImitationTemplate:  world.StyleTemplate,
		MaxCharacters:      c.app.world.heavyDistillState().maxCharacters,
		GlobalPersona:      heavyGlobalPersona(c.app.settings.WorldBuildInstruction, preset.Persona),
		DistillInstruction: world.DistillInstruction,
	}
	checkpoint, ok := cloneHeavyCheckpoint(s.Payload.OnlineDistillationCheckpoint)
	return baseline, checkpoint, ok
}

func heavyGlobalPersona(global, preset string) string {
	global = strings.TrimSpace(global)
	if preset == "" {
		return global
	}
	if global == "" {
		return preset
	}
	return global + "\n\n" + preset
}

func cloneHeavyCheckpoint(saved *models.OnlineDistillationCheckpoint) (models.OnlineDistillationCheckpoint, bool) {
	if saved == nil {
		return models.OnlineDistillationCheckpoint{}, false
	}
	checkpoint := *saved
	checkpoint.Characters = models.CloneCharacterCards(saved.Characters)
	checkpoint.Events = models.CloneEventCards(saved.Events)
	return checkpoint, true
}

func cloneHeavyBodyWindow(window *workspace.BodyWindow) *workspace.BodyWindow {
	if window == nil {
		return nil
	}
	copied := window.Clone()
	return &copied
}

func (j *heavyDistillationJob) run(ctx context.Context, run uint64) (heavyDistillResult, error) {
	manuscript, err := workspace.SnapshotManuscript(
		j.controller.app.ws, j.projectID, j.bodySnapshot, j.window,
	)
	if err != nil {
		return heavyDistillResult{earlyMsg: "正文读取失败：" + err.Error(), earlyFail: true}, err
	}
	if strings.TrimSpace(manuscript) == "" {
		return heavyDistillResult{earlyMsg: "当前正文为空，无法执行重型蒸馏。"}, nil
	}
	if ctx.Err() != nil {
		return heavyDistillResult{earlyMsg: "已停止" + heavyDistillLabel}, ctx.Err()
	}
	sourceHash := models.SHA256Hex(manuscript)
	j.baseline.SourceSHA256 = sourceHash
	attempt := j.newAttempt(run, sourceHash, manuscript)
	chunkCtx := workflow.WithOnChunkDone(ctx, attempt.onChunk)
	patch, usedRemote, err := attempt.execute(chunkCtx)
	return heavyDistillResult{
		sourceHash:     sourceHash,
		patch:          patch,
		usedRemoteCore: usedRemote,
		remoteCfg:      j.remoteCfg,
	}, err
}

func (j *heavyDistillationJob) newAttempt(
	run uint64,
	sourceHash string,
	manuscript string,
) *heavyDistillationAttempt {
	attempt := &heavyDistillationAttempt{
		job:        j,
		run:        run,
		sourceHash: sourceHash,
		manuscript: manuscript,
		resuming:   canResumeHeavyDistillation(j.hasCheckpoint, j.checkpoint, sourceHash),
	}
	if attempt.resuming {
		j.baseline.Cursor.ProcessedUTF16 = j.checkpoint.Start
		attempt.baseOffset = j.checkpoint.Start
		attempt.baseIndex = j.checkpoint.Index
		attempt.world = models.WorldBook{
			Characters:    models.CloneCharacterCards(j.checkpoint.Characters),
			Events:        models.CloneEventCards(j.checkpoint.Events),
			StyleTemplate: j.checkpoint.Style,
		}
	}
	return attempt
}

func canResumeHeavyDistillation(
	hasCheckpoint bool,
	checkpoint models.OnlineDistillationCheckpoint,
	sourceHash string,
) bool {
	return hasCheckpoint &&
		checkpoint.SourceHash == sourceHash &&
		checkpoint.Stage < 3 &&
		(checkpoint.Index > 0 || checkpoint.Start > 0)
}

func (a *heavyDistillationAttempt) execute(ctx context.Context) (models.VerifiedPatch, bool, error) {
	j := a.job
	if j.useRemote {
		patch, err := j.controller.app.providerRuntime().RunRemoteDistillation(
			ctx, j.remoteCfg, j.projectID, a.manuscript, j.distillModel, j.baseline, a.onProgress,
		)
		if err == nil || ctx.Err() != nil {
			return patch, true, err
		}
		a.onFallback("远端 PC Core 蒸馏失败，已回退本地/在线模式：" + err.Error())
	}
	patch, err := j.controller.pcCore.RunDistillation(
		ctx,
		j.backend,
		j.deviceToken,
		a.manuscript,
		j.baseline,
		a.onProgress,
		a.onFallback,
	)
	return patch, false, err
}

func (a *heavyDistillationAttempt) onChunk(
	chunkIdx int,
	chunkEndUTF16 int,
	parsed models.WorldRefreshPayload,
) {
	if !a.resuming && chunkIdx == 0 && a.baseIndex == 0 {
		a.world = models.WorldBook{}
	}
	models.MergeWorldRefresh(&a.world, parsed)
	checkpoint := &models.OnlineDistillationCheckpoint{
		SourceHash: a.sourceHash,
		Start:      max(a.baseOffset, chunkEndUTF16),
		Stage:      1,
		Index:      a.baseIndex + chunkIdx + 1,
		Characters: models.CloneCharacterCards(a.world.Characters),
		Style:      a.world.StyleNotes,
		Events:     models.CloneEventCards(a.world.Events),
	}
	a.job.controller.app.Update(func() {
		a.saveChunkCheckpoint(checkpoint)
	})
}

func (a *heavyDistillationAttempt) saveChunkCheckpoint(checkpoint *models.OnlineDistillationCheckpoint) {
	controller := a.job.controller
	if controller.app.session != a.job.session || !a.job.worldTask.Current(a.run) {
		return
	}
	a.job.session.Payload.OnlineDistillationCheckpoint = checkpoint
	a.job.session.scheduleSave(controller.app)
}

func (a *heavyDistillationAttempt) onProgress(done, total int, stage string) {
	controller := a.job.controller
	controller.app.Update(func() {
		a.showProgress(done, total, stage)
	})
}

func (a *heavyDistillationAttempt) showProgress(done, total int, stage string) {
	controller := a.job.controller
	if controller.app.session != a.job.session || !a.job.worldTask.Current(a.run) {
		return
	}
	msg := fmt.Sprintf("正在%s %d/%d（%s）…", heavyDistillLabel, done, total, stage)
	controller.app.world.setWorldRefresh(msg)
	controller.app.tasks.Progress(taskrun.KindDistillation, a.run, done, total, stage, msg)
}

func (a *heavyDistillationAttempt) onFallback(msg string) {
	a.job.controller.app.Update(func() {
		a.job.controller.app.Toast(msg)
	})
}

func (j *heavyDistillationJob) finish(res slotTaskResult[heavyDistillResult]) {
	controller := j.controller
	if controller.app.session != j.session || !res.Current {
		return
	}
	if res.Value.earlyMsg != "" {
		j.finishEarly(res)
		return
	}
	controller.finishHeavyDistillation(
		j.session,
		res.Run,
		heavyDistillLabel,
		res.Value.sourceHash,
		res.Value.patch,
		res.Value.usedRemoteCore,
		res.Value.remoteCfg,
		res.Canceled,
		res.Err,
	)
}

func (j *heavyDistillationJob) finishEarly(res slotTaskResult[heavyDistillResult]) {
	controller := j.controller
	controller.app.world.setWorldTaskState("", "", "")
	switch {
	case res.Canceled:
		controller.app.tasks.Cancel(taskrun.KindDistillation, res.Run)
	case res.Value.earlyFail:
		controller.app.tasks.Fail(taskrun.KindDistillation, res.Run, res.Value.earlyMsg)
	default:
		controller.app.tasks.Complete(taskrun.KindDistillation, res.Run, res.Value.earlyMsg)
	}
	controller.app.Toast(res.Value.earlyMsg)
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

type quickDistillTask struct {
	session     *Session
	worldTask   *taskrun.Slot
	ws          *workspace.Service
	projectID   string
	body        richtext.Text
	window      *workspace.BodyWindow
	settings    models.AppSettings
	provider    models.ProviderSetting
	apiKey      string
	taskID      string
	bodyRev     int
	instruction string
	cpStore     *runtime.QuickDistillStore
}

type quickDistillProgress struct {
	session   *Session
	worldTask *taskrun.Slot
	run       uint64
}

type quickDistillFinish struct {
	session *Session
	taskID  string
	label   string
	cpStore *runtime.QuickDistillStore
}

func snapshotBodyWindow(s *Session) *workspace.BodyWindow {
	if s.BodyWindow == nil {
		return nil
	}
	copied := s.BodyWindow.Clone()
	return &copied
}

func (c *pcCoreController) runQuickDistillation(ctx context.Context, run uint64, input quickDistillTask) (distill.QuickResult, error) {
	manuscript, err := workspace.SnapshotManuscript(input.ws, input.projectID, input.body.String(), input.window)
	if err == nil && strings.TrimSpace(manuscript) == "" {
		err = errors.New("当前正文为空，无法执行快速蒸馏")
	}
	if err != nil {
		return distill.QuickResult{}, err
	}
	progress := quickDistillProgress{session: input.session, worldTask: input.worldTask, run: run}
	return c.app.providerRuntime().RunQuickDistill(ctx, input.settings, input.provider, input.apiKey, runtime.QuickDistillInput{
		TaskID:             input.taskID,
		Manuscript:         manuscript,
		BodyRevision:       input.bodyRev,
		DistillInstruction: input.instruction,
		IncludeEvidence:    true,
		EnableReread:       true,
		CheckpointStore:    input.cpStore,
	}, func(cp *distill.QuickCheckpoint) {
		c.reportQuickDistillProgress(progress, cp)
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
	taskID := quickDistillTaskID(s)
	input := quickDistillTask{
		session:     s,
		worldTask:   worldTask,
		ws:          c.app.ws,
		projectID:   s.Project.ID,
		body:        bodySnapshot,
		window:      snapshotBodyWindow(s),
		settings:    c.app.settings.Clone(),
		provider:    provider.Clone(),
		apiKey:      c.app.providerCtrl.providerAPIKey(provider),
		taskID:      taskID,
		bodyRev:     s.Project.Revision,
		instruction: s.Payload.World.DistillInstruction,
		cpStore:     c.app.world.quickStore,
	}

	c.app.world.setWorldTaskState("正在执行"+label+"…", taskrun.KindDistillation, label)

	runSlotTask(c.app, worldTask, taskrun.KindDistillation, label, 0, func(ctx context.Context, run uint64) (distill.QuickResult, error) {
		return c.runQuickDistillation(ctx, run, input)
	}, func(outcome slotTaskResult[distill.QuickResult]) {
		c.finishQuickDistillation(quickDistillFinish{session: s, taskID: taskID, label: label, cpStore: input.cpStore}, outcome)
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
	report := distill.VerifyFacts(manuscript, s.Payload.World.EvidenceFacts, s.Project.Revision)
	s.Payload.World.EvidenceFacts = report.Facts
	s.scheduleSave(c.app)
	c.app.Toast(fmt.Sprintf("核验完成：已核验 %d，证据未通过 %d", report.VerifiedCount, report.UnverifiedCount))
	c.app.world.invalidateWorld()
}
