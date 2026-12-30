package settingsview

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

// PCCoreBindOption is one listen mode shown in the PC Core settings card.
type PCCoreBindOption struct {
	Key   string
	Label string
}

// PCCoreAddress is a copyable HTTP endpoint discovered for the local PC Core server.
type PCCoreAddress struct {
	Label string
	URL   string
}

// PCCoreCardProps configures the pure, Props-driven PC Core settings card.
type PCCoreCardProps struct {
	Rev              *ui.Signal[uint64]
	Running          func() (bool, string)
	BackendLabels    []string
	BackendChoice    func() string
	OnBackendChange  func(label string)
	ShowFallbackNote func(running bool) bool
	Enabled          func() bool
	OnToggleEnabled  func(enabled bool)
	BindOptions      []PCCoreBindOption
	BindChoice       func() string
	OnBindModeChange func(label string)
	PortDraft        *string
	DefaultPortLabel string
	OnPortChange     func()
	Token            *string
	MinTokenLen      int
	ShowTokenWarning func() bool
	OnTokenChange    func()
	OnGenerateToken  func()
	OnCopyToken      func()
	OnApplyRestart   func()
	Addresses        func() []PCCoreAddress
	OnCopyAddress    func(url string)
}

// RenderPCCoreCard renders the PC Core runtime, listen mode, token, and LAN address card.
func RenderPCCoreCard(p PCCoreCardProps) {
	ui.Dynamic(func() {
		if p.Rev != nil {
			p.Rev.Get()
		}
		running, addr := false, ""
		if p.Running != nil {
			running, addr = p.Running()
		}
		statusText := "未启动"
		if running {
			statusText = "运行中（" + addr + "）"
		}
		ModuleCard(ModuleHead{
			Title: "PC Core 联动",
			State: statusText,
		}, func() {
			pcCoreBackendRow(p, running)
			kit.HairlineRule()

			enabled := p.Enabled != nil && p.Enabled()
			Switch(&enabled, "启用局域网 / Tailscale 服务", func() {
				if p.OnToggleEnabled != nil {
					p.OnToggleEnabled(enabled)
				}
			})
			kit.HairlineRule()

			pcCoreBindPortRow(p)
			pcCoreTokenSection(p)
			pcCoreAddressRows(p)
		})
	})
}

func pcCoreBackendRow(p PCCoreCardProps, running bool) {
	ctx := ui.Current()
	choice := ""
	if p.BackendChoice != nil {
		choice = p.BackendChoice()
	}
	if choice == "" && len(p.BackendLabels) > 0 {
		choice = p.BackendLabels[0]
	}
	ui.Row().Style(kit.FormRowStyle).Children(func() {
		ui.Text("重型蒸馏后端").Style(
			style.FontSize(design.TypeUISize),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Ink })),
			style.Grow(1),
		)
		ui.Column().Style(style.Width(200)).Children(func() {
			Select(&choice, p.BackendLabels, func() {
				if p.OnBackendChange != nil {
					p.OnBackendChange(choice)
				}
			})
		})
	})
	if p.ShowFallbackNote != nil && p.ShowFallbackNote(running) {
		ui.Text("本地服务未运行，重型蒸馏将回退在线模式。").Key("pc-core-backend-note").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Warning })),
			kit.MotionCollapse,
		)
	}
}

func pcCoreBindPortRow(p PCCoreCardProps) {
	labels := make([]string, len(p.BindOptions))
	for i, option := range p.BindOptions {
		labels[i] = option.Label
	}
	choice := ""
	if p.BindChoice != nil {
		choice = p.BindChoice()
	}
	if choice == "" && len(labels) > 0 {
		choice = labels[0]
	} else if !slices.Contains(labels, choice) && len(labels) > 0 {
		choice = labels[0]
	}
	portDraft := p.PortDraft
	if portDraft == nil {
		portDraft = new(string)
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space6), style.Align(style.Start)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Gap(design.Space1)).Children(func() {
			Label("监听模式")
			Select(&choice, labels, func() {
				if p.OnBindModeChange != nil {
					p.OnBindModeChange(choice)
				}
			})
		})
		ui.Column().Style(style.Width(140), style.Gap(design.Space1)).Children(func() {
			Label("端口")
			TextInput(portDraft, "端口", p.DefaultPortLabel, false, func() {
				if p.OnPortChange != nil {
					p.OnPortChange()
				}
			})
		})
	})
}

func pcCoreTokenSection(p PCCoreCardProps) {
	ctx := ui.Current()
	token := p.Token
	if token == nil {
		token = new(string)
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		Label("设备令牌（至少 32 位）")
		TextInput(token, "设备令牌", "至少 32 位设备令牌", false, func() {
			if p.OnTokenChange != nil {
				p.OnTokenChange()
			}
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
			kit.SecondaryButton("生成新令牌").OnClick(func() {
				if p.OnGenerateToken != nil {
					p.OnGenerateToken()
				}
			})
			kit.SecondaryButton("复制令牌").OnClick(func() {
				if p.OnCopyToken != nil {
					p.OnCopyToken()
				}
			})
			kit.SecondaryButton("应用并重启服务").OnClick(func() {
				if p.OnApplyRestart != nil {
					p.OnApplyRestart()
				}
			})
		})
		if p.ShowTokenWarning != nil && p.ShowTokenWarning() {
			ui.Textf("非本机回环监听需要至少 %d 位设备令牌。", p.MinTokenLen).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Danger })),
			)
		}
	})
}

func pcCoreAddressRows(p PCCoreCardProps) {
	if p.Addresses == nil {
		return
	}
	addresses := p.Addresses()
	if len(addresses) == 0 {
		return
	}
	kit.HairlineRule()
	for _, address := range addresses {
		pcCoreAddressRow(address.Label, address.URL, p.OnCopyAddress)
	}
}

func pcCoreAddressRow(label, url string, onCopy func(string)) {
	ctx := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.MinHeight(design.ControlHeightRow),
		style.Gap(design.Space2),
		style.Align(style.Center),
	).Children(func() {
		ui.Text(label).Style(
			style.FontSize(design.TypeUISize),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Ink })),
			style.Grow(1),
		)
		ui.Text(url).Style(
			style.FontSize(design.TypeSmallSize),
			style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
			style.FontFeatures("tnum"),
		)
		kit.TextAction("复制").OnClick(func() {
			if onCopy != nil {
				onCopy(url)
			}
		})
	})
}

// DiagnosticsCardProps configures the task diagnostics settings card.
type DiagnosticsCardProps struct {
	Rev      *ui.Signal[uint64]
	Count    func() int
	OnExport func()
	OnClear  func()
}

// RenderDiagnosticsCard renders the diagnostics count, export, and clear card.
func RenderDiagnosticsCard(p DiagnosticsCardProps) {
	ui.Dynamic(func() {
		if p.Rev != nil {
			p.Rev.Get()
		}
		count := 0
		if p.Count != nil {
			count = p.Count()
		}
		ModuleCard(ModuleHead{
			Title: "任务诊断",
			State: fmt.Sprintf("%d 条", count),
		}, func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
				kit.SecondaryButton("导出诊断报告").OnClick(func() {
					if p.OnExport != nil {
						p.OnExport()
					}
				})
				kit.SecondaryButton("清空记录").OnClick(func() {
					if p.OnClear != nil {
						p.OnClear()
					}
				})
			})
		})
	})
}
