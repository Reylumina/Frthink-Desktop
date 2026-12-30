package settingsview

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// UsageStats holds the last request token breakdown for the active book.
type UsageStats struct {
	PromptTokens     int
	CompletionTokens int
	ContextTokens    int
	ContextBudget    int
}

// UsageSnapshot captures all numbers rendered by the token usage card.
type UsageSnapshot struct {
	TotalTokens         int
	CacheHitTokens      int
	CacheMissTokens     int
	CacheMetricRequests int
	HasSession          bool
	LastStats           UsageStats
	TurnTotal           int
}

// UsageProps configures the token usage overview card.
// Chart sub-components are injected via callbacks so settingsview stays
// strictly pure under the subviews-pure boundary rule.
type UsageProps struct {
	Rev                *ui.Signal[uint64]
	Snapshot           func() UsageSnapshot
	OnReset            func()
	RenderCache        func(hit, miss, requests, total int)
	RenderEmpty        func(title, hint string)
	RenderTurnChart    func(total int)
	RenderContextMeter func(used, budget int)
	RenderLegendDot    func(color func() style.Color, size float32)
}

// UsageCard renders the lifetime token usage total, global KV cache split,
// per-turn chart, and last-request metrics.
func UsageCard(p UsageProps) {
	c := ui.Current()
	ModuleCard(ModuleHead{Title: "用量概览", Hint: "跨书累计，清零只影响统计。"}, func() {
		ui.Dynamic(func() {
			if p.Rev != nil {
				p.Rev.Get()
			}
			snap := p.Snapshot()
			ui.Row().Style(
				style.Width(style.Fill),
				style.Align(style.Center),
				style.Gap(design.Space4),
			).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
					ui.Text(textutil.FormatCount(snap.TotalTokens)).Style(
						style.FontSize(design.TypeTitleSize),
						style.FontWeight(600),
						style.LineHeight(design.TypeFigureLine),
						style.FontFeatures("tnum"),
						style.MaxLines(1),
					)
					ui.Text("累计消耗 token").Style(
						style.FontSize(design.TypeCaptionSize),
						style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
					)
				})
				kit.TextAction("清零累计用量").OnClick(func() {
					if p.OnReset != nil {
						p.OnReset()
					}
				})
			})
			if totalCache := snap.CacheHitTokens + snap.CacheMissTokens; totalCache > 0 && p.RenderCache != nil {
				kit.HairlineRule()
				p.RenderCache(snap.CacheHitTokens, snap.CacheMissTokens,
					snap.CacheMetricRequests, totalCache)
			}
			if !snap.HasSession {
				if p.RenderEmpty != nil {
					kit.HairlineRule()
					p.RenderEmpty("还没有打开的书",
						"打开一本书后，这里会显示本次会话的输入、输出与上下文占用。")
				}
				return
			}
			stats := snap.LastStats
			if stats.PromptTokens <= 0 && stats.CompletionTokens <= 0 && snap.TurnTotal <= 0 {
				if p.RenderEmpty != nil {
					kit.HairlineRule()
					p.RenderEmpty("本次会话还没有用量",
						"在码字机里完成一次回复后，这里会显示本次会话的用量。")
				}
				return
			}
			if snap.TurnTotal > 0 && p.RenderTurnChart != nil {
				kit.HairlineRule()
				p.RenderTurnChart(snap.TurnTotal)
			}
			if stats.PromptTokens <= 0 && stats.CompletionTokens <= 0 {
				return
			}
			kit.HairlineRule()
			lastRequestUsage(p, stats)
		})
	})
}

type usageMetricColor uint8

const (
	usageMetricInput usageMetricColor = iota
	usageMetricOutput
	usageMetricContext
)

type usageMetric struct {
	label   string
	value   string
	caption string
	color   usageMetricColor
}

func lastRequestUsage(p UsageProps, stats UsageStats) {
	metrics := make([]usageMetric, 0, 4)
	metrics = append(metrics,
		usageMetric{
			label: "输入", value: textutil.FormatCount(stats.PromptTokens),
			caption: "上一次请求", color: usageMetricInput,
		},
		usageMetric{
			label: "输出", value: textutil.FormatCount(stats.CompletionTokens),
			caption: "上一次请求", color: usageMetricOutput,
		},
	)
	if stats.CompletionTokens > 0 {
		ratio := float64(stats.PromptTokens) / float64(stats.CompletionTokens)
		metrics = append(metrics, usageMetric{
			label: "输入 / 输出比", value: fmt.Sprintf("%.1f : 1", ratio),
			caption: "上一次请求", color: usageMetricOutput,
		})
	}
	if stats.ContextBudget > 0 {
		metrics = append(metrics, usageMetric{
			label: "上下文",
			value: fmt.Sprintf("%s / %s",
				textutil.FormatCount(stats.ContextTokens), textutil.FormatCount(stats.ContextBudget)),
			caption: "占用模型窗口", color: usageMetricContext,
		})
	}
	usageMetricGrid(p, metrics)
	if stats.ContextTokens > 0 && stats.ContextBudget > 0 && p.RenderContextMeter != nil {
		kit.HairlineRule()
		p.RenderContextMeter(stats.ContextTokens, stats.ContextBudget)
	}
}

func usageMetricGrid(p UsageProps, metrics []usageMetric) {
	c := ui.Current()
	if len(metrics) == 0 {
		return
	}
	if len(metrics) != 4 {
		usageMetricRow(p, metrics)
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space3)).Children(func() {
		usageMetricRow(p, metrics[:2])
		ui.Box().Style(
			style.Width(style.Fill),
			style.Height(1),
			style.Background(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.RuleMid })),
		)
		usageMetricRow(p, metrics[2:])
	})
}

func usageMetricRow(p UsageProps, metrics []usageMetric) {
	c := ui.Current()
	type metricSlot struct {
		index  int
		metric usageMetric
	}
	slots := make([]metricSlot, len(metrics))
	for i, metric := range metrics {
		slots[i] = metricSlot{index: i, metric: metric}
	}
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(design.Space4)).Children(func() {
		ui.For(slots, func(slot metricSlot) int { return slot.index }, func(slot metricSlot) {
			if slot.index > 0 {
				ui.Box().Style(
					style.Width(1),
					style.Height(style.Fill),
					style.Background(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.RuleMid })),
					style.NoShrink(true),
				)
			}
			usageTile(p, slot.metric)
		})
	})
}

func usageTile(p UsageProps, metric usageMetric) {
	c := ui.Current()
	var color func() style.Color
	switch metric.color {
	case usageMetricOutput:
		color = kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.ChartOutput })
	case usageMetricContext:
		color = kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.ChartContext })
	default:
		color = kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.ChartInput })
	}
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(design.Space1)).Children(func() {
		ui.Row().Style(style.Gap(design.Space1), style.Align(style.Center)).Children(func() {
			if p.RenderLegendDot != nil {
				p.RenderLegendDot(color, 7)
			}
			ui.Text(metric.label).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
				style.MaxLines(1),
			)
		})
		ui.Text(metric.value).Style(
			style.FontSize(design.TypeHeadingSize),
			style.FontWeight(600),
			style.FontFeatures("tnum"),
			style.MaxLines(1),
		)
		ui.Text(metric.caption).Style(
			style.FontSize(design.TypeMicroSize),
			style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkTertiary })),
			style.MaxLines(1),
		)
	})
}
