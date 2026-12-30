package app

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/pccore"
	"frthink/internal/core/store"
	"frthink/internal/version"
)

const interfaceIPCacheTTL = 8 * time.Second

// coreRuntimeState mirrors the parts of UI-owned state that PC Core HTTP
// handlers and distillation jobs need. Publishing it on the UI thread lets
// those goroutines work without calling back into the UI thread.
type coreRuntimeState struct {
	openProjectID         string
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
	app            *App
	pcCore         *pccore.Server
	coreState      atomic.Pointer[coreRuntimeState]
	pcSyncMu       sync.Mutex
	pcSyncSeq      atomic.Uint64
	coreClosing    atomic.Bool
	interfaceIPsAt time.Time
	lanIPs         []string
	tailscaleIPs   []string
	corePortDraft  string
	rev            ui.Signal[uint64]
}

func (c *pcCoreController) bumpRev() {
	if c == nil || c.app == nil || c.app.closed.Load() {
		return
	}
	postSignal(c.app, func() {
		c.rev.Set(c.rev.Peek() + 1)
	})
}

func (c *pcCoreController) initServer() {
	c.corePortDraft = strconv.Itoa(c.app.settings.CoreServerPort)
	c.pcCore = pccore.NewServer(c.app.store, c.app.diagnostics, version.Version, c.coreDistillFunc())
	c.pcCore.SetProjectOpenCheck(func(projectID string) bool {
		state := c.coreState.Load()
		return state != nil && state.openProjectID == projectID
	})
	c.pcCore.SetBodyConflictHandler(func(projectID string, recovery models.BodyRecoveryPoint) {
		c.app.Update(func() {
			c.confirmBodyConflict(projectID, recovery)
		})
	})
	c.refreshRuntime()
}

// refreshRuntime publishes a thread-safe snapshot of the open project and
// the settings PC Core jobs read. It runs on the UI thread.
func (c *pcCoreController) refreshRuntime() {
	if c == nil {
		return
	}
	settings := &c.app.settings
	state := &coreRuntimeState{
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
		state.provider = *prov
		state.hasProvider = true
		state.apiKey = c.app.providerAPIKey(prov)
		modelName = prov.Model
	}
	if c.pcCore != nil {
		c.pcCore.SetModelName(modelName)
	}
	c.coreState.Store(state)
}

// StartPCCoreIfEnabled starts the PC Core HTTP server once the store cipher is
// initialized, so incoming requests never read or write plaintext payloads.
func (a *App) StartPCCoreIfEnabled() {
	a.pcCoreCtrl.startIfEnabled()
}

func (c *pcCoreController) startIfEnabled() {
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

func (c *pcCoreController) applySync(core *pccore.Server, req coreSyncRequest) {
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
	c.lanIPs, c.tailscaleIPs = pccore.LocalInterfaceIPs()
	c.interfaceIPsAt = time.Now()
	return c.lanIPs, c.tailscaleIPs
}

func (a *App) recordDiagnostic(ev models.DiagnosticEvent) {
	if a.diagnostics != nil {
		a.diagnostics.Record(ev)
	}
}

func (c *pcCoreController) recordDiagnostic(ev models.DiagnosticEvent) {
	if diag := c.app.diagnostics; diag != nil {
		diag.Record(ev)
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
		if c.app.store == nil {
			return
		}
		if err := c.mergeStoredBodyConflict(projectID, remote.Text, remote.Version); err != nil {
			c.app.Error("写入远端冲突片段失败：" + err.Error())
			return
		}
		c.app.Toast("已合入远端冲突内容")
	})
}

// appendBodyConflict puts a normalized remote fragment at the end of a
// canonical body with one paragraph break in front of the marker.
func appendBodyConflict(current, remoteText string, version int) string {
	remoteText = models.NormalizeBody(remoteText).Text
	if strings.TrimSpace(current) == "" {
		return remoteText
	}
	separator := "\n"
	if strings.HasSuffix(current, "\n") {
		separator = ""
	}
	return fmt.Sprintf("%s%s--- 远端同步冲突片段 (v%d) ---\n%s", current, separator, version, remoteText)
}

func mergeSessionBodyConflict(s *Session, remoteText string, version int) {
	body := s.Body.String()
	merged := appendBodyConflict(body, remoteText, version)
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
	st := c.app.store
	payload, err := st.LoadPayload(projectID)
	if err != nil {
		return err
	}
	paged := st.HasBodyPages(projectID)
	current := payload.Manuscript
	if paged {
		body, exists, err := st.LoadBody(projectID)
		if err != nil {
			return err
		}
		if exists {
			current = body
		}
	}
	merged := models.NormalizeBody(appendBodyConflict(current, remoteText, version)).Text
	chapters := models.ScanChapters(merged)
	if err := st.SaveBody(projectID, merged, chapters); err != nil {
		return err
	}
	payload.Manuscript = ""
	if !paged {
		payload.Manuscript = merged
	}
	payload.Chapters = chapters
	if err := st.SavePayload(projectID, payload); err != nil {
		return err
	}
	if i := slices.IndexFunc(c.app.projects, func(project models.Project) bool {
		return project.ID == projectID
	}); i >= 0 {
		if updated, err := st.TouchProject(c.app.projects[i]); err == nil {
			c.app.projects[i] = updated
			c.app.bumpProjectsRev()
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
		if err := store.WriteFileAtomic(path, func(w io.Writer) error {
			_, err := w.Write(raw)
			return err
		}); err != nil {
			c.app.Toast("诊断报告导出失败，请检查保存位置")
			return
		}
		c.app.Toast("任务诊断报告已导出")
	})
}

type pcCoreBindOption struct {
	key   string
	label string
}

var pcCoreBindOptions = []pcCoreBindOption{
	{models.CoreBindLAN, "局域网 (0.0.0.0)"},
	{models.CoreBindTailscale, "Tailscale 直连 (100.64.0.0/10)"},
	{models.CoreBindLoopback, "仅本机回环 (127.0.0.1)"},
}

func (c *pcCoreController) card() {
	ui.Dynamic(func() {
		c.rev.Get()
		running, addr := false, ""
		if c.pcCore != nil {
			running, addr = c.pcCore.Status()
		}
		statusText := "未启动"
		if running {
			statusText = "运行中（" + addr + "）"
		}

		moduleCard(moduleHead{
			Title: "PC Core 联动",
			State: statusText,
		}, func() {
			c.backendRow(running)
			divider()

			settings := &c.app.settings
			enabled := settings.CoreServerEnabled
			settingSwitch(&enabled, "启用局域网 / Tailscale 服务", func() {
				settings.CoreServerEnabled = enabled
				c.syncServer()
				c.app.scheduleSettingsSave()
				c.bumpRev()
			})
			divider()

			c.bindPortRow()
			c.tokenSection()
			c.addressRows()
		})
	})
}

func (c *pcCoreController) backendRow(running bool) {
	ctx := ui.Current()
	settings := &c.app.settings
	backendValues := [...]distillBackend{distillBackendOnline, distillBackendPCCore}
	backendLabels := [...]string{"在线蒸馏（当前模型）", "本地 PC Core 服务"}
	currentIdx := slices.Index(backendValues[:], configuredDistillBackend(*settings))
	backendChoice := backendLabels[max(currentIdx, 0)]
	ui.Row().Style(formRowStyle).Children(func() {
		ui.Text("重型蒸馏后端").Style(
			style.FontSize(TypeUISize),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.Ink })),
			style.Grow(1),
		)
		ui.Column().Style(style.Width(200)).Children(func() {
			settingSelect(&backendChoice, backendLabels[:], func() {
				nextBackend := backendValues[max(slices.Index(backendLabels[:], backendChoice), 0)]
				if string(nextBackend) == settings.HeavyDistillationBackend {
					return
				}
				settings.HeavyDistillationBackend = string(nextBackend)
				c.app.scheduleSettingsSave()
				c.bumpRev()
			})
		})
	})
	if configuredDistillBackend(*settings) == distillBackendPCCore && !running {
		ui.Text("本地服务未运行，重型蒸馏将回退在线模式。").Key("pc-core-backend-note").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.Warning })),
			motionCollapse,
		)
	}
}

func (c *pcCoreController) bindPortRow() {
	settings := &c.app.settings
	labels := make([]string, len(pcCoreBindOptions))
	for i, option := range pcCoreBindOptions {
		labels[i] = option.label
	}
	currentIdx := slices.IndexFunc(pcCoreBindOptions, func(option pcCoreBindOption) bool {
		return option.key == settings.CoreBindMode
	})
	choice := pcCoreBindOptions[max(currentIdx, 0)].label
	ui.Row().Style(style.Width(style.Fill), style.Gap(PanelGutter), style.Align(style.Start)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Gap(Space1)).Children(func() {
			settingLabel("监听模式")
			settingSelect(&choice, labels, func() {
				c.applyBindMode(choice)
			})
		})
		ui.Column().Style(style.Width(140), style.Gap(Space1)).Children(func() {
			settingLabel("端口")
			if c.corePortDraft == "" {
				c.corePortDraft = strconv.Itoa(settings.CoreServerPort)
			}
			settingTextInput(&c.corePortDraft, "端口", strconv.Itoa(models.DefaultCoreServerPort), false, func() {
				if v, err := strconv.Atoi(strings.TrimSpace(c.corePortDraft)); err == nil && v > 0 && v <= 65535 {
					settings.CoreServerPort = v
					c.app.scheduleSettingsSave()
				}
			})
		})
	})
}

func (c *pcCoreController) applyBindMode(choice string) {
	settings := &c.app.settings
	idx := slices.IndexFunc(pcCoreBindOptions, func(option pcCoreBindOption) bool {
		return option.label == choice
	})
	if idx < 0 || pcCoreBindOptions[idx].key == settings.CoreBindMode {
		return
	}
	settings.CoreBindMode = pcCoreBindOptions[idx].key
	c.syncServer()
	c.app.scheduleSettingsSave()
	c.bumpRev()
}

func (c *pcCoreController) tokenSection() {
	ctx := ui.Current()
	settings := &c.app.settings
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
		settingLabel("设备令牌（至少 32 位）")
		settingTextInput(&settings.CoreDeviceToken, "设备令牌", "至少 32 位设备令牌", false, func() {
			c.app.scheduleSettingsSave()
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
			secondaryButton("生成新令牌").OnClick(func() {
				tok, err := pccore.GenerateDeviceToken()
				if err != nil {
					return
				}
				settings.CoreDeviceToken = tok
				c.syncServer()
				c.app.scheduleSettingsSave()
				c.app.Toast("已生成 48 位设备令牌")
				c.bumpRev()
			})
			secondaryButton("复制令牌").OnClick(func() {
				c.app.copyMessageText(strings.TrimSpace(settings.CoreDeviceToken))
			})
			secondaryButton("应用并重启服务").OnClick(func() {
				c.syncServer()
				c.app.scheduleSettingsSave()
			})
		})
		if settings.CoreBindMode != models.CoreBindLoopback && len(strings.TrimSpace(settings.CoreDeviceToken)) < pccore.MinDeviceTokenLen {
			ui.Textf("非本机回环监听需要至少 %d 位设备令牌。", pccore.MinDeviceTokenLen).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.Danger })),
			)
		}
	})
}

func (c *pcCoreController) addressRows() {
	lanIPs, tsIPs := c.localInterfaceIPs()
	if len(lanIPs) == 0 && len(tsIPs) == 0 {
		return
	}
	settings := &c.app.settings
	divider()
	if len(lanIPs) > 0 {
		c.addressRow("局域网地址", fmt.Sprintf("http://%s:%d", lanIPs[0], settings.CoreServerPort))
	}
	if len(tsIPs) > 0 {
		c.addressRow("Tailscale 地址", fmt.Sprintf("http://%s:%d", tsIPs[0], settings.CoreServerPort))
	}
}

func (c *pcCoreController) addressRow(label, url string) {
	ctx := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.MinHeight(ControlHeightRow),
		style.Gap(Space2),
		style.Align(style.Center),
	).Children(func() {
		ui.Text(label).Style(
			style.FontSize(TypeUISize),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.Ink })),
			style.Grow(1),
		)
		ui.Text(url).Style(
			style.FontSize(TypeSmallSize),
			style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			style.FontFeatures("tnum"),
		)
		textAction("复制").OnClick(func() {
			c.app.copyMessageText(url)
		})
	})
}

func (c *pcCoreController) diagnosticsCard() {
	ui.Dynamic(func() {
		c.rev.Get()
		diag := c.app.diagnostics
		count := 0
		if diag != nil {
			count = diag.Count()
		}
		moduleCard(moduleHead{
			Title: "任务诊断",
			State: fmt.Sprintf("%d 条", count),
		}, func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
				secondaryButton("导出诊断报告").OnClick(func() {
					c.exportDiagnosticsReport()
				})
				secondaryButton("清空记录").OnClick(func() {
					if d := c.app.diagnostics; d != nil {
						d.Clear()
						c.app.Toast("已清空诊断记录")
						c.bumpRev()
					}
				})
			})
		})
	})
}
