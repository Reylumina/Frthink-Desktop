package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/diagnostics"
	"frthink/internal/core/models"
	"frthink/internal/core/pccore"
	"frthink/internal/version"
)

func (a *App) initPCCoreAndDiagnostics() {
	diagPath := ""
	if a.store != nil && a.store.Root != "" {
		diagPath = filepath.Join(a.store.Root, "task-diagnostics.json")
	}
	a.diagnostics = diagnostics.NewRecorder(diagPath)
	a.corePortDraft = strconv.Itoa(a.settings.CoreServerPort)
	a.pcCore = pccore.NewServer(a.store, a.diagnostics, version.Version, a.runPCCoreDistillation)
	a.pcCore.SetProjectOpenCheck(func(projectID string) bool {
		open := false
		a.runOnUI(func() {
			open = a.session != nil && a.session.Project.ID == projectID
		})
		return open
	})
	a.pcCore.SetBodyConflictHandler(func(projectID string, recovery models.BodyRecoveryPoint) {
		a.Update(func() {
			a.promptBodyConflictResolution(projectID, recovery)
		})
	})
	if prov := a.settings.ActiveProvider(); prov != nil {
		a.pcCore.SetModelName(prov.Model)
	}
}

// StartPCCoreIfEnabled starts the PC Core HTTP server once the store cipher is
// initialized, so incoming requests never read or write plaintext payloads.
func (a *App) StartPCCoreIfEnabled() {
	if a.pcCore == nil || !a.settings.CoreServerEnabled {
		return
	}
	if err := a.pcCore.Start(a.settings.CoreServerPort, a.settings.CoreDeviceToken, a.settings.CoreBindMode); err != nil {
		a.Toast("PC Core 启动失败：" + err.Error())
		a.settings.CoreServerEnabled = false
	}
}

func (a *App) syncPCCoreServer() {
	if a.pcCore == nil {
		return
	}
	if prov := a.settings.ActiveProvider(); prov != nil {
		a.pcCore.SetModelName(prov.Model)
	}
	if !a.settings.CoreServerEnabled {
		a.pcCore.Stop()
		return
	}
	if err := a.pcCore.Start(a.settings.CoreServerPort, a.settings.CoreDeviceToken, a.settings.CoreBindMode); err != nil {
		a.Toast("PC Core 启动失败：" + err.Error())
		a.settings.CoreServerEnabled = false
	}
}

func (a *App) recordDiagnostic(ev models.DiagnosticEvent) {
	if a.diagnostics != nil {
		a.diagnostics.Record(ev)
	}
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
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			a.Toast("诊断报告导出失败，请检查保存位置")
			return
		}
		a.Toast("任务诊断报告已导出")
	})
}

func (a *App) pcCoreCard(c *ui.Context) {
	p := deskPalette(c.Theme())
	running, addr := false, ""
	if a.pcCore != nil {
		running, addr = a.pcCore.Status()
	}
	statusText := "未启动"
	if running {
		statusText = "运行中 · " + addr
	}

	moduleCard(c, moduleHead{
		Title: "PC Core 联动",
		State: statusText,
	}, func() {
		backendLabels := []string{"在线蒸馏（当前模型）", "本地 PC Core 服务"}
		backendChoice := backendLabels[0]
		if a.settings.HeavyDistillationBackend == "pc_core" {
			backendChoice = backendLabels[1]
		}
		ui.Row(c).FillWidth().MinHeight(ControlHeightRow).Gap(Space3).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "重型蒸馏后端").FontSize(TypeUISize).TextColor(p.Ink).Grow(1)
			ui.Column(c).Width(200).Children(func() {
				settingSelect(c, &backendChoice, backendLabels)
			})
		})
		nextBackend := "online"
		if backendChoice == backendLabels[1] {
			nextBackend = "pc_core"
		}
		if nextBackend == "pc_core" && !running {
			ui.Text(c, "本地服务未运行，重型蒸馏将回退在线模式。").Key("pc-core-backend-note").
				FontSize(TypeCaptionSize).TextColor(p.Warning).Transition(motionCollapse)
		}
		if nextBackend != a.settings.HeavyDistillationBackend && (a.settings.HeavyDistillationBackend != "" || nextBackend != "online") {
			a.settings.HeavyDistillationBackend = nextBackend
			a.scheduleSettingsSave()
		}
		divider(c)

		enabled := a.settings.CoreServerEnabled
		if compactSwitchRow(c, &enabled, "启用局域网 / Tailscale 服务") {
			a.settings.CoreServerEnabled = enabled
			a.syncPCCoreServer()
			a.scheduleSettingsSave()
		}
		divider(c)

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
		ui.Row(c).FillWidth().Gap(PanelGutter).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Grow(1).Gap(Space1).Children(func() {
				settingLabel(c, "监听模式")
				settingSelect(c, &choice, labels)
			})
			ui.Column(c).Width(140).Gap(Space1).Children(func() {
				settingLabel(c, "端口")
				if a.corePortDraft == "" {
					a.corePortDraft = strconv.Itoa(a.settings.CoreServerPort)
				}
				prevPort := a.corePortDraft
				settingTextInput(c, &a.corePortDraft, "端口", strconv.Itoa(models.DefaultCoreServerPort), false)
				if a.corePortDraft != prevPort {
					if v, err := strconv.Atoi(strings.TrimSpace(a.corePortDraft)); err == nil && v > 0 && v <= 65535 {
						a.settings.CoreServerPort = v
						a.scheduleSettingsSave()
					}
				}
			})
		})
		for _, m := range modes {
			if m.label == choice && m.key != a.settings.CoreBindMode {
				a.settings.CoreBindMode = m.key
				a.syncPCCoreServer()
				a.scheduleSettingsSave()
			}
		}

		ui.Column(c).FillWidth().Gap(Space2).Children(func() {
			settingLabel(c, "设备令牌（至少 32 位）")
			prevTok := a.settings.CoreDeviceToken
			settingTextInput(c, &a.settings.CoreDeviceToken, "设备令牌", "至少 32 位设备令牌", false)
			if a.settings.CoreDeviceToken != prevTok {
				a.scheduleSettingsSave()
			}
			ui.Row(c).FillWidth().Gap(Space2).Children(func() {
				if secondaryButton(c, "生成新令牌").Clicked() {
					if tok, err := pccore.GenerateDeviceToken(); err == nil {
						a.settings.CoreDeviceToken = tok
						a.syncPCCoreServer()
						a.scheduleSettingsSave()
						a.Toast("已生成 48 位设备令牌")
					}
				}
				if secondaryButton(c, "复制令牌").Clicked() {
					a.copyMessageText(strings.TrimSpace(a.settings.CoreDeviceToken))
				}
				if secondaryButton(c, "应用并重启服务").Clicked() {
					a.syncPCCoreServer()
					a.scheduleSettingsSave()
				}
			})
			if a.settings.CoreBindMode != models.CoreBindLoopback && len(strings.TrimSpace(a.settings.CoreDeviceToken)) < pccore.MinDeviceTokenLen {
				ui.Text(c, fmt.Sprintf("非本机回环监听需要至少 %d 位设备令牌。", pccore.MinDeviceTokenLen)).
					FontSize(TypeCaptionSize).TextColor(p.Danger)
			}
		})

		lanIPs, tsIPs := pccore.LocalInterfaceIPs()
		if len(lanIPs) > 0 || len(tsIPs) > 0 {
			divider(c)
			if len(lanIPs) > 0 {
				lanURL := fmt.Sprintf("http://%s:%d", lanIPs[0], a.settings.CoreServerPort)
				ui.Row(c).FillWidth().MinHeight(ControlHeightRow).Gap(Space2).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "局域网地址").FontSize(TypeUISize).TextColor(p.Ink).Grow(1)
					ui.Text(c, lanURL).FontSize(TypeSmallSize).TextColor(p.InkMuted).FontFeatures("tnum")
					if textAction(c, "复制").Clicked() {
						a.copyMessageText(lanURL)
					}
				})
			}
			if len(tsIPs) > 0 {
				tsURL := fmt.Sprintf("http://%s:%d", tsIPs[0], a.settings.CoreServerPort)
				ui.Row(c).FillWidth().MinHeight(ControlHeightRow).Gap(Space2).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "Tailscale 地址").FontSize(TypeUISize).TextColor(p.Ink).Grow(1)
					ui.Text(c, tsURL).FontSize(TypeSmallSize).TextColor(p.InkMuted).FontFeatures("tnum")
					if textAction(c, "复制").Clicked() {
						a.copyMessageText(tsURL)
					}
				})
			}
		}
	})
}

func (a *App) diagnosticsCard(c *ui.Context) {
	count := 0
	if a.diagnostics != nil {
		count = len(a.diagnostics.Events())
	}
	moduleCard(c, moduleHead{
		Title: "任务诊断",
		State: fmt.Sprintf("%d 条", count),
	}, func() {
		ui.Row(c).FillWidth().Gap(Space2).Children(func() {
			if secondaryButton(c, "导出诊断报告").Clicked() {
				a.exportDiagnosticsReport()
			}
			if secondaryButton(c, "清空记录").Clicked() && a.diagnostics != nil {
				a.diagnostics.Clear()
				a.Toast("已清空诊断记录")
			}
		})
	})
}

func compactSwitchRow(c *ui.Context, value *bool, label string) bool {
	return settingSwitch(c, value, label).Clicked()
}
