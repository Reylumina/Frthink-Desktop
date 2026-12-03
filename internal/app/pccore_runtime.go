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
	if prov := a.settings.ActiveProvider(); prov != nil {
		a.pcCore.SetModelName(prov.Model)
	}
	if a.settings.CoreServerEnabled {
		_ = a.pcCore.Start(a.settings.CoreServerPort, a.settings.CoreDeviceToken, a.settings.CoreBindMode)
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
	a.openFileSaveDialog("导出任务诊断报告", "Frthink-任务诊断.json", func(path string) {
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
		Title: "PC Core 连接与重型蒸馏",
		Hint:  "供 Android v0.8.227 通过局域网或 Tailscale 直连本机执行重型蒸馏与正文同步。",
	}, func() {
		settingsValueRow(c, "服务状态", statusText)
		divider(c)

		enabled := a.settings.CoreServerEnabled
		if compactSwitchRow(c, &enabled, "启用 PC Core HTTP 服务") {
			a.settings.CoreServerEnabled = enabled
			a.syncPCCoreServer()
			a.scheduleSettingsSave()
		}
		divider(c)

		// Bind mode selector
		modes := []struct{ key, label string }{
			{"lan", "局域网 (0.0.0.0)"},
			{"tailscale", "Tailscale 直连 (100.64.0.0/10)"},
			{"loopback", "仅本机回环 (127.0.0.1)"},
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
		ui.Row(c).FillWidth().MinHeight(ControlHeightRow).Gap(Space3).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "监听模式").FontSize(TypeUISize).TextColor(p.Ink).Grow(1)
			ui.Column(c).Width(220).Children(func() {
				settingSelect(c, &choice, labels)
			})
		})
		for _, m := range modes {
			if m.label == choice && m.key != a.settings.CoreBindMode {
				a.settings.CoreBindMode = m.key
				a.syncPCCoreServer()
				a.scheduleSettingsSave()
			}
		}
		divider(c)

		// Port & Token
		ui.Row(c).FillWidth().Gap(Space3).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "端口").FontSize(TypeUISize).TextColor(p.Ink).Width(80)
			if a.corePortDraft == "" {
				a.corePortDraft = strconv.Itoa(a.settings.CoreServerPort)
			}
			prevPort := a.corePortDraft
			settingTextInput(c, &a.corePortDraft, "端口", "8765", false)
			if a.corePortDraft != prevPort {
				if v, err := strconv.Atoi(strings.TrimSpace(a.corePortDraft)); err == nil && v > 0 && v <= 65535 {
					a.settings.CoreServerPort = v
					a.scheduleSettingsSave()
				}
			}
		})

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
			if a.settings.CoreBindMode != "loopback" && len(strings.TrimSpace(a.settings.CoreDeviceToken)) < pccore.MinDeviceTokenLen {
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
		Hint:  "记录生成、蒸馏与同步阶段耗时与错误，可导出 Frthink-任务诊断.json。",
	}, func() {
		settingsValueRow(c, "已记录事件", fmt.Sprintf("%d 条", count))
		divider(c)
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
	p := deskPalette(c.Theme())
	changed := false
	ui.Row(c).FillWidth().MinHeight(ControlHeightRow).Padding(0, Space2).Gap(Space3).
		AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(TypeUISize).TextColor(p.Ink).Grow(1)
		if compactSwitch(c, value, label).Clicked() {
			changed = true
		}
	})
	return changed
}
