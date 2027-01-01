// Package writerview renders the pure, Props-driven writer views, popovers,
// generation stats chrome, manuscript sidebar, and reply chrome extracted from
// internal/app/writer*.go and generation_stats.go.
package writerview

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

// StatsSnapshot holds the display numbers for one generation turn.
type StatsSnapshot struct {
	Model            string
	PromptTokens     int
	CompletionTokens int
	CacheReadTokens  int
	CacheWriteTokens int
	Reported         bool
	Estimated        bool
	TTFT             time.Duration
	Duration         time.Duration
	TPS              float64
	ContextTokens    int
	ContextBudget    int
	Live             bool
	AgentMode        bool
}

// CacheRate is the share of the prompt that the provider served from its
// cache. A gateway that reports no cache breakdown returns false, which the
// panel shows as a dash instead of a zero.
func (g StatsSnapshot) CacheRate() (float64, bool) {
	if !g.Reported || g.PromptTokens <= 0 || g.CacheReadTokens <= 0 {
		return 0, false
	}
	rate := float64(g.CacheReadTokens) / float64(g.PromptTokens)
	if rate > 1 {
		rate = 1
	}
	return rate, true
}

// StatsActions handles generation stats popover dismissal.
type StatsActions interface {
	CloseStats()
}

// StatsPanelProps configures the generation stats popover.
type StatsPanelProps struct {
	Stats   StatsSnapshot
	Actions StatsActions
}

// CapsuleLabel formats the concise readout shown beside the send button.
func CapsuleLabel(stats StatsSnapshot) string {
	parts := make([]string, 0, 3)
	if rate, ok := stats.CacheRate(); ok {
		parts = append(parts, fmt.Sprintf("%d%%", int(rate*100+0.5)))
	}
	if stats.TPS > 0 {
		parts = append(parts, fmt.Sprintf("%.0f tok/s", stats.TPS))
	}
	var label string
	switch {
	case len(parts) == 0 && stats.Live:
		label = "生成中"
	case len(parts) == 0:
		label = "上一轮已结束"
	case stats.Live:
		label = "生成中，" + strings.Join(parts, "，")
	default:
		label = strings.Join(parts, "，")
	}
	if stats.Live && stats.AgentMode {
		return "Agent " + label
	}
	return label
}

// Chip is a quiet readout, not a second button: no border and no fill at rest,
// a field behind it on hover, and a tooltip that names the panel.
func Chip(label string, live bool) ui.Element {
	c := ui.Current()
	button := kit.Clickable().Label("本轮生成状态").Style(
		style.Height(24),
		style.Padding(0, design.Space2),
		style.Radius(design.RadiusTight),
		style.Background(style.Transparent),
		style.BorderWidth(0),
		style.BorderColor(style.Transparent),
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			return style.Hover(style.Background(p.Field))
		}),
		kit.MotionHover,
	).Tooltip("本轮生成")
	button.Children(func() {
		ui.Text(label).Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color {
				if live {
					return p.InkMuted
				}
				return p.InkTertiary
			})),
			style.FontFeatures("tnum"),
		)
	})
	return button
}

// StatsPanel renders the generation speed, KV cache hit, and token usage popover.
func StatsPanel(panel ui.Element, props StatsPanelProps) {
	stats := props.Stats
	panel = kit.StylePopover(panel, 252, design.Space3)
	panel.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space3)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				ui.Text("本轮生成").Style(style.FontSize(design.TypeSmallSize), style.FontWeight(600), style.Grow(1))
				if stats.Live {
					ui.Text("进行中").Style(
						style.FontSize(design.TypeMicroSize),
						kit.TextAccent(),
					)
				} else if stats.Estimated {
					ui.Text("含估算").Style(
						style.FontSize(design.TypeMicroSize),
						kit.TextTertiary(),
					)
				}
				kit.IconButton(kit.IconX, "收起").OnClick(func() {
					props.Actions.CloseStats()
				})
			})
			ui.Column().Style(style.Width(style.Fill)).Children(func() {
				statLine("模型", stats.Model)
				statLine("输出速度", RateLabel(stats.TPS))
				statLine("首字延迟", DurationLabel(stats.TTFT))
				statLine("耗时", DurationLabel(stats.Duration))
			})
			kit.HairlineRule()
			ui.Column().Style(style.Width(style.Fill)).Children(func() {
				statLine("输出", TokenLabel(stats.CompletionTokens))
				statLine("输入", TokenLabel(stats.PromptTokens))
				cacheBar(stats)
			})
			contextBar(stats)
		})
	})
}

func statLine(label, value string) {
	ui.Row().Style(style.Width(style.Fill), style.Height(24), style.Align(style.Center)).Children(func() {
		ui.Text(label).Style(
			style.FontSize(design.TypeMicroSize),
			kit.TextMuted(),
			style.Grow(1),
		)
		if value == "" {
			value = "—"
		}
		ui.Text(value).Style(
			style.FontSize(design.TypeCaptionSize),
			kit.TextInk(),
			style.FontFeatures("tnum"),
			style.MaxLines(1),
		)
	})
}

type metricBarSpec struct {
	title   string
	value   string
	detail  string
	percent int
	fill    func(design.Palette) style.Color
	readout func(design.Palette) style.Color
}

func metricBar(c *ui.Context, spec metricBarSpec) {
	readout := spec.readout
	if readout == nil {
		readout = func(p design.Palette) style.Color { return p.Ink }
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(24), style.Align(style.Center)).Children(func() {
			ui.Text(spec.title).Style(
				style.FontSize(design.TypeMicroSize),
				kit.TextMuted(),
				style.Grow(1),
			)
			ui.Text(spec.value).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, readout)),
				style.FontFeatures("tnum"),
			)
		})
		ui.Row().Style(
			style.Width(style.Fill),
			style.Height(4),
			style.Radius(design.RadiusPill),
			style.Background(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Rule })),
			style.Overflow(style.Clip),
		).Children(func() {
			if spec.percent > 0 {
				ui.Box().Style(
					style.Grow(float32(spec.percent)),
					style.Height(style.Fill),
					style.Background(kit.DeskColor(c, spec.fill)),
				)
			}
			if spec.percent < 100 {
				ui.Box().Style(style.Grow(float32(100-spec.percent)), style.Height(style.Fill))
			}
		})
		ui.Text(spec.detail).Style(
			style.FontSize(design.TypeMicroSize),
			kit.TextTertiary(),
			style.FontFeatures("tnum"),
		)
	})
}

func cacheBar(stats StatsSnapshot) {
	c := ui.Current()
	rate, ok := stats.CacheRate()
	if !ok {
		statLine("缓存命中", "—")
		return
	}
	percent := int(rate*100 + 0.5)
	metricBar(c, metricBarSpec{
		title:   "缓存命中",
		value:   fmt.Sprintf("%d%%", percent),
		detail:  fmt.Sprintf("命中 %s，未命中 %s", TokenLabel(stats.CacheReadTokens), TokenLabel(stats.PromptTokens-stats.CacheReadTokens)),
		percent: percent,
		fill:    func(p design.Palette) style.Color { return p.ChartContext },
		readout: func(p design.Palette) style.Color { return p.Ink },
	})
}

func contextBar(stats StatsSnapshot) {
	c := ui.Current()
	if stats.ContextBudget <= 0 {
		statLine("上下文", "—")
		return
	}
	ratio := float64(stats.ContextTokens) / float64(stats.ContextBudget)
	if ratio > 1 {
		ratio = 1
	}
	percent := int(ratio*100 + 0.5)
	fill := func(p design.Palette) style.Color {
		if ratio >= 0.9 {
			return p.Warning
		}
		return p.ChartContext
	}
	readout := func(p design.Palette) style.Color {
		if ratio >= 0.9 {
			return p.Warning
		}
		return p.Ink
	}
	metricBar(c, metricBarSpec{
		title:   "上下文占用",
		value:   fmt.Sprintf("%d%%", percent),
		detail:  fmt.Sprintf("%s / %s token", FormatTokens(stats.ContextTokens), FormatTokens(stats.ContextBudget)),
		percent: percent,
		fill:    fill,
		readout: readout,
	})
}

// RateLabel formats tokens per second for the generation stats panel.
func RateLabel(tps float64) string {
	if tps <= 0 {
		return ""
	}
	return fmt.Sprintf("%.0f tok/s", tps)
}

// DurationLabel formats a turn latency for the generation stats panel.
func DurationLabel(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	if d < 10*time.Second {
		return fmt.Sprintf("%.2fs", d.Seconds())
	}
	return fmt.Sprintf("%.1fs", d.Seconds())
}

// TokenLabel formats a token count with unit suffix.
func TokenLabel(count int) string {
	if count <= 0 {
		return ""
	}
	return FormatTokens(count) + " token"
}

// FormatTokens formats a token count concisely (e.g. 1.2k).
func FormatTokens(count int) string {
	if count < 1000 {
		return fmt.Sprintf("%d", count)
	}
	return fmt.Sprintf("%.1fk", float64(count)/1000)
}
