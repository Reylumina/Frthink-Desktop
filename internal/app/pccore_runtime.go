package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/settingsview"
	"frthink/internal/core/diagnostics"
	"frthink/internal/core/models"
	"frthink/internal/engine/runtime"
	"frthink/internal/engine/workspace"
	"frthink/internal/version"
)

const interfaceIPCacheTTL = 8 * time.Second

// coreRuntimeState mirrors the parts of UI-owned state that PC Core HTTP
// handlers and distillation jobs need. Publishing it on the UI thread lets
// those goroutines work without calling back into the UI thread.
type coreRuntimeState struct {
	openProjectID         string
	settings              models.AppSettings
	provider              models.ProviderSetting
	hasProvider           bool
	apiKey                string
	summaryModel          string
	worldBuildInstruction string
	inputBudgetTokens     int
	reservedOutputTokens  int
	contextWindowTokens   int
}

// pcCoreController owns the PC Core server, its published runtime state, LAN
// address discovery cache, diagnostics export, and heavy distillation flow.
type pcCoreController struct {
	app               *pcCorePort
	pcCore            *runtime.PCCoreHost
	coreState         atomic.Pointer[coreRuntimeState]
	pcSyncMu          sync.Mutex
	pcSyncSeq         atomic.Uint64
	coreClosing       atomic.Bool
	runtimeReady      bool
	runtimePubCount   atomic.Int64
	interfaceIPsAt    time.Time
	lanIPs            []string
	tailscaleIPs      []string
	corePortDraft     string
	remoteLoaded      bool
	remoteURL         string
	remoteToken       string
	remoteEnabled     bool
	remoteMode        string
	remoteLANProfiles []workspace.RemoteCoreProfile
	remoteActiveLANID string
	remoteTailscale   string
	remoteRelay       string
	remoteLauncher    string
	remoteVerifiedCfg *workspace.RemoteCoreConfig
	remoteStatus      string
	remoteErr         string
	remoteBusy        bool
	remoteModels      []string
	remoteTasks       []models.ManagedTranslationTask
	remotePollCancels map[string]context.CancelFunc
	rev               ui.Signal[uint64]
}

type pcCorePort struct {
	*appLifecycleState
	*appSessionState
	*settingsService
	ws            *workspace.Service
	ai            *runtime.ProviderRuntime
	diagnostics   *diagnostics.Recorder
	confirm       *confirmController
	fileDialog    *fileDialogController
	providerCtrl  *providersController
	shelf         *shelfController
	world         *worldController
	fnError       func(string)
	fnToast       func(string)
	fnCopy        func(string)
	fnSchedule    func()
	fnReady       func(*models.ProviderSetting) (*models.ProviderSetting, string, bool)
	fnInvalidate  func()
	fnReplaceProj func(models.Project)
	fnBumpSignal  func(*ui.Signal[uint64])
}

func (p *pcCorePort) Error(text string) { p.fnError(text) }

func (p *pcCorePort) Toast(text string) { p.fnToast(text) }

func (p *pcCorePort) copyMessageText(text string) { p.fnCopy(text) }

func (p *pcCorePort) scheduleSettingsSave() { p.fnSchedule() }

func (p *pcCorePort) readyProvider(provider *models.ProviderSetting) (*models.ProviderSetting, string, bool) {
	return p.fnReady(provider)
}

func (p *pcCorePort) Workspace() *workspace.Service { return p.ws }

func (p *pcCorePort) invalidateSidebar() { p.fnInvalidate() }

func (p *pcCorePort) replaceProject(project models.Project) { p.fnReplaceProj(project) }

func (p *pcCorePort) bumpSignal(sig *ui.Signal[uint64]) { p.fnBumpSignal(sig) }

func (c *pcCoreController) bumpRev() {
	if c.app.closed.Load() {
		return
	}
	c.app.postSignal(func() {
		c.rev.Set(c.rev.Peek() + 1)
	})
}

func (c *pcCoreController) initServer() {
	c.corePortDraft = strconv.Itoa(c.app.settings.CoreServerPort)
	c.pcCore = runtime.NewPCCoreHost(c.app.ws, c.app.diagnostics, version.Version, c.loadCoreDistillConfig)
	c.pcCore.SetProjectOpenCheck(func(projectID string) bool {
		state := c.coreState.Load()
		return state != nil && state.openProjectID == projectID
	})
	c.pcCore.SetBodyConflictHandler(func(projectID string, recovery models.BodyRecoveryPoint) {
		c.app.Update(func() {
			c.confirmBodyConflict(projectID, recovery)
		})
	})
	c.pcCore.ConfigureProviderRuntime(c.app.ai, c.loadCoreProviderConfig)
	c.refreshRuntime()
}

func (c *pcCoreController) loadCoreProviderConfig() (models.AppSettings, models.ProviderSetting, string, error) {
	state := c.coreState.Load()
	if state == nil || !state.hasProvider {
		return models.AppSettings{}, models.ProviderSetting{}, "", errors.New("未配置可用的 AI 服务商")
	}
	return state.settings, state.provider, state.apiKey, nil
}

// refreshRuntime publishes a thread-safe snapshot of the open project and
// the settings PC Core jobs read. Before the composition root enables the
// runtime, requests are coalesced into the single publication startup makes
// after credential and settings migrations finish.
func (c *pcCoreController) refreshRuntime() {
	if !c.runtimeReady {
		return
	}
	c.publishRuntime()
}

// enableRuntime marks startup wiring complete and publishes one frozen runtime
// snapshot after migrations have run.
func (c *pcCoreController) enableRuntime() {
	c.runtimeReady = true
	c.publishRuntime()
}

func (c *pcCoreController) publishRuntime() {
	settings := &c.app.settings
	state := &coreRuntimeState{
		settings:              settings.Clone(),
		summaryModel:          strings.TrimSpace(settings.SummaryModel),
		worldBuildInstruction: settings.WorldBuildInstruction,
		inputBudgetTokens:     settings.InputBudgetTokens,
		reservedOutputTokens:  settings.ReservedOutputTokens,
		contextWindowTokens:   settings.ContextWindowTokens,
	}
	if s := c.app.session; s != nil {
		state.openProjectID = s.Project.ID
	}
	modelName := ""
	if prov := settings.ActiveProvider(); prov != nil {
		state.provider = prov.Clone()
		state.hasProvider = true
		state.apiKey = c.app.providerCtrl.providerAPIKey(prov)
		modelName = prov.Model
	}
	if c.pcCore != nil {
		c.pcCore.SetModelName(modelName)
	}
	c.coreState.Store(state)
	c.runtimePubCount.Add(1)
}

// StartIfEnabled starts the PC Core HTTP server once the store cipher is
// initialized, so incoming requests never read or write plaintext payloads.
func (c *pcCoreController) StartIfEnabled() {
	if c.pcCore == nil || !c.app.settings.CoreServerEnabled {
		return
	}
	c.syncServer()
}

type coreSyncRequest struct {
	seq       uint64
	enabled   bool
	port      int
	token     string
	bindMode  string
	modelName string
}

func (c *pcCoreController) syncServer() {
	if c.pcCore == nil {
		return
	}
	c.refreshRuntime()
	settings := &c.app.settings
	req := coreSyncRequest{
		seq:      c.pcSyncSeq.Add(1),
		enabled:  settings.CoreServerEnabled,
		port:     settings.CoreServerPort,
		token:    settings.CoreDeviceToken,
		bindMode: settings.CoreBindMode,
	}
	if prov := settings.ActiveProvider(); prov != nil {
		req.modelName = prov.Model
	}
	core := c.pcCore
	if c.app.window == nil {
		c.applySync(core, req)
		return
	}
	go c.applySync(core, req)
}

func (c *pcCoreController) applySync(core *runtime.PCCoreHost, req coreSyncRequest) {
	c.pcSyncMu.Lock()
	defer c.pcSyncMu.Unlock()
	if core == nil || c.coreClosing.Load() || req.seq != c.pcSyncSeq.Load() {
		return
	}
	core.SetModelName(req.modelName)
	if !req.enabled {
		core.Stop()
		c.app.runOnUI(c.bumpRev)
		return
	}
	if err := core.Start(req.port, req.token, req.bindMode); err != nil {
		c.reportStartFailure(req.seq, err)
		return
	}
	c.app.runOnUI(c.bumpRev)
}

func (c *pcCoreController) reportStartFailure(seq uint64, err error) {
	c.app.Update(func() {
		if c.coreClosing.Load() || seq != c.pcSyncSeq.Load() {
			return
		}
		c.app.Toast("PC Core 启动失败：" + err.Error())
		c.app.settings.CoreServerEnabled = false
		c.refreshRuntime()
		c.bumpRev()
	})
}

// stop waits for a server stop up to timeout.
func (c *pcCoreController) stop(timeout time.Duration) {
	c.coreClosing.Store(true)
	c.pcSyncSeq.Add(1)
	core := c.pcCore
	if core == nil {
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.pcSyncMu.Lock()
		core.Stop()
		c.pcSyncMu.Unlock()
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	}
}

// localInterfaceIPs caches the OS interface scan for a few seconds so settings
// frames do not hit the network stack every paint.
func (c *pcCoreController) localInterfaceIPs() (lanIPs, tailscaleIPs []string) {
	if !c.interfaceIPsAt.IsZero() && time.Since(c.interfaceIPsAt) < interfaceIPCacheTTL {
		return c.lanIPs, c.tailscaleIPs
	}
	c.lanIPs, c.tailscaleIPs = runtime.LocalInterfaceIPs()
	c.interfaceIPsAt = time.Now()
	return c.lanIPs, c.tailscaleIPs
}

func (a *App) recordDiagnostic(ev models.DiagnosticEvent) {
	if a.diagnostics != nil {
		a.diagnostics.Record(ev)
	}
}

// confirmBodyConflict opens a confirmation dialog to preserve both
// sides when a remote BodySyncOperation conflicts with a newer local version.
func (c *pcCoreController) confirmBodyConflict(projectID string, recovery models.BodyRecoveryPoint) {
	if recovery.Remote == nil {
		return
	}
	if c.app.confirm.open.Peek() {
		c.app.Error("当前有待处理的确认弹窗，请先处理后再合并远端同步冲突")
		return
	}
	remote := recovery.Remote
	msg := fmt.Sprintf(
		"本地版本 v%d（%d 字）与远端变更 v%d（%d 字）发生冲突。\n点击「确定」将远端冲突片段附加到正文末尾以便手动合并，点击「取消」保留本机正文。",
		recovery.BaseVersion, utf8.RuneCountInString(recovery.LocalText),
		remote.Version, utf8.RuneCountInString(remote.Text),
	)
	c.app.confirm.ask("正文同步冲突", msg, false, func() {
		if s := c.app.session; s != nil && s.Project.ID == projectID {
			mergeSessionBodyConflict(s, remote.Text, remote.Version)
			s.SaveNow(c.app)
			c.app.Toast("已合入远端冲突内容")
			return
		}
		if c.app.ws == nil {
			return
		}
		if err := c.mergeStoredBodyConflict(projectID, remote.Text, remote.Version); err != nil {
			c.app.Error("写入远端冲突片段失败：" + err.Error())
			return
		}
		c.app.Toast("已合入远端冲突内容")
	})
}

func mergeSessionBodyConflict(s *Session, remoteText string, version int) {
	body := s.Body.String()
	merged := workspace.AppendBodyConflict(body, remoteText, version)
	if strings.TrimSpace(body) == "" && s.BodyWindow == nil {
		s.Body.ReplaceRange("合并远端冲突", 0, s.Body.Len(), merged, true)
	} else {
		end := s.Body.Len()
		s.Body.Insert("合并远端冲突", end, strings.TrimPrefix(merged, body))
	}
	if s.BodyWindow == nil {
		s.Payload.Manuscript = s.Body.String()
	}
}

func (c *pcCoreController) mergeStoredBodyConflict(projectID, remoteText string, version int) error {
	if err := c.app.ws.MergeStoredBodyConflict(projectID, remoteText, version); err != nil {
		return err
	}
	if i := slices.IndexFunc(c.app.shelf.projects, func(project models.Project) bool {
		return project.ID == projectID
	}); i >= 0 {
		if updated, err := c.app.ws.TouchProject(c.app.shelf.projects[i]); err == nil {
			c.app.shelf.replaceProject(updated)
		}
	}
	return nil
}

func (c *pcCoreController) exportDiagnosticsReport() {
	diag := c.app.diagnostics
	if diag == nil {
		c.app.Toast("暂无诊断记录")
		return
	}
	raw, err := diag.ExportJSON(version.Version)
	if err != nil {
		c.app.Toast("诊断报告生成失败：" + err.Error())
		return
	}
	c.app.fileDialog.openFileSaveDialog("导出任务诊断报告", exportName("Diagnostics", exportStamp(), "json"), func(path string) {
		if err := c.app.ws.WriteBytesAtomic(path, raw); err != nil {
			c.app.Toast("诊断报告导出失败，请检查保存位置")
			return
		}
		c.app.Toast("任务诊断报告已导出")
	})
}

var pcCoreBindOptions = []settingsview.PCCoreBindOption{
	{Key: models.CoreBindLAN, Label: "局域网 (0.0.0.0)"},
	{Key: models.CoreBindTailscale, Label: "Tailscale 直连 (100.64.0.0/10)"},
	{Key: models.CoreBindLoopback, Label: "仅本机回环 (127.0.0.1)"},
}

func (c *pcCoreController) runRemoteOp(fn func(ctx context.Context, cfg workspace.RemoteCoreConfig) error) {
	cfg := c.remoteConfig()
	c.remoteBusy = true
	c.remoteErr = ""
	c.bumpRev()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err := fn(ctx, cfg)
		c.app.runOnUI(func() {
			c.remoteBusy = false
			if err != nil {
				c.remoteErr = err.Error()
			}
			c.bumpRev()
		})
	}()
}

func (c *pcCoreController) testRemoteCore() {
	c.runRemoteOp(func(ctx context.Context, cfg workspace.RemoteCoreConfig) error {
		st, err := c.app.ai.TestRemoteCore(ctx, cfg)
		if err != nil {
			return err
		}
		label := "已连接"
		if st.Version != "" {
			label += " v" + st.Version
		}
		if st.LauncherHealthy {
			label += " · Launcher"
		}
		verified := cfg
		c.app.runOnUI(func() {
			c.remoteVerifiedCfg = &verified
			c.remoteStatus = label
			c.app.Toast("远端 PC Core 连接成功")
		})
		return nil
	})
}

func (c *pcCoreController) refreshRemoteModels() {
	c.runRemoteOp(func(ctx context.Context, cfg workspace.RemoteCoreConfig) error {
		modelsList, err := c.app.ai.ListRemoteLocalModels(ctx, cfg)
		if err != nil {
			return err
		}
		c.app.runOnUI(func() {
			c.remoteModels = modelsList
			c.app.Toast(fmt.Sprintf("已发现 %d 个本地模型", len(modelsList)))
		})
		return nil
	})
}

func (c *pcCoreController) refreshRemoteTasks() {
	c.runRemoteOp(func(ctx context.Context, cfg workspace.RemoteCoreConfig) error {
		tasks, err := c.app.ai.ListRemoteTranslationTasks(ctx, cfg)
		if err != nil {
			return err
		}
		c.app.runOnUI(func() {
			c.remoteTasks = tasks
		})
		return nil
	})
}

func (c *pcCoreController) controlRemoteTask(id string, pause bool) {
	c.runRemoteOp(func(ctx context.Context, cfg workspace.RemoteCoreConfig) error {
		var (
			updated models.ManagedTranslationTask
			err     error
		)
		if pause {
			updated, err = c.app.ai.PauseRemoteTranslationTask(ctx, cfg, id)
		} else {
			updated, err = c.app.ai.ResumeRemoteTranslationTask(ctx, cfg, id)
		}
		if err != nil {
			return err
		}
		c.app.runOnUI(func() {
			c.upsertRemoteTask(updated)
			if pause {
				c.stopRemoteTaskPoll(remoteTaskKey(updated))
			} else if c.app.session != nil {
				c.startRemoteTaskPoll(c.app.session, updated)
			}
		})
		return nil
	})
}

func (c *pcCoreController) remoteTaskItems() []settingsview.RemoteTaskItem {
	out := make([]settingsview.RemoteTaskItem, len(c.remoteTasks))
	for i, tk := range c.remoteTasks {
		out[i] = settingsview.RemoteTaskItem{
			ID:        remoteTaskKey(tk),
			ProjectID: tk.ProjectID,
			Model:     tk.Model,
			Status:    tk.Status,
			Completed: tk.Completed,
			Total:     tk.Total,
			Error:     tk.Error,
		}
	}
	return out
}

func (c *pcCoreController) card() {
	c.ensureRemoteLoaded()
	settings := &c.app.settings
	backendValues := [...]distillBackend{distillBackendOnline, distillBackendPCCore}
	backendLabels := []string{"在线蒸馏（当前模型）", "本地 PC Core 服务"}
	if c.corePortDraft == "" {
		c.corePortDraft = strconv.Itoa(settings.CoreServerPort)
	}
	ui.Dynamic(func() {
		c.rev.Get()
		running, addr := false, ""
		if c.pcCore != nil {
			running, addr = c.pcCore.Status()
		}
		backendIdx := max(slices.Index(backendValues[:], configuredDistillBackend(*settings)), 0)
		bindIdx := max(slices.IndexFunc(pcCoreBindOptions, func(option settingsview.PCCoreBindOption) bool {
			return option.Key == settings.CoreBindMode
		}), 0)
		minTokenLen := runtime.MinDeviceTokenLen()
		settingsview.RenderPCCoreCard(settingsview.PCCoreCardProps{
			Running:       running,
			RunningAddr:   addr,
			BackendLabels: backendLabels,
			BackendChoice: backendLabels[backendIdx],
			OnBackendChange: func(label string) {
				next := backendValues[max(slices.Index(backendLabels, label), 0)]
				if string(next) == settings.HeavyDistillationBackend {
					return
				}
				settings.HeavyDistillationBackend = string(next)
				c.app.scheduleSettingsSave()
				c.bumpRev()
			},
			ShowFallbackNote: configuredDistillBackend(*settings) == distillBackendPCCore && !running,
			Enabled:          settings.CoreServerEnabled,
			OnToggleEnabled: func(enabled bool) {
				settings.CoreServerEnabled = enabled
				c.syncServer()
				c.app.scheduleSettingsSave()
				c.bumpRev()
			},
			BindOptions:      pcCoreBindOptions,
			BindChoice:       pcCoreBindOptions[bindIdx].Label,
			OnBindModeChange: c.applyBindMode,
			PortDraft:        &c.corePortDraft,
			DefaultPortLabel: strconv.Itoa(models.DefaultCoreServerPort),
			OnPortChange: func() {
				if v, err := strconv.Atoi(strings.TrimSpace(c.corePortDraft)); err == nil && v > 0 && v <= 65535 {
					settings.CoreServerPort = v
					c.app.scheduleSettingsSave()
				}
			},
			Token:            &settings.CoreDeviceToken,
			MinTokenLen:      minTokenLen,
			ShowTokenWarning: settings.CoreBindMode != models.CoreBindLoopback && len(strings.TrimSpace(settings.CoreDeviceToken)) < minTokenLen,
			OnTokenChange:    c.app.scheduleSettingsSave,
			OnGenerateToken: func() {
				tok, err := runtime.GenerateDeviceToken()
				if err != nil {
					return
				}
				settings.CoreDeviceToken = tok
				c.syncServer()
				c.app.scheduleSettingsSave()
				c.app.Toast("已生成 48 位设备令牌")
				c.bumpRev()
			},
			OnCopyToken: func() {
				c.app.copyMessageText(strings.TrimSpace(settings.CoreDeviceToken))
			},
			OnApplyRestart: func() {
				c.syncServer()
				c.app.scheduleSettingsSave()
			},
			Addresses:             c.discoveredAddresses(),
			OnCopyAddress:         c.app.copyMessageText,
			RemoteURL:             &c.remoteURL,
			RemoteToken:           &c.remoteToken,
			RemoteStatus:          c.remoteStatus,
			RemoteError:           c.remoteErr,
			RemoteBusy:            c.remoteBusy,
			RemoteMode:            c.remoteMode,
			OnRemoteModeChange:    c.setRemoteMode,
			RemoteLANProfiles:     c.remoteLANProfileItems(),
			OnRemoteSelectLAN:     c.selectRemoteLANProfile,
			OnRemoteAddLAN:        c.addRemoteLANProfile,
			OnRemoteDeleteLAN:     c.deleteRemoteLANProfile,
			RemoteTailscaleURL:    &c.remoteTailscale,
			RemoteRelayURL:        &c.remoteRelay,
			RemoteLauncherURL:     &c.remoteLauncher,
			RemoteModels:          c.remoteModels,
			RemoteTasks:           c.remoteTaskItems(),
			OnRemoteSave:          c.saveRemoteConfig,
			OnRemoteTest:          c.testRemoteCore,
			OnRemoteRefreshModels: c.refreshRemoteModels,
			OnRemoteCopyModel:     c.app.copyMessageText,
			OnRemoteRefreshTasks:  c.refreshRemoteTasks,
			OnRemotePauseTask:     func(id string) { c.controlRemoteTask(id, true) },
			OnRemoteResumeTask:    func(id string) { c.controlRemoteTask(id, false) },
			OnDeleteRemoteTask:    c.deleteRemoteTask,
		})
	})
}

func (c *pcCoreController) applyBindMode(choice string) {
	settings := &c.app.settings
	idx := slices.IndexFunc(pcCoreBindOptions, func(option settingsview.PCCoreBindOption) bool {
		return option.Label == choice
	})
	if idx < 0 || pcCoreBindOptions[idx].Key == settings.CoreBindMode {
		return
	}
	settings.CoreBindMode = pcCoreBindOptions[idx].Key
	c.syncServer()
	c.app.scheduleSettingsSave()
	c.bumpRev()
}

func (c *pcCoreController) discoveredAddresses() []settingsview.PCCoreAddress {
	lanIPs, tsIPs := c.localInterfaceIPs()
	if len(lanIPs) == 0 && len(tsIPs) == 0 {
		return nil
	}
	port := c.app.settings.CoreServerPort
	addrs := make([]settingsview.PCCoreAddress, 0, 2)
	if len(lanIPs) > 0 {
		addrs = append(addrs, settingsview.PCCoreAddress{
			Label: "局域网地址",
			URL:   fmt.Sprintf("http://%s:%d", lanIPs[0], port),
		})
	}
	if len(tsIPs) > 0 {
		addrs = append(addrs, settingsview.PCCoreAddress{
			Label: "Tailscale 地址",
			URL:   fmt.Sprintf("http://%s:%d", tsIPs[0], port),
		})
	}
	return addrs
}

const maxDiagnosticListItems = 50

func (c *pcCoreController) recentDiagnosticEvents() []settingsview.DiagnosticItem {
	if c.app.diagnostics == nil {
		return nil
	}
	events := c.app.diagnostics.Events()
	if len(events) == 0 {
		return nil
	}
	start := max(0, len(events)-maxDiagnosticListItems)
	out := make([]settingsview.DiagnosticItem, 0, len(events)-start)
	for i := len(events) - 1; i >= start; i-- {
		ev := events[i]
		var errParts []string
		if s := strings.TrimSpace(ev.Failure); s != "" {
			errParts = append(errParts, s)
		}
		if s := strings.TrimSpace(ev.GatewayFailure); s != "" && s != strings.TrimSpace(ev.Failure) {
			errParts = append(errParts, s)
		}
		if s := strings.TrimSpace(ev.TransportDetail); s != "" {
			errParts = append(errParts, s)
		}
		if ev.HTTPStatus > 0 {
			errParts = append(errParts, fmt.Sprintf("HTTP %d", ev.HTTPStatus))
		}
		out = append(out, settingsview.DiagnosticItem{
			Timestamp:       ev.Timestamp,
			Operation:       ev.Operation,
			Stage:           ev.Stage,
			Result:          ev.Result,
			FailureCategory: ev.FailureCategory,
			ElapsedMs:       ev.ElapsedMs,
			ErrorDetail:     strings.Join(errParts, " · "),
		})
	}
	return out
}

func (c *pcCoreController) diagnosticsCard() {
	settingsview.RenderDiagnosticsCard(settingsview.DiagnosticsCardProps{
		Rev: &c.rev,
		Count: func() int {
			if c.app.diagnostics == nil {
				return 0
			}
			return c.app.diagnostics.Count()
		},
		Events:      c.recentDiagnosticEvents,
		OnCopyError: c.app.copyMessageText,
		OnExport:    c.exportDiagnosticsReport,
		OnClear: func() {
			if d := c.app.diagnostics; d != nil {
				d.Clear()
				c.app.Toast("已清空诊断记录")
				c.bumpRev()
			}
		},
	})
}
