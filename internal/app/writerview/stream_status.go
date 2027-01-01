package writerview

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

// FaultActions handles streaming fault recovery and dismissal.
type FaultActions interface {
	RetryStream()
	CopyError(detail string)
	DismissStreamFault()
}

// FaultBannerProps configures the classified streaming fault banner shown at
// the bottom of the writer chat transcript.
type FaultBannerProps struct {
	Category   string
	Summary    string
	Detail     string
	CauseChain string
	CanRetry   bool
	Actions    FaultActions
}

// RenderRecoveryBanner renders a subtle accent status strip while the stream
// is retrying after a transient interruption.
func RenderRecoveryBanner(notice string) {
	notice = strings.TrimSpace(notice)
	if notice == "" {
		return
	}
	c := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space4),
		style.Radius(design.RadiusTight),
		style.Gap(design.Space2),
		style.Align(style.Center),
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			return style.Of(
				style.Background(p.Accent.Alpha(0.08)),
				style.BorderWidth(1),
				style.BorderColor(p.Accent.Alpha(0.22)),
			)
		}),
	).Role(ui.RoleStatus).Label(notice).Children(func() {
		kit.StatusDot(kit.StatusActive)
		ui.Text(notice).Style(
			style.FontSize(design.TypeCaptionSize),
			style.FontWeight(500),
			style.FontFeatures("tnum"),
			style.Grow(1),
			kit.TextAccent(),
		)
	})
}

// RenderFaultBanner renders a classified fault banner with a category badge,
// concise summary, detail text, expandable cause chain, and retry/dismiss
// actions.
func RenderFaultBanner(props FaultBannerProps) {
	c := ui.Current()
	summary := strings.TrimSpace(props.Summary)
	detail := strings.TrimSpace(props.Detail)
	cause := strings.TrimSpace(props.CauseChain)
	hasCauseToggle := cause != "" && cause != detail
	expanded := ui.NewSignal(false)

	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space3, design.Space4),
		style.Radius(design.RadiusTight),
		style.Gap(design.Space2),
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			return style.Of(
				style.Background(p.DangerSurface),
				style.BorderWidth(1),
				style.BorderColor(p.DangerBorder),
			)
		}),
	).Role(ui.RoleStatus).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			if label := faultCategoryLabel(props.Category); label != "" {
				kit.StatusBadge(label, faultCategoryTone(props.Category))
			}
			renderFaultHeadline(summary, detail)
			renderFaultActions(props, summary, detail, cause, hasCauseToggle, expanded)
		})
		renderFaultDetail(summary, detail)
		if hasCauseToggle {
			renderFaultCauseChain(c, cause, expanded)
		}
	})
}

func renderFaultHeadline(summary, detail string) {
	headline := summary
	if headline == "" {
		headline = detail
	}
	if headline != "" {
		ui.Text(headline).Style(
			style.FontSize(design.TypeSmallSize),
			style.FontWeight(500),
			style.Grow(1),
			style.MinWidth(0),
			kit.TextDanger(),
		)
		return
	}
	ui.Spacer().Style(style.Grow(1))
}

func renderFaultActions(props FaultBannerProps, summary, detail, cause string, hasCauseToggle bool, expanded *ui.Signal[bool]) {
	ui.Row().Style(style.Gap(design.Space3), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		if hasCauseToggle {
			renderFaultCauseToggle(expanded)
		}
		copyText := faultCopyText(summary, detail, cause)
		if copyText != "" {
			kit.TextAction("复制报错").OnClick(func() {
				props.Actions.CopyError(copyText)
			})
		}
		if props.CanRetry {
			kit.TextAction("重试").OnClick(func() {
				props.Actions.RetryStream()
			})
		}
		kit.TextAction("关闭").OnClick(func() {
			props.Actions.DismissStreamFault()
		})
	})
}

func renderFaultCauseToggle(expanded *ui.Signal[bool]) {
	ui.DynamicOn(expanded.Get, func(open bool) {
		label := "查看原因链"
		if open {
			label = "收起原因链"
		}
		kit.TextAction(label).OnClick(func() {
			expanded.Set(!open)
		})
	})
}

func faultCopyText(summary, detail, cause string) string {
	copyText := detail
	if copyText == "" {
		copyText = summary
	}
	if cause != "" && cause != copyText {
		copyText = strings.TrimSpace(copyText + "\n" + cause)
	}
	return copyText
}

func renderFaultDetail(summary, detail string) {
	if detail == "" || detail == summary {
		return
	}
	ui.Text(detail).Style(
		style.FontSize(design.TypeCaptionSize),
		style.LineHeight(design.TypeCaptionLine),
		kit.TextMuted(),
	)
}

func renderFaultCauseChain(c *ui.Context, cause string, expanded *ui.Signal[bool]) {
	ui.Show(expanded, func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(design.Space2, design.Space3),
			style.Radius(design.RadiusTight),
			kit.DeskStyle(c, func(p design.Palette) style.Attr {
				return style.Of(
					style.Background(p.Sheet),
					style.BorderWidth(1),
					style.BorderColor(p.Rule),
				)
			}),
		).Children(func() {
			ui.Text(cause).Style(
				style.FontSize(design.TypeCaptionSize),
				style.LineHeight(design.TypeCaptionLine),
				kit.TextMuted(),
			)
		})
	})
}

func faultCategoryLabel(category string) string {
	switch strings.TrimSpace(strings.ToLower(category)) {
	case "":
		return ""
	case "auth", "unauthorized", "authentication":
		return "鉴权失败"
	case "rate_limit", "ratelimit":
		return "频率受限"
	case "timeout":
		return "请求超时"
	case "network", "transport", "connection":
		return "网络中断"
	case "quota", "billing", "insufficient_quota":
		return "额度不足"
	case "context_limit", "context_length", "context_overflow":
		return "上下文超限"
	case "incomplete":
		return "响应未完成"
	case "save":
		return "保存失败"
	case "server", "upstream", "provider":
		return "服务异常"
	case "empty", "empty_response":
		return "空响应"
	case "invalid_request", "bad_request":
		return "请求无效"
	case "model_not_found":
		return "模型不可用"
	case "unknown":
		return "未知错误"
	default:
		return strings.TrimSpace(category)
	}
}

func faultCategoryTone(category string) kit.StatusTone {
	switch strings.TrimSpace(strings.ToLower(category)) {
	case "rate_limit", "ratelimit", "timeout":
		return kit.StatusWarning
	default:
		return kit.StatusDanger
	}
}
