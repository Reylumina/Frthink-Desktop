package settingsview

import (
	"cmp"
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
	Running            bool
	RunningAddr        string
	BackendLabels      []string
	BackendChoice      string
	ShowFallbackNote   bool
	Enabled            bool
	BindOptions        []PCCoreBindOption
	BindChoice         string
	PortDraft          *string
	DefaultPortLabel   string
	Token              *string
	MinTokenLen        int
	ShowTokenWarning   bool
	Addresses          []PCCoreAddress
	RemoteURL          *string
	RemoteToken        *string
	RemoteStatus       string
	RemoteError        string
	RemoteBusy         bool
	RemoteMode         string
	RemoteLANProfiles  []RemoteLANProfileItem
	RemoteTailscaleURL *string
	RemoteRelayURL     *string
	RemoteLauncherURL  *string
	RemoteModels       []string
	RemoteTasks        []RemoteTaskItem
	LocalActions       PCCoreLocalActions
	RemoteActions      PCCoreRemoteActions
	RemoteTaskActions  PCCoreRemoteTaskActions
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
			if p.LocalActions != nil {
				p.LocalActions.SetServerEnabled(enabled)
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
				if p.LocalActions != nil {
					p.LocalActions.ChangeDistillBackend(choice)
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
				if p.LocalActions != nil {
					p.LocalActions.ChangeBindMode(choice)
				}
			})
		})
		ui.Column().Style(style.Width(140), style.Gap(design.Space1)).Children(func() {
			Label("端口")
			TextInput(portDraft, "端口", p.DefaultPortLabel, false, func() {
				if p.LocalActions != nil {
					p.LocalActions.CommitPort()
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
			if p.LocalActions != nil {
				p.LocalActions.CommitToken()
			}
		})
		pcCoreTokenButtons(p.LocalActions)
		if p.ShowTokenWarning {
			pcCoreTokenWarning(ctx, p.MinTokenLen)
		}
	})
}

func pcCoreTokenButtons(actions PCCoreLocalActions) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		kit.SecondaryButton("生成新令牌").OnClick(func() {
			if actions != nil {
				actions.GenerateToken()
			}
		})
		kit.SecondaryButton("复制令牌").OnClick(func() {
			if actions != nil {
				actions.CopyToken()
			}
		})
		kit.SecondaryButton("应用并重启服务").OnClick(func() {
			if actions != nil {
				actions.ApplyRestart()
			}
		})
	})
}

func pcCoreTokenWarning(ctx *ui.Context, minTokenLen int) {
	ui.Textf("非本机回环监听需要至少 %d 位设备令牌。", minTokenLen).Style(
		style.FontSize(design.TypeCaptionSize),
		style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Danger })),
	)
}

func pcCoreAddressRows(p PCCoreCardProps) {
	if len(p.Addresses) == 0 {
		return
	}
	kit.HairlineRule()
	for _, address := range p.Addresses {
		pcCoreAddressRow(address.Label, address.URL, p.LocalActions)
	}
}

func pcCoreAddressRow(label, url string, actions PCCoreLocalActions) {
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
			if actions != nil {
				actions.CopyAddress(url)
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
	Rev      *ui.Signal[uint64]
	Expanded *ui.Signal[bool]
	Actions  DiagnosticsActions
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
		if p.Actions != nil {
			count = p.Actions.Count()
		}
		ModuleCard(ModuleHead{
			Title: "任务诊断",
			State: fmt.Sprintf("%d 条", count),
		}, func() {
			diagnosticsToolbar(p.Actions, expanded, isOpen)
			if !isOpen {
				return
			}
			kit.HairlineRule()
			diagnosticsRecords(p.Actions)
		})
	})
}

func diagnosticsToolbar(actions DiagnosticsActions, expanded *ui.Signal[bool], isOpen bool) {
	toggleLabel := "查看记录"
	if isOpen {
		toggleLabel = "收起记录"
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Wrap(true)).Children(func() {
		kit.SecondaryButton(toggleLabel).OnClick(func() {
			expanded.Set(!expanded.Peek())
		})
		kit.SecondaryButton("导出诊断报告").OnClick(func() {
			if actions != nil {
				actions.Export()
			}
		})
		kit.SecondaryButton("清空记录").OnClick(func() {
			if actions != nil {
				actions.Clear()
			}
		})
	})
}

func diagnosticsRecords(actions DiagnosticsActions) {
	var events []DiagnosticItem
	if actions != nil {
		events = actions.Events()
	}
	if len(events) == 0 {
		ui.Text("暂无诊断记录").Style(
			style.FontSize(design.TypeCaptionSize),
			kit.TextTertiary(),
		)
		return
	}
	var copyError func(string)
	if actions != nil {
		copyError = actions.CopyError
	}
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(
		style.Width(style.Fill),
		style.MaxHeight(320),
	).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
			for _, ev := range events {
				renderDiagnosticEventRow(ev, copyError)
			}
		})
	})
}

func renderDiagnosticEventRow(ev DiagnosticItem, onCopyError func(string)) {
	c := ui.Current()
	view := buildDiagnosticRow(ev)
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
		renderDiagnosticSummary(view)
		if view.hasError {
			renderDiagnosticDetail(view.detail, onCopyError)
		}
	})
}

type diagnosticRowModel struct {
	timestamp       string
	title           string
	model           string
	result          string
	tone            kit.StatusTone
	failureCategory string
	elapsed         string
	detail          string
	hasError        bool
}

func buildDiagnosticRow(ev DiagnosticItem) diagnosticRowModel {
	view := diagnosticRowModel{
		timestamp:       "--:--:--",
		title:           cmp.Or(strings.TrimSpace(ev.Operation), "未命名操作"),
		model:           strings.TrimSpace(ev.Model),
		result:          cmp.Or(strings.TrimSpace(ev.Result), "unknown"),
		failureCategory: ev.FailureCategory,
		elapsed:         fmt.Sprintf("%d ms", ev.ElapsedMs),
	}
	if ev.Timestamp > 0 {
		view.timestamp = time.UnixMilli(ev.Timestamp).Format("01-02 15:04:05")
	}
	if stage := strings.TrimSpace(ev.Stage); stage != "" {
		view.title += " · " + stage
	}
	lower := strings.ToLower(view.result)
	view.hasError = ev.ErrorDetail != "" || slices.ContainsFunc([]string{"fail", "error"}, func(marker string) bool {
		return strings.Contains(lower, marker)
	})
	view.tone = diagnosticResultTone(lower, view.hasError)
	if view.hasError {
		view.detail = cmp.Or(ev.ErrorDetail, ev.FailureCategory, view.result)
	}
	return view
}

func diagnosticResultTone(lower string, hasError bool) kit.StatusTone {
	switch {
	case slices.ContainsFunc([]string{"ok", "success", "complete"}, func(marker string) bool {
		return strings.Contains(lower, marker)
	}):
		return kit.StatusSuccess
	case hasError:
		return kit.StatusDanger
	case strings.Contains(lower, "cancel"):
		return kit.StatusWarning
	default:
		return kit.StatusNeutral
	}
}

func renderDiagnosticSummary(view diagnosticRowModel) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
		ui.Text(view.timestamp).Style(
			style.FontSize(design.TypeCaptionSize),
			kit.TextTertiary(),
			style.FontFeatures("tnum"),
			style.NoShrink(true),
		)
		ui.Text(view.title).Style(
			style.FontSize(design.TypeSmallSize),
			style.FontWeight(500),
			kit.TextInk(),
			style.MaxLines(1),
			style.Grow(1),
		)
		if view.model != "" {
			ui.Text(view.model).Style(
				style.FontSize(design.TypeCaptionSize),
				kit.TextMuted(),
				style.MaxLines(1),
			)
		}
		kit.StatusBadge(view.result, view.tone)
		if view.failureCategory != "" {
			kit.StatusBadge(view.failureCategory, kit.StatusWarning)
		}
		ui.Text(view.elapsed).Style(
			style.FontSize(design.TypeCaptionSize),
			kit.TextTertiary(),
			style.FontFeatures("tnum"),
			style.NoShrink(true),
		)
	})
}

func renderDiagnosticDetail(detail string, onCopyError func(string)) {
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
