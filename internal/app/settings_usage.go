package app

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/usagechart"
)

// The usage card is the settings page's one visualization. It shows the
// lifetime figure, the global KV cache split, the current book's last request
// split into input, output and context, and how much of the conversation each
// turn asked for. Every figure comes from numbers the app already keeps or
// estimates from the text it holds; the card invents no history.

func (a *App) tokenUsageCard() {
	c := ui.Current()
	moduleCard(moduleHead{Title: "用量概览", Hint: "跨书累计，清零只影响统计。"}, func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Align(style.Center),
			style.Gap(Space4),
		).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
				ui.Text(formatCount(a.settings.TokenUsageTotal)).Style(
					style.FontSize(TypeTitleSize),
					style.FontWeight(600),
					style.LineHeight(TypeFigureLine),
					style.FontFeatures("tnum"),
					style.MaxLines(1),
				)
				ui.Text("累计消耗 token").Style(
					style.FontSize(TypeCaptionSize),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				)
			})
			textAction("清零累计用量").OnClick(func() {
				a.askConfirm("清零累计 Token 用量？", "只清空统计数字，不影响任何正文。", true, func() {
					a.settings.TokenUsageTotal = 0
					a.settings.GlobalPromptCacheHitTokens = 0
					a.settings.GlobalPromptCacheMissTokens = 0
					a.settings.GlobalCacheMetricsRequests = 0
					if s := a.session; s != nil {
						s.lastGeneration = generationStats{}
						if a.settings.UsageResetFloors == nil {
							a.settings.UsageResetFloors = map[string]int{}
						}
						a.settings.UsageResetFloors[s.Project.ID] = len(s.Payload.Messages)
						s.usageFloor = len(s.Payload.Messages)
					}
					a.SaveSettings()
					a.Toast("累计用量已清零")
				})
			})
		})
		hit := a.settings.GlobalPromptCacheHitTokens
		miss := a.settings.GlobalPromptCacheMissTokens
		if totalCache := hit + miss; totalCache > 0 {
			divider()
			usagechart.CacheBreakdown(int(hit), int(miss),
				int(a.settings.GlobalCacheMetricsRequests), int(totalCache))
		}
		s := a.session
		if s == nil {
			divider()
			usagechart.EmptyState("还没有打开的书",
				"打开一本书后，这里会显示本次会话的输入、输出与上下文占用。")
			return
		}
		s.usageFloor = a.settings.UsageResetFloors[s.Project.ID]
		stats := s.lastGeneration
		bars := chartBars(sessionTurnUsage(s))
		total := usagechart.TurnUsageTotal(bars)
		if stats.PromptTokens <= 0 && stats.CompletionTokens <= 0 && total <= 0 {
			divider()
			usagechart.EmptyState("本次会话还没有用量",
				"在码字机里完成一次回复后，这里会显示本次会话的用量。")
			return
		}
		if total > 0 {
			divider()
			usagechart.TurnUsageChart(bars, total)
		}
		if stats.PromptTokens <= 0 && stats.CompletionTokens <= 0 {
			return
		}
		divider()
		a.lastRequestUsage(stats)
	})
}

// lastRequestUsage is the current book's last request: input, output, their
// ratio and the context window it occupied.
func (a *App) lastRequestUsage(stats generationStats) {
	c := ui.Current()
	metrics := make([]usageMetric, 0, 4)
	metrics = append(metrics,
		usageMetric{
			label: "输入", value: formatCount(stats.PromptTokens),
			caption: "上一次请求", color: deskColor(c, func(p palette) style.Color { return p.ChartInput }),
		},
		usageMetric{
			label: "输出", value: formatCount(stats.CompletionTokens),
			caption: "上一次请求", color: deskColor(c, func(p palette) style.Color { return p.ChartOutput }),
		},
	)
	if stats.CompletionTokens > 0 {
		ratio := float64(stats.PromptTokens) / float64(stats.CompletionTokens)
		metrics = append(metrics, usageMetric{
			label: "输入 / 输出比", value: fmt.Sprintf("%.1f : 1", ratio),
			caption: "上一次请求", color: deskColor(c, func(p palette) style.Color { return p.ChartOutput }),
		})
	}
	if stats.ContextBudget > 0 {
		metrics = append(metrics, usageMetric{
			label: "上下文",
			value: fmt.Sprintf("%s / %s",
				formatCount(stats.ContextTokens), formatCount(stats.ContextBudget)),
			caption: "占用模型窗口", color: deskColor(c, func(p palette) style.Color { return p.ChartContext }),
		})
	}
	a.usageMetricGrid(metrics)
	if stats.ContextTokens > 0 && stats.ContextBudget > 0 {
		divider()
		usagechart.ContextMeter(stats.ContextTokens, stats.ContextBudget)
	}
}

// usageMetric is one figure of the last request. The metrics sit in a grid
// divided by hairlines, matching the card's editorial rhythm.
type usageMetric struct {
	label   string
	value   string
	caption string
	color   func() style.Color
}

func (a *App) usageMetricGrid(metrics []usageMetric) {
	c := ui.Current()
	if len(metrics) == 0 {
		return
	}
	if len(metrics) != 4 {
		a.usageMetricRow(metrics)
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space3)).Children(func() {
		a.usageMetricRow(metrics[:2])
		ui.Box().Style(
			style.Width(style.Fill),
			style.Height(1),
			style.Background(deskColor(c, func(p palette) style.Color { return p.RuleMid })),
		)
		a.usageMetricRow(metrics[2:])
	})
}

func (a *App) usageMetricRow(metrics []usageMetric) {
	c := ui.Current()
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(Space4)).Children(func() {
		for i, metric := range metrics {
			if i > 0 {
				ui.Box().Style(
					style.Width(1),
					style.Height(style.Fill),
					style.Background(deskColor(c, func(p palette) style.Color { return p.RuleMid })),
					style.NoShrink(true),
				)
			}
			a.usageTile(metric.color, metric.label, metric.value, metric.caption)
		}
	})
}

// usageTile is one series of the last request: a colored dot, a muted label,
// a prominent tabular figure and the scope it was measured over.
func (a *App) usageTile(color func() style.Color, label, value, caption string) {
	c := ui.Current()
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(Space1)).Children(func() {
		ui.Row().Style(style.Gap(Space1), style.Align(style.Center)).Children(func() {
			usagechart.LegendDot(color, 7)
			ui.Text(label).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.MaxLines(1),
			)
		})
		ui.Text(value).Style(
			style.FontSize(TypeHeadingSize),
			style.FontWeight(600),
			style.FontFeatures("tnum"),
			style.MaxLines(1),
		)
		ui.Text(caption).Style(
			style.FontSize(TypeMicroSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
			style.MaxLines(1),
		)
	})
}
