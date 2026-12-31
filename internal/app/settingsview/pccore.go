package settingsview

import (
	"fmt"
	"slices"
	"strings"
	"time"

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

// RemoteTaskItem is a plain view-model entry for one remote managed translation task.
type RemoteTaskItem struct {
	ID        string
	ProjectID string
	Model     string
	Status    string
	Completed int
	Total     int
	Error     string
}

// RemoteLANProfileItem is a plain view-model entry for one saved LAN endpoint.
type RemoteLANProfileItem struct {
	ID          string
	Name        string
	BaseURL     string
	LauncherURL string
	Active      bool
}

// PCCoreCardProps configures the pure, Props-driven PC Core settings card.
type PCCoreCardProps struct {
	Running               bool
	RunningAddr           string
	BackendLabels         []string
	BackendChoice         string
	OnBackendChange       func(label string)
	ShowFallbackNote      bool
	Enabled               bool
	OnToggleEnabled       func(enabled bool)
	BindOptions           []PCCoreBindOption
	BindChoice            string
	OnBindModeChange      func(label string)
	PortDraft             *string
	DefaultPortLabel      string
	OnPortChange          func()
	Token                 *string
	MinTokenLen           int
	ShowTokenWarning      bool
	OnTokenChange         func()
	OnGenerateToken       func()
	OnCopyToken           func()
	OnApplyRestart        func()
	Addresses             []PCCoreAddress
	OnCopyAddress         func(url string)
	RemoteURL             *string
	RemoteToken           *string
	RemoteStatus          string
	RemoteError           string
	RemoteBusy            bool
	RemoteMode            string
	OnRemoteModeChange    func(mode string)
	RemoteLANProfiles     []RemoteLANProfileItem
	OnRemoteSelectLAN     func(id string)
	OnRemoteAddLAN        func()
	OnRemoteDeleteLAN     func(id string)
	RemoteTailscaleURL    *string
	RemoteRelayURL        *string
	RemoteLauncherURL     *string
	RemoteModels          []string
	RemoteTasks           []RemoteTaskItem
	OnRemoteSave          func()
	OnRemoteTest          func()
	OnRemoteRefreshModels func()
	OnRemoteCopyModel     func(modelID string)
	OnRemoteRefreshTasks  func()
	OnRemotePauseTask     func(id string)
	OnRemoteResumeTask    func(id string)
	OnDeleteRemoteTask    func(id string)
}

// RenderPCCoreCard renders the PC Core runtime, listen mode, token, and LAN address card.
func RenderPCCoreCard(p PCCoreCardProps) {
	statusText := "未启动"
	if p.Running {
		statusText = "运行中（" + p.RunningAddr + "）"
	}
	ModuleCard(ModuleHead{
		Title: "PC Core 联动",
		State: statusText,
	}, func() {
		pcCoreBackendRow(p)
		kit.HairlineRule()

		enabled := p.Enabled
		Switch(&enabled, "启用局域网 / Tailscale 服务", func() {
			if p.OnToggleEnabled != nil {
				p.OnToggleEnabled(enabled)
			}
		})
		kit.HairlineRule()

		pcCoreBindPortRow(p)
		pcCoreTokenSection(p)
		pcCoreAddressRows(p)
		kit.HairlineRule()
		pcCoreRemoteSection(p)
	})
}

func pcCoreBackendRow(p PCCoreCardProps) {
	ctx := ui.Current()
	choice := p.BackendChoice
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
	if p.ShowFallbackNote {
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
	choice := p.BindChoice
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
		if p.ShowTokenWarning {
			ui.Textf("非本机回环监听需要至少 %d 位设备令牌。", p.MinTokenLen).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Danger })),
			)
		}
	})
}

func pcCoreAddressRows(p PCCoreCardProps) {
	if len(p.Addresses) == 0 {
		return
	}
	kit.HairlineRule()
	for _, address := range p.Addresses {
		pcCoreAddressRow(address.Label, address.URL, p.OnCopyAddress)
	}
}

func pcCoreRemoteSection(p PCCoreCardProps) {
	ctx := ui.Current()
	remoteURL := p.RemoteURL
	if remoteURL == nil {
		remoteURL = new(string)
	}
	remoteToken := p.RemoteToken
	if remoteToken == nil {
		remoteToken = new(string)
	}
	mode := strings.ToLower(strings.TrimSpace(p.RemoteMode))
	if mode != "tailscale" && mode != "remote" {
		mode = "lan"
	}
	modes := []struct{ key, label string }{
		{"lan", "局域网"},
		{"tailscale", "Tailscale"},
		{"remote", "中继"},
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space3)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text("连接远端 PC Core").Style(
				style.FontSize(design.TypeUISize),
				style.FontWeight(600),
				kit.TextInk(),
				style.Grow(1),
			)
			if p.RemoteStatus != "" {
				kit.StatusPill(p.RemoteStatus, kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Success }))
			}
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			for _, m := range modes {
				btn := kit.SecondaryButton(m.label)
				if m.key == mode {
					btn = kit.PrimaryButton(m.label)
				}
				key := m.key
				btn.OnClick(func() {
					if p.OnRemoteModeChange != nil {
						p.OnRemoteModeChange(key)
					}
				})
			}
		})
		switch mode {
		case "tailscale":
			tsURL := p.RemoteTailscaleURL
			if tsURL == nil {
				tsURL = remoteURL
			}
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
				Label("Tailscale 地址")
				TextInput(tsURL, "Tailscale 地址", "http://100.x.y.z:19888", false)
			})
		case "remote":
			relayURL := p.RemoteRelayURL
			if relayURL == nil {
				relayURL = remoteURL
			}
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
				Label("中继地址")
				TextInput(relayURL, "中继地址", "https://core.example.com", false)
			})
		default:
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
				Label("远端地址（URL）")
				TextInput(remoteURL, "远端地址（URL）", "http://192.168.1.10:19888", false)
			})
			pcCoreRemoteLANProfiles(p)
		}
		if p.RemoteLauncherURL != nil {
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
				Label("Launcher 地址（可选）")
				TextInput(p.RemoteLauncherURL, "Launcher 地址（可选）", "http://192.168.1.10:19889", false)
			})
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
			Label("访问令牌（Token）")
			TextInput(remoteToken, "访问令牌（Token）", "远端设备令牌", true)
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Wrap(true)).Children(func() {
			kit.SecondaryButton("保存连接").Disabled(p.RemoteBusy).OnClick(func() {
				if p.OnRemoteSave != nil {
					p.OnRemoteSave()
				}
			})
			kit.SecondaryButton("测试连接").Disabled(p.RemoteBusy).OnClick(func() {
				if p.OnRemoteTest != nil {
					p.OnRemoteTest()
				}
			})
			kit.SecondaryButton("刷新本地模型").Disabled(p.RemoteBusy).OnClick(func() {
				if p.OnRemoteRefreshModels != nil {
					p.OnRemoteRefreshModels()
				}
			})
			kit.SecondaryButton("刷新托管任务").Disabled(p.RemoteBusy).OnClick(func() {
				if p.OnRemoteRefreshTasks != nil {
					p.OnRemoteRefreshTasks()
				}
			})
		})
		if p.RemoteError != "" {
			ui.Text(p.RemoteError).Style(
				style.FontSize(design.TypeCaptionSize),
				kit.TextDanger(),
			)
		}
		if len(p.RemoteModels) > 0 {
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
				Label(fmt.Sprintf("已发现本地模型（%d）", len(p.RemoteModels)))
				for _, modelID := range p.RemoteModels {
					id := modelID
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
						ui.Text(id).Style(
							style.FontSize(design.TypeSmallSize),
							kit.TextInk(),
							style.Grow(1),
							style.MaxLines(1),
						)
						kit.TextAction("复制模型").OnClick(func() {
							if p.OnRemoteCopyModel != nil {
								p.OnRemoteCopyModel(id)
							}
						})
					})
				}
			})
		}
		if len(p.RemoteTasks) > 0 {
			ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
				Label(fmt.Sprintf("远端托管任务（%d）", len(p.RemoteTasks)))
				for _, task := range p.RemoteTasks {
					pcCoreRemoteTaskRow(task, p.RemoteBusy, p.OnRemotePauseTask, p.OnRemoteResumeTask, p.OnDeleteRemoteTask)
				}
			})
		}
	})
}

func pcCoreRemoteLANProfiles(p PCCoreCardProps) {
	if len(p.RemoteLANProfiles) == 0 && p.OnRemoteAddLAN == nil {
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text("局域网地址组").Style(style.FontSize(design.TypeCaptionSize), kit.TextMuted(), style.Grow(1))
			if p.OnRemoteAddLAN != nil {
				kit.TextAction("添加地址").OnClick(func() {
					p.OnRemoteAddLAN()
				})
			}
		})
		for _, prof := range p.RemoteLANProfiles {
			id := prof.ID
			label := strings.TrimSpace(prof.Name)
			if label == "" {
				label = prof.BaseURL
			}
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
				ui.Text(label).Style(style.FontSize(design.TypeSmallSize), kit.TextInk(), style.MaxLines(1))
				ui.Text(prof.BaseURL).Style(
					style.FontSize(design.TypeCaptionSize),
					kit.TextMuted(),
					style.FontFeatures("tnum"),
					style.MaxLines(1),
					style.Grow(1),
				)
				if prof.Active {
					kit.StatusBadge("当前", kit.StatusSuccess)
				} else if p.OnRemoteSelectLAN != nil {
					kit.TextAction("选用").OnClick(func() {
						p.OnRemoteSelectLAN(id)
					})
				}
				if p.OnRemoteDeleteLAN != nil {
					kit.TextAction("删除地址").OnClick(func() {
						p.OnRemoteDeleteLAN(id)
					})
				}
			})
		}
	})
}

func pcCoreRemoteTaskRow(task RemoteTaskItem, busy bool, onPause, onResume, onDelete func(string)) {
	shortID := task.ID
	if len(shortID) > 10 {
		shortID = shortID[:10]
	}
	status := strings.ToLower(strings.TrimSpace(task.Status))
	tone := kit.StatusNeutral
	switch status {
	case "completed", "done":
		tone = kit.StatusSuccess
	case "failed", "error":
		tone = kit.StatusDanger
	case "paused":
		tone = kit.StatusWarning
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text(shortID).Style(style.FontSize(design.TypeSmallSize), kit.TextInk(), style.FontFeatures("tnum"))
			kit.StatusBadge(cmpStatusLabel(task.Status), tone)
			ui.Textf("%d/%d", task.Completed, task.Total).Style(
				style.FontSize(design.TypeCaptionSize),
				kit.TextMuted(),
				style.FontFeatures("tnum"),
				style.Grow(1),
			)
			switch status {
			case "paused":
				kit.TextAction("继续").Disabled(busy).OnClick(func() {
					if onResume != nil {
						onResume(task.ID)
					}
				})
			case "running", "queued", "pending", "starting":
				kit.TextAction("暂停").Disabled(busy).OnClick(func() {
					if onPause != nil {
						onPause(task.ID)
					}
				})
			}
			kit.TextAction("删除").OnClick(func() {
				if onDelete != nil {
					onDelete(task.ID)
				}
			})
		})
		if task.Error != "" {
			ui.Text(task.Error).Style(style.FontSize(design.TypeCaptionSize), kit.TextDanger(), style.MaxLines(2))
		}
	})
}

func cmpStatusLabel(status string) string {
	s := strings.TrimSpace(status)
	if s == "" {
		return "unknown"
	}
	return s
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

// DiagnosticItem is a plain view-model entry shown inside the diagnostics list.
type DiagnosticItem struct {
	Timestamp       int64
	Operation       string
	Stage           string
	Model           string
	Result          string
	FailureCategory string
	ElapsedMs       int64
	ErrorDetail     string
}

// DiagnosticsCardProps configures the task diagnostics settings card.
type DiagnosticsCardProps struct {
	Rev         *ui.Signal[uint64]
	Expanded    *ui.Signal[bool]
	Count       func() int
	Events      func() []DiagnosticItem
	OnCopyError func(text string)
	OnExport    func()
	OnClear     func()
}

// RenderDiagnosticsCard renders the diagnostics count, export, clear, and
// collapsible recent-events viewer card.
func RenderDiagnosticsCard(p DiagnosticsCardProps) {
	expanded := p.Expanded
	if expanded == nil {
		expanded = ui.NewSignal(false)
	}
	ui.Dynamic(func() {
		if p.Rev != nil {
			p.Rev.Get()
		}
		isOpen := expanded.Get()
		count := 0
		if p.Count != nil {
			count = p.Count()
		}
		toggleLabel := "查看记录"
		if isOpen {
			toggleLabel = "收起记录"
		}
		ModuleCard(ModuleHead{
			Title: "任务诊断",
			State: fmt.Sprintf("%d 条", count),
		}, func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Wrap(true)).Children(func() {
				kit.SecondaryButton(toggleLabel).OnClick(func() {
					expanded.Set(!expanded.Peek())
				})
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
			if !isOpen {
				return
			}
			kit.HairlineRule()
			var events []DiagnosticItem
			if p.Events != nil {
				events = p.Events()
			}
			if len(events) == 0 {
				ui.Text("暂无诊断记录").Style(
					style.FontSize(design.TypeCaptionSize),
					kit.TextTertiary(),
				)
				return
			}
			ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(
				style.Width(style.Fill),
				style.MaxHeight(320),
			).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
					for _, ev := range events {
						renderDiagnosticEventRow(ev, p.OnCopyError)
					}
				})
			})
		})
	})
}

func renderDiagnosticEventRow(ev DiagnosticItem, onCopyError func(string)) {
	c := ui.Current()
	tsText := "--:--:--"
	if ev.Timestamp > 0 {
		tsText = time.UnixMilli(ev.Timestamp).Format("01-02 15:04:05")
	}
	opTitle := strings.TrimSpace(ev.Operation)
	if opTitle == "" {
		opTitle = "未命名操作"
	}
	if stage := strings.TrimSpace(ev.Stage); stage != "" {
		opTitle += " · " + stage
	}
	result := strings.TrimSpace(ev.Result)
	if result == "" {
		result = "unknown"
	}
	tone := kit.StatusNeutral
	lowerRes := strings.ToLower(result)
	hasError := ev.ErrorDetail != "" || strings.Contains(lowerRes, "fail") || strings.Contains(lowerRes, "error")
	switch {
	case strings.Contains(lowerRes, "ok") || strings.Contains(lowerRes, "success") || strings.Contains(lowerRes, "complete"):
		tone = kit.StatusSuccess
	case hasError:
		tone = kit.StatusDanger
	case strings.Contains(lowerRes, "cancel"):
		tone = kit.StatusWarning
	}
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space3),
		style.Radius(design.RadiusTight),
		style.Gap(4),
		kit.DeskStyle(c, func(pal design.Palette) style.Attr {
			return style.Of(
				style.Background(pal.Field),
				style.BorderWidth(1),
				style.BorderColor(pal.Rule),
			)
		}),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text(tsText).Style(
				style.FontSize(design.TypeCaptionSize),
				kit.TextTertiary(),
				style.FontFeatures("tnum"),
				style.NoShrink(true),
			)
			ui.Text(opTitle).Style(
				style.FontSize(design.TypeSmallSize),
				style.FontWeight(500),
				kit.TextInk(),
				style.MaxLines(1),
				style.Grow(1),
			)
			if model := strings.TrimSpace(ev.Model); model != "" {
				ui.Text(model).Style(
					style.FontSize(design.TypeCaptionSize),
					kit.TextMuted(),
					style.MaxLines(1),
				)
			}
			kit.StatusBadge(result, tone)
			if ev.FailureCategory != "" {
				kit.StatusBadge(ev.FailureCategory, kit.StatusWarning)
			}
			ui.Text(fmt.Sprintf("%d ms", ev.ElapsedMs)).Style(
				style.FontSize(design.TypeCaptionSize),
				kit.TextTertiary(),
				style.FontFeatures("tnum"),
				style.NoShrink(true),
			)
		})
		if ev.ErrorDetail != "" || hasError {
			detail := ev.ErrorDetail
			if detail == "" {
				detail = ev.FailureCategory
			}
			if detail == "" {
				detail = result
			}
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
				ui.Text(detail).Style(
					style.FontSize(design.TypeCaptionSize),
					kit.TextDanger(),
					style.MaxLines(2),
					style.Grow(1),
				)
				if onCopyError != nil {
					kit.TextAction("复制报错").OnClick(func() {
						onCopyError(detail)
					})
				}
			})
		}
	})
}
