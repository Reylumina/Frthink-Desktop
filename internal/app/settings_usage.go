package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// The usage card is the settings page's one visualization. It shows the
// lifetime figure, the global KV cache split, the current book's last request
// split into input, output and context, and how much of the conversation each
// turn asked for. Every figure comes from numbers the app already keeps or
// estimates from the text it holds; the card invents no history.

func (a *App) tokenUsageCard(c *ui.Context) {
	p := deskPalette(c.Theme())
	moduleCard(c, moduleHead{Title: "用量概览", Hint: "跨书累计，清零只影响统计。"}, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space4).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, formatCount(a.settings.TokenUsageTotal)).FontSize(TypeTitleSize).
					FontWeight(600).LineHeight(TypeFigureLine).FontFeatures("tnum").MaxLines(1)
				ui.Text(c, "累计消耗 token").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
			})
			if textAction(c, "清零累计用量").Clicked() {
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
			}
		})
		hit := a.settings.GlobalPromptCacheHitTokens
		miss := a.settings.GlobalPromptCacheMissTokens
		if totalCache := hit + miss; totalCache > 0 {
			divider(c)
			a.cacheBreakdown(c, int(hit), int(miss),
				int(a.settings.GlobalCacheMetricsRequests), int(totalCache), p)
		}
		s := a.session
		if s == nil {
			divider(c)
			emptyState(c, iconStorage, "还没有打开的书",
				"打开一本书后，这里会显示本次会话的输入、输出与上下文占用。", "", nil)
			return
		}
		s.usageFloor = a.settings.UsageResetFloors[s.Project.ID]
		stats := s.lastGeneration
		bars := sessionTurnUsage(s)
		if stats.PromptTokens <= 0 && stats.CompletionTokens <= 0 && turnUsageTotal(bars) <= 0 {
			divider(c)
			emptyState(c, iconStorage, "本次会话还没有用量",
				"在码字机里完成一次回复后，这里会显示本次会话的用量。", "", nil)
			return
		}
		if total := turnUsageTotal(bars); total > 0 {
			divider(c)
			a.turnUsageChart(c, bars, total, p)
		}
		if stats.PromptTokens <= 0 && stats.CompletionTokens <= 0 {
			return
		}
		divider(c)
		a.lastRequestUsage(c, stats, p)
	})
}

// cacheBreakdown renders the global cache split as Trama's breakdown does: the
// hit rate in the middle of a donut, the two shares as aligned legend rows.
func (a *App) cacheBreakdown(c *ui.Context, hit, miss, requests, total int, p palette) {
	hitShare := float64(hit) / float64(total)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
		ui.Text(c, "KV Cache 命中 / 未命中").FontSize(TypeCaptionSize).TextColor(p.InkMuted).
			Grow(1).MaxLines(1)
		if requests > 0 {
			ui.Text(c, fmt.Sprintf("%d 次请求", requests)).FontSize(TypeMicroSize).
				TextColor(p.InkTertiary).FontFeatures("tnum")
		}
	})
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space4).Children(func() {
		ui.Box(c).Size(cacheRingSize, cacheRingSize).Shrink(0).Children(func() {
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).
				Draw(func(painter *ui.Painter, r ui.Rect) {
					drawCacheRing(painter, r, p, float32(hitShare))
				})
			ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("%.0f%%", hitShare*100)).FontSize(TypeSubtitleSize).
					FontWeight(600).LineHeight(TypeTightLine).FontFeatures("tnum").MaxLines(1)
				ui.Text(c, "缓存命中").FontSize(TypeMicroSize).TextColor(p.InkMuted).MaxLines(1)
			})
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(Space2).Children(func() {
			cacheLegendRow(c, p, cacheHitColor(p), "命中", hit, total)
			cacheLegendRow(c, p, p.ChartInput, "未命中", miss, total)
		})
	})
}

// cacheLegendRow is one share of the cache ring: a dot, a label and a
// right-aligned tabular count over its percentage.
func cacheLegendRow(c *ui.Context, p palette, color ui.Color, label string, count, total int) {
	share := float64(count) * 100 / float64(total)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
		ui.Box(c).Size(8, 8).Radius(RadiusPill).Background(color).Shrink(0)
		ui.Text(c, label).FontSize(TypeCaptionSize).TextColor(p.InkMuted).Grow(1).MaxLines(1)
		ui.Column(c).Gap(1).AlignItems(ui.End).Children(func() {
			ui.Text(c, formatCount(count)).FontSize(TypeSmallSize).FontWeight(600).
				TextColor(p.Ink).FontFeatures("tnum").MaxLines(1)
			ui.Text(c, fmt.Sprintf("%.0f%%", share)).FontSize(TypeMicroSize).
				TextColor(p.InkTertiary).FontFeatures("tnum").MaxLines(1)
		})
	})
}

// lastRequestUsage is the current book's last request: input, output, their
// ratio and the context window it occupied.
func (a *App) lastRequestUsage(c *ui.Context, stats generationStats, p palette) {
	metrics := make([]usageMetric, 0, 4)
	metrics = append(metrics,
		usageMetric{
			label: "输入", value: formatCount(stats.PromptTokens),
			caption: "上一次请求", color: p.ChartInput,
		},
		usageMetric{
			label: "输出", value: formatCount(stats.CompletionTokens),
			caption: "上一次请求", color: p.ChartOutput,
		},
	)
	if stats.CompletionTokens > 0 {
		ratio := float64(stats.PromptTokens) / float64(stats.CompletionTokens)
		metrics = append(metrics, usageMetric{
			label: "输入 / 输出比", value: fmt.Sprintf("%.1f : 1", ratio),
			caption: "上一次请求", color: p.ChartOutput,
		})
	}
	if stats.ContextBudget > 0 {
		metrics = append(metrics, usageMetric{
			label: "上下文",
			value: fmt.Sprintf("%s / %s",
				formatCount(stats.ContextTokens), formatCount(stats.ContextBudget)),
			caption: "占用模型窗口", color: p.ChartContext,
		})
	}
	a.usageMetricGrid(c, p, metrics)
	if stats.ContextTokens > 0 && stats.ContextBudget > 0 {
		divider(c)
		a.contextMeter(c, stats.ContextTokens, stats.ContextBudget, p)
	}
}

// usageMetric is one figure of the last request. The metrics sit in a grid
// divided by hairlines, matching the card's editorial rhythm.
type usageMetric struct {
	label   string
	value   string
	caption string
	color   ui.Color
}

func (a *App) usageMetricGrid(c *ui.Context, p palette, metrics []usageMetric) {
	if len(metrics) == 0 {
		return
	}
	if len(metrics) != 4 {
		a.usageMetricRow(c, p, metrics)
		return
	}
	ui.Column(c).FillWidth().Gap(Space3).Children(func() {
		a.usageMetricRow(c, p, metrics[:2])
		ui.Box(c).FillWidth().Height(1).Background(p.RuleMid)
		a.usageMetricRow(c, p, metrics[2:])
	})
}

func (a *App) usageMetricRow(c *ui.Context, p palette, metrics []usageMetric) {
	ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(Space4).Children(func() {
		for i, metric := range metrics {
			if i > 0 {
				ui.Box(c).Width(1).FillHeight().Background(p.RuleMid).Shrink(0)
			}
			a.usageTile(c, metric.color, metric.label, metric.value, metric.caption)
		}
	})
}

// usageTile is one series of the last request: a colored dot, a muted label,
// a prominent tabular figure and the scope it was measured over.
func (a *App) usageTile(c *ui.Context, color ui.Color, label, value, caption string) {
	p := deskPalette(c.Theme())
	ui.Column(c).Grow(1).MinWidth(0).Gap(Space1).Children(func() {
		ui.Row(c).Gap(Space1).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(7, 7).Radius(RadiusPill).Background(color).Shrink(0)
			ui.Text(c, label).FontSize(TypeCaptionSize).TextColor(p.InkMuted).MaxLines(1)
		})
		ui.Text(c, value).FontSize(TypeHeadingSize).FontWeight(600).
			FontFeatures("tnum").MaxLines(1)
		ui.Text(c, caption).FontSize(TypeMicroSize).TextColor(p.InkTertiary).MaxLines(1)
	})
}

// turnUsageChart draws the conversation as a stacked column chart: prose at
// the base in the output color, the thinking that produced it above in the
// input color. The header turns into a readout under the pointer and the
// other bars dim, so one turn can be inspected without labels crowding the
// plot.
func (a *App) turnUsageChart(c *ui.Context, bars []turnBar, total int, p palette) {
	if len(bars) == 0 {
		return
	}
	head := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2)
	ceiling := turnUsageCeiling(bars)
	hovered := -1

	ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(Space2).Children(func() {
		ui.Column(c).Width(Space10).Height(turnChartHeight).
			Justify(ui.SpaceBetween).AlignItems(ui.End).Children(func() {
			ui.Text(c, turnAxisCount(ceiling)).FontSize(TypeMicroSize).
				TextColor(p.InkTertiary).FontFeatures("tnum")
			ui.Text(c, turnAxisCount(ceiling/2)).FontSize(TypeMicroSize).
				TextColor(p.InkTertiary).FontFeatures("tnum")
			ui.Text(c, "0").FontSize(TypeMicroSize).
				TextColor(p.InkTertiary).FontFeatures("tnum")
		})
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			plot := ui.Box(c).FillWidth().Height(turnChartHeight).
				Draw(func(painter *ui.Painter, r ui.Rect) {
					paintTurnUsagePlot(painter, r, bars, ceiling, hovered, p)
				})
			if px, _, over := plot.PointerPosition(); over {
				if w := plot.Bounds().W; w > 0 {
					hovered = turnBarAt(px, w, len(bars))
				}
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).
				Justify(ui.SpaceBetween).Children(func() {
				for _, tick := range turnAxisTicks(len(bars)) {
					ui.Text(c, tick).FontSize(TypeMicroSize).
						TextColor(p.InkTertiary).FontFeatures("tnum")
				}
			})
		})
	})

	head.Children(func() {
		if hovered >= 0 && hovered < len(bars) {
			bar := bars[hovered]
			ui.Text(c, fmt.Sprintf("第 %d 轮 · 正文 %s · 思考 %s",
				hovered+1, formatCount(bar.body), formatCount(bar.reasoning))).
				FontSize(TypeCaptionSize).TextColor(p.Ink).FontFeatures("tnum").
				Grow(1).MaxLines(1)
		} else {
			ui.Text(c, "本对话各轮输出（估算）").FontSize(TypeCaptionSize).
				TextColor(p.InkMuted).Grow(1).MaxLines(1)
		}
		ui.Text(c, fmt.Sprintf("%d 轮", len(bars))).FontSize(TypeMicroSize).
			TextColor(p.InkTertiary).FontFeatures("tnum")
	})

	body, thinking := turnUsageSum(bars, false), turnUsageSum(bars, true)
	ui.Row(c).FillWidth().Gap(Space2).Children(func() {
		a.tokenLegend(c, p.ChartOutput, "正文", body, total, p)
		a.tokenLegend(c, p.ChartInput, "思考", thinking, total, p)
	})
}

// tokenLegend is one chip under the turn chart: the series color, its name,
// its estimated tokens and its share of the chart. Two equal chips share the row
// so the legend reads as a pair rather than a loose caption.
func (a *App) tokenLegend(c *ui.Context, color ui.Color, label string, value, total int, p palette) {
	share := 0
	if total > 0 {
		share = int(float64(value)*100/float64(total) + 0.5)
	}
	ui.Row(c).Grow(1).MinWidth(0).Gap(Space2).AlignItems(ui.Center).
		Padding(Space2, Space3).Radius(RadiusControl).Background(p.Field).
		Border(1, p.RuleFaint).Children(func() {
		ui.Box(c).Size(8, 8).Radius(RadiusPill).Background(color).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, label).FontSize(TypeCaptionSize).TextColor(p.InkMuted).MaxLines(1)
			ui.Text(c, formatCount(value)).FontSize(TypeUISize).FontWeight(600).TextColor(p.Ink).
				FontFeatures("tnum").MaxLines(1)
		})
		ui.Text(c, fmt.Sprintf("%d%%", share)).FontSize(TypeCaptionSize).TextColor(p.InkTertiary).
			FontFeatures("tnum")
	})
}

// contextMeter is the last request's context against the model's window. It
// turns the warning color past 90%, where the writer is close to trimming.
func (a *App) contextMeter(c *ui.Context, used, budget int, p palette) {
	if budget <= 0 {
		return
	}
	ratio := float64(used) / float64(budget)
	levels := &ui.MeterLevels{
		Warning:       0.9 * float64(budget),
		Critical:      float64(budget),
		NormalColor:   p.ChartContext,
		WarningColor:  p.Warning,
		CriticalColor: p.Warning,
	}
	readout := p.InkMuted
	if ratio >= 0.9 {
		readout = p.Warning
	}
	percent := int(min(max(ratio, 0), 1)*100 + 0.5)
	ui.Column(c).FillWidth().Gap(Space2).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
			ui.Text(c, "上下文占用").FontSize(TypeCaptionSize).TextColor(p.InkMuted).
				Grow(1).MaxLines(1)
			ui.Text(c, fmt.Sprintf("%s / %s", formatCount(used), formatCount(budget))).
				FontSize(TypeCaptionSize).TextColor(p.InkMuted).FontFeatures("tnum").MaxLines(1)
			ui.Text(c, fmt.Sprintf("%d%%", percent)).FontSize(TypeCaptionSize).FontWeight(600).
				TextColor(readout).FontFeatures("tnum").MaxLines(1)
		})
		ui.Meter(c, float64(used), 0, float64(budget), levels).Label("上下文占用").
			FillWidth().Height(6).Radius(RadiusPill).Background(p.Rule)
	})
}
