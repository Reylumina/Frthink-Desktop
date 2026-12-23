package app

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/diagnostics"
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

// pcCoreUIState holds the PC Core server, its published runtime state and LAN
// address discovery cache.
type pcCoreUIState struct {
	pcCore         *pccore.Server
	coreState      atomic.Pointer[coreRuntimeState]
	pcSyncMu       sync.Mutex
	pcSyncSeq      atomic.Uint64
	coreClosing    atomic.Bool
	interfaceIPsAt time.Time
	lanIPs         []string
	tailscaleIPs   []string
	corePortDraft  string
}

func (a *App) initPCCoreAndDiagnostics() {
	diagPath := ""
	if a.store != nil && a.store.Root != "" {
		diagPath = filepath.Join(a.store.Root, "task-diagnostics.json")
	}
	a.diagnostics = diagnostics.NewRecorder(diagPath)
	a.corePortDraft = strconv.Itoa(a.settings.CoreServerPort)
	a.pcCore = pccore.NewServer(a.store, a.diagnostics, version.Version, a.runPCCoreDistillation)
	a.pcCore.SetProjectOpenCheck(func(projectID string) bool {
		state := a.coreState.Load()
		return state != nil && state.openProjectID == projectID
	})
	a.pcCore.SetBodyConflictHandler(func(projectID string, recovery models.BodyRecoveryPoint) {
		a.Update(func() {
			a.confirmBodyConflict(projectID, recovery)
		})
	})
	a.refreshCoreRuntime()
}

// refreshCoreRuntime publishes a thread-safe snapshot of the open project and
// the settings PC Core jobs read. It runs on the UI thread.
func (a *App) refreshCoreRuntime() {
	state := &coreRuntimeState{
		summaryModel:          strings.TrimSpace(a.settings.SummaryModel),
		worldBuildInstruction: a.settings.WorldBuildInstruction,
		inputBudgetTokens:     a.settings.InputBudgetTokens,
		reservedOutputTokens:  a.settings.ReservedOutputTokens,
		contextWindowTokens:   a.settings.ContextWindowTokens,
	}
	if a.session != nil {
		state.openProjectID = a.session.Project.ID
	}
	if prov := a.settings.ActiveProvider(); prov != nil {
		state.provider = *prov
		state.hasProvider = true
		state.apiKey = a.providerAPIKey(prov)
		if a.pcCore != nil {
			a.pcCore.SetModelName(prov.Model)
		}
	} else if a.pcCore != nil {
		a.pcCore.SetModelName("")
	}
	a.coreState.Store(state)
}

// StartPCCoreIfEnabled starts the PC Core HTTP server once the store cipher is
// initialized, so incoming requests never read or write plaintext payloads.
func (a *App) StartPCCoreIfEnabled() {
	if a.pcCore == nil || !a.settings.CoreServerEnabled {
		return
	}
	a.syncPCCoreServer()
}

type coreSyncRequest struct {
	seq       uint64
	enabled   bool
	port      int
	token     string
	bindMode  string
	modelName string
}

func (a *App) syncPCCoreServer() {
	if a.pcCore == nil {
		return
	}
	a.refreshCoreRuntime()
	req := coreSyncRequest{
		seq:      a.pcSyncSeq.Add(1),
		enabled:  a.settings.CoreServerEnabled,
		port:     a.settings.CoreServerPort,
		token:    a.settings.CoreDeviceToken,
		bindMode: a.settings.CoreBindMode,
	}
	if prov := a.settings.ActiveProvider(); prov != nil {
		req.modelName = prov.Model
	}
	core := a.pcCore
	if a.window == nil {
		a.applyCoreSync(core, req)
		return
	}
	go a.applyCoreSync(core, req)
}

func (a *App) applyCoreSync(core *pccore.Server, req coreSyncRequest) {
	a.pcSyncMu.Lock()
	defer a.pcSyncMu.Unlock()
	if core == nil || a.coreClosing.Load() || req.seq != a.pcSyncSeq.Load() {
		return
	}
	core.SetModelName(req.modelName)
	if !req.enabled {
		core.Stop()
		a.Invalidate()
		return
	}
	if err := core.Start(req.port, req.token, req.bindMode); err != nil {
		a.Update(func() {
			if a.coreClosing.Load() || req.seq != a.pcSyncSeq.Load() {
				return
			}
			a.Toast("PC Core 启动失败：" + err.Error())
			a.settings.CoreServerEnabled = false
			a.refreshCoreRuntime()
			a.Invalidate()
		})
		return
	}
	a.Invalidate()
}

// stopPCCore waits for a server stop up to timeout.
func (a *App) stopPCCore(timeout time.Duration) {
	core := a.pcCore
	if core == nil {
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.pcSyncMu.Lock()
		core.Stop()
		a.pcSyncMu.Unlock()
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
func (a *App) localInterfaceIPs() (lanIPs, tailscaleIPs []string) {
	if !a.interfaceIPsAt.IsZero() && time.Since(a.interfaceIPsAt) < interfaceIPCacheTTL {
		return a.lanIPs, a.tailscaleIPs
	}
	a.lanIPs, a.tailscaleIPs = pccore.LocalInterfaceIPs()
	a.interfaceIPsAt = time.Now()
	return a.lanIPs, a.tailscaleIPs
}

func (a *App) recordDiagnostic(ev models.DiagnosticEvent) {
	if a.diagnostics != nil {
		a.diagnostics.Record(ev)
	}
}

// confirmBodyConflict opens a confirmation dialog to preserve both
// sides when a remote BodySyncOperation conflicts with a newer local version.
func (a *App) confirmBodyConflict(projectID string, recovery models.BodyRecoveryPoint) {
	if recovery.Remote == nil {
		return
	}
	if a.confirmOpen.Peek() {
		a.Error("当前有待处理的确认弹窗，请先处理后再合并远端同步冲突")
		return
	}
	msg := fmt.Sprintf(
		"本地版本 v%d（%d 字）与远端变更 v%d（%d 字）发生冲突。\n点击「确定」将远端冲突片段附加到正文末尾以便手动合并，点击「取消」保留本机正文。",
		recovery.BaseVersion, utf8.RuneCountInString(recovery.LocalText),
		recovery.Remote.Version, utf8.RuneCountInString(recovery.Remote.Text),
	)
	marker := fmt.Sprintf("\n\n--- 远端同步冲突片段 (v%d) ---\n%s", recovery.Remote.Version, recovery.Remote.Text)
	mergeConflict := func(current string) string {
		if strings.TrimSpace(current) == "" {
			return recovery.Remote.Text
		}
		return current + marker
	}
	a.askConfirm("正文同步冲突", msg, false, func() {
		if a.session != nil && a.session.Project.ID == projectID {
			if strings.TrimSpace(a.session.Editor.String()) == "" && a.session.BodyWindow == nil {
				a.session.Editor.Edit(editor.Edit{Start: 0, End: a.session.Editor.Len(), Text: recovery.Remote.Text})
			} else {
				end := a.session.Editor.Len()
				a.session.Editor.Edit(editor.Edit{Start: end, End: end, Text: marker})
			}
			if a.session.BodyWindow == nil {
				a.session.Payload.Manuscript = a.session.Editor.String()
			}
			a.session.SaveNow(a)
			a.Toast("已合入远端冲突内容")
			return
		}
		if a.store == nil {
			return
		}
		payload, err := a.store.LoadPayload(projectID)
		if err != nil {
			a.Error("写入远端冲突片段失败：" + err.Error())
			return
		}
		paged := a.store.HasBodyPages(projectID)
		current := payload.Manuscript
		if paged {
			body, exists, err := a.store.LoadBody(projectID)
			if err != nil {
				a.Error("写入远端冲突片段失败：" + err.Error())
				return
			}
			if exists {
				current = body
			}
		}
		merged := mergeConflict(current)
		chapters := models.ScanChapters(merged)
		if err := a.store.SaveBody(projectID, merged, chapters); err != nil {
			a.Error("写入远端冲突片段失败：" + err.Error())
			return
		}
		if paged {
			payload.Manuscript = ""
		} else {
			payload.Manuscript = merged
		}
		payload.Chapters = chapters
		if err := a.store.SavePayload(projectID, payload); err != nil {
			a.Error("写入远端冲突片段失败：" + err.Error())
			return
		}
		if i := slices.IndexFunc(a.projects, func(project models.Project) bool {
			return project.ID == projectID
		}); i >= 0 {
			if updated, err := a.store.TouchProject(a.projects[i]); err == nil {
				a.projects[i] = updated
				a.projectsRev++
			}
		}
		a.Toast("已合入远端冲突内容")
	})
}

func (a *App) exportDiagnosticsReport() {
	if a.diagnostics == nil {
		a.Toast("暂无诊断记录")
		return
	}
	raw, err := a.diagnostics.ExportJSON(version.Version)
	if err != nil {
		a.Toast("诊断报告生成失败：" + err.Error())
		return
	}
	a.openFileSaveDialog("导出任务诊断报告", exportName("Diagnostics", exportStamp(), "json"), func(path string) {
		if err := store.WriteFileAtomic(path, func(w io.Writer) error {
			_, err := w.Write(raw)
			return err
		}); err != nil {
			a.Toast("诊断报告导出失败，请检查保存位置")
			return
		}
		a.Toast("任务诊断报告已导出")
	})
}

func (a *App) pcCoreCard() {
	c := ui.Current()
	running, addr := false, ""
	if a.pcCore != nil {
		running, addr = a.pcCore.Status()
	}
	statusText := "未启动"
	if running {
		statusText = "运行中 · " + addr
	}

	moduleCard(moduleHead{
		Title: "PC Core 联动",
		State: statusText,
	}, func() {
		backendLabels := []string{"在线蒸馏（当前模型）", "本地 PC Core 服务"}
		backendChoice := backendLabels[0]
		if configuredDistillBackend(a.settings) == distillBackendPCCore {
			backendChoice = backendLabels[1]
		}
		ui.Row().Style(formRowStyle).Children(func() {
			ui.Text("重型蒸馏后端").Style(
				style.FontSize(TypeUISize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
				style.Grow(1),
			)
			ui.Column().Style(style.Width(200)).Children(func() {
				settingSelect(&backendChoice, backendLabels, func() {
					nextBackend := distillBackendOnline
					if backendChoice == backendLabels[1] {
						nextBackend = distillBackendPCCore
					}
					if string(nextBackend) == a.settings.HeavyDistillationBackend {
						return
					}
					a.settings.HeavyDistillationBackend = string(nextBackend)
					a.scheduleSettingsSave()
					a.Invalidate()
				})
			})
		})
		if configuredDistillBackend(a.settings) == distillBackendPCCore && !running {
			ui.Text("本地服务未运行，重型蒸馏将回退在线模式。").Key("pc-core-backend-note").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Warning })),
				motionCollapse,
			)
		}
		divider()

		enabled := a.settings.CoreServerEnabled
		settingSwitch(&enabled, "启用局域网 / Tailscale 服务", func() {
			a.settings.CoreServerEnabled = enabled
			a.syncPCCoreServer()
			a.scheduleSettingsSave()
			a.Invalidate()
		})
		divider()

		// Bind mode & port side by side on a clean 2-column grid
		modes := []struct{ key, label string }{
			{models.CoreBindLAN, "局域网 (0.0.0.0)"},
			{models.CoreBindTailscale, "Tailscale 直连 (100.64.0.0/10)"},
			{models.CoreBindLoopback, "仅本机回环 (127.0.0.1)"},
		}
		labels := make([]string, len(modes))
		currentLabel := modes[0].label
		for i, m := range modes {
			labels[i] = m.label
			if m.key == a.settings.CoreBindMode {
				currentLabel = m.label
			}
		}
		choice := currentLabel
		ui.Row().Style(style.Width(style.Fill), style.Gap(PanelGutter), style.Align(style.Start)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Gap(Space1)).Children(func() {
				settingLabel("监听模式")
				settingSelect(&choice, labels, func() {
					for _, m := range modes {
						if m.label == choice && m.key != a.settings.CoreBindMode {
							a.settings.CoreBindMode = m.key
							a.syncPCCoreServer()
							a.scheduleSettingsSave()
							a.Invalidate()
						}
					}
				})
			})
			ui.Column().Style(style.Width(140), style.Gap(Space1)).Children(func() {
				settingLabel("端口")
				if a.corePortDraft == "" {
					a.corePortDraft = strconv.Itoa(a.settings.CoreServerPort)
				}
				settingTextInput(&a.corePortDraft, "端口", strconv.Itoa(models.DefaultCoreServerPort), false, func() {
					if v, err := strconv.Atoi(strings.TrimSpace(a.corePortDraft)); err == nil && v > 0 && v <= 65535 {
						a.settings.CoreServerPort = v
						a.scheduleSettingsSave()
					}
				})
			})
		})

		ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
			settingLabel("设备令牌（至少 32 位）")
			settingTextInput(&a.settings.CoreDeviceToken, "设备令牌", "至少 32 位设备令牌", false, func() {
				a.scheduleSettingsSave()
			})
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
				secondaryButton("生成新令牌").OnClick(func() {
					if tok, err := pccore.GenerateDeviceToken(); err == nil {
						a.settings.CoreDeviceToken = tok
						a.syncPCCoreServer()
						a.scheduleSettingsSave()
						a.Toast("已生成 48 位设备令牌")
						a.Invalidate()
					}
				})
				secondaryButton("复制令牌").OnClick(func() {
					a.copyMessageText(strings.TrimSpace(a.settings.CoreDeviceToken))
				})
				secondaryButton("应用并重启服务").OnClick(func() {
					a.syncPCCoreServer()
					a.scheduleSettingsSave()
				})
			})
			if a.settings.CoreBindMode != models.CoreBindLoopback && len(strings.TrimSpace(a.settings.CoreDeviceToken)) < pccore.MinDeviceTokenLen {
				ui.Textf("非本机回环监听需要至少 %d 位设备令牌。", pccore.MinDeviceTokenLen).Style(
					style.FontSize(TypeCaptionSize),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.Danger })),
				)
			}
		})

		lanIPs, tsIPs := a.localInterfaceIPs()
		if len(lanIPs) > 0 || len(tsIPs) > 0 {
			divider()
			if len(lanIPs) > 0 {
				lanURL := fmt.Sprintf("http://%s:%d", lanIPs[0], a.settings.CoreServerPort)
				ui.Row().Style(
					style.Width(style.Fill),
					style.MinHeight(ControlHeightRow),
					style.Gap(Space2),
					style.Align(style.Center),
				).Children(func() {
					ui.Text("局域网地址").Style(
						style.FontSize(TypeUISize),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
						style.Grow(1),
					)
					ui.Text(lanURL).Style(
						style.FontSize(TypeSmallSize),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
						style.FontFeatures("tnum"),
					)
					textAction("复制").OnClick(func() {
						a.copyMessageText(lanURL)
					})
				})
			}
			if len(tsIPs) > 0 {
				tsURL := fmt.Sprintf("http://%s:%d", tsIPs[0], a.settings.CoreServerPort)
				ui.Row().Style(
					style.Width(style.Fill),
					style.MinHeight(ControlHeightRow),
					style.Gap(Space2),
					style.Align(style.Center),
				).Children(func() {
					ui.Text("Tailscale 地址").Style(
						style.FontSize(TypeUISize),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
						style.Grow(1),
					)
					ui.Text(tsURL).Style(
						style.FontSize(TypeSmallSize),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
						style.FontFeatures("tnum"),
					)
					textAction("复制").OnClick(func() {
						a.copyMessageText(tsURL)
					})
				})
			}
		}
	})
}

func (a *App) diagnosticsCard() {
	count := 0
	if a.diagnostics != nil {
		count = a.diagnostics.Count()
	}
	moduleCard(moduleHead{
		Title: "任务诊断",
		State: fmt.Sprintf("%d 条", count),
	}, func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
			secondaryButton("导出诊断报告").OnClick(func() {
				a.exportDiagnosticsReport()
			})
			secondaryButton("清空记录").OnClick(func() {
				if a.diagnostics != nil {
					a.diagnostics.Clear()
					a.Toast("已清空诊断记录")
					a.Invalidate()
				}
			})
		})
	})
}
