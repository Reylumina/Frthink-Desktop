package app

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
			a.cacheBreakdown(int(hit), int(miss),
				int(a.settings.GlobalCacheMetricsRequests), int(totalCache))
		}
		s := a.session
		if s == nil {
			divider()
			emptyState(iconStorage, "还没有打开的书",
				"打开一本书后，这里会显示本次会话的输入、输出与上下文占用。", "", nil)
			return
		}
		s.usageFloor = a.settings.UsageResetFloors[s.Project.ID]
		stats := s.lastGeneration
		bars := sessionTurnUsage(s)
		if stats.PromptTokens <= 0 && stats.CompletionTokens <= 0 && turnUsageTotal(bars) <= 0 {
			divider()
			emptyState(iconStorage, "本次会话还没有用量",
				"在码字机里完成一次回复后，这里会显示本次会话的用量。", "", nil)
			return
		}
		if total := turnUsageTotal(bars); total > 0 {
			divider()
			a.turnUsageChart(bars, total)
		}
		if stats.PromptTokens <= 0 && stats.CompletionTokens <= 0 {
			return
		}
		divider()
		a.lastRequestUsage(stats)
	})
}

// cacheBreakdown renders the global cache split as Trama's breakdown does: the
// hit rate in the middle of a donut, the two shares as aligned legend rows.
func (a *App) cacheBreakdown(hit, miss, requests, total int) {
	c := ui.Current()
	hitShare := float64(hit) / float64(total)
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(Space2),
	).Children(func() {
		ui.Text("KV Cache 命中 / 未命中").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			style.Grow(1),
			style.MaxLines(1),
		)
		if requests > 0 {
			ui.Textf("%d 次请求", requests).Style(
				style.FontSize(TypeMicroSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				style.FontFeatures("tnum"),
			)
		}
	})
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(Space4),
	).Children(func() {
		ui.Box().Style(
			style.Width(cacheRingSize),
			style.Height(cacheRingSize),
			style.NoShrink(true),
		).Children(func() {
			ui.Box().Style(absoluteFillStyle).Draw(func(painter *ui.Painter, r ui.Rect) {
				drawCacheRing(painter, r, deskPalette(painter.Theme()), float32(hitShare))
			})
			ui.Column().Style(
				absoluteFillStyle,
				style.Align(style.Center),
				style.Justify(style.Center),
			).Children(func() {
				ui.Textf("%.0f%%", hitShare*100).Style(
					style.FontSize(TypeSubtitleSize),
					style.FontWeight(600),
					style.LineHeight(TypeTightLine),
					style.FontFeatures("tnum"),
					style.MaxLines(1),
				)
				ui.Text("缓存命中").Style(
					style.FontSize(TypeMicroSize),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
					style.MaxLines(1),
				)
			})
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(Space2)).Children(func() {
			cacheLegendRow(c, deskColor(c, cacheHitColor), "命中", hit, total)
			cacheLegendRow(c, deskColor(c, func(p palette) style.Color { return p.ChartInput }), "未命中", miss, total)
		})
	})
}

// cacheLegendRow is one share of the cache ring: a dot, a label and a
// right-aligned tabular count over its percentage.
func cacheLegendRow(c *ui.Context, color func() style.Color, label string, count, total int) {
	share := float64(count) * 100 / float64(total)
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
		legendDot(color, 8)
		ui.Text(label).Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			style.Grow(1),
			style.MaxLines(1),
		)
		ui.Column().Style(style.Gap(1), style.Align(style.End)).Children(func() {
			ui.Text(formatCount(count)).Style(
				style.FontSize(TypeSmallSize),
				style.FontWeight(600),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
				style.FontFeatures("tnum"),
				style.MaxLines(1),
			)
			ui.Textf("%.0f%%", share).Style(
				style.FontSize(TypeMicroSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				style.FontFeatures("tnum"),
				style.MaxLines(1),
			)
		})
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
		a.contextMeter(stats.ContextTokens, stats.ContextBudget)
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
			legendDot(color, 7)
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

// turnUsageChart draws the conversation as a stacked column chart: prose at
// the base in the output color, the thinking that produced it above in the
// input color. The header turns into a readout under the pointer and the
// other bars dim, so one turn can be inspected without labels crowding the
// plot.
func (a *App) turnUsageChart(bars []turnBar, total int) {
	if len(bars) == 0 {
		return
	}
	c := ui.Current()
	head := ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2))
	ceiling := turnUsageCeiling(bars)
	hovered := ui.NewSignal(-1)

	ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(Space2)).Children(func() {
		ui.Column().Style(
			style.Width(Space10),
			style.Height(turnChartHeight),
			style.Justify(style.SpaceBetween),
			style.Align(style.End),
		).Children(func() {
			ui.Text(turnAxisCount(ceiling)).Style(
				style.FontSize(TypeMicroSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				style.FontFeatures("tnum"),
			)
			ui.Text(turnAxisCount(ceiling/2)).Style(
				style.FontSize(TypeMicroSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				style.FontFeatures("tnum"),
			)
			ui.Text("0").Style(
				style.FontSize(TypeMicroSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
				style.FontFeatures("tnum"),
			)
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			plot := ui.Box().Style(style.Width(style.Fill), style.Height(turnChartHeight))
			plot.Draw(func(painter *ui.Painter, r ui.Rect) {
				paintTurnUsagePlot(painter, r, bars, ceiling, hovered.Peek(), deskPalette(painter.Theme()))
			})
			plot.OnPointerMove(func(x, _ float32) {
				w := plot.LayoutBounds().W
				if w > 0 {
					hovered.Set(turnBarAt(x, w, len(bars)))
				}
			})
			plot.OnHover(func(in bool) {
				if !in {
					hovered.Set(-1)
				}
			})
			ui.Effect(func() {
				hovered.Get()
				plot.Repaint()
			})
			ui.Row().Style(
				style.Width(style.Fill),
				style.Align(style.Center),
				style.Justify(style.SpaceBetween),
			).Children(func() {
				for _, tick := range turnAxisTicks(len(bars)) {
					ui.Text(tick).Style(
						style.FontSize(TypeMicroSize),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
						style.FontFeatures("tnum"),
					)
				}
			})
		})
	})

	head.Children(func() {
		ui.Text(func() string {
			index := hovered.Get()
			if index >= 0 && index < len(bars) {
				bar := bars[index]
				return fmt.Sprintf("第 %d 轮 · 正文 %s · 思考 %s",
					index+1, formatCount(bar.body), formatCount(bar.reasoning))
			}
			return "本对话各轮输出（估算）"
		}).Style(
			style.FontSize(TypeCaptionSize),
			style.FontFeatures("tnum"),
			style.Grow(1),
			style.MaxLines(1),
			style.TextColor(func() style.Color {
				p := deskPalette(c.Theme())
				if index := hovered.Get(); index >= 0 && index < len(bars) {
					return p.Ink
				}
				return p.InkMuted
			}),
		)
		ui.Textf("%d 轮", len(bars)).Style(
			style.FontSize(TypeMicroSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
			style.FontFeatures("tnum"),
		)
	})

	body, thinking := turnUsageSum(bars, false), turnUsageSum(bars, true)
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
		a.tokenLegend(deskColor(c, func(p palette) style.Color { return p.ChartOutput }), "正文", body, total)
		a.tokenLegend(deskColor(c, func(p palette) style.Color { return p.ChartInput }), "思考", thinking, total)
	})
}

// tokenLegend is one chip under the turn chart: the series color, its name,
// its estimated tokens and its share of the chart. Two equal chips share the row
// so the legend reads as a pair rather than a loose caption.
func (a *App) tokenLegend(color func() style.Color, label string, value, total int) {
	c := ui.Current()
	share := 0
	if total > 0 {
		share = int(float64(value)*100/float64(total) + 0.5)
	}
	ui.Row().Style(
		style.Grow(1),
		style.MinWidth(0),
		style.Gap(Space2),
		style.Align(style.Center),
		style.Padding(Space2, Space3),
		style.Radius(RadiusControl),
		style.Background(deskColor(c, func(p palette) style.Color { return p.Field })),
		style.BorderWidth(1),
		style.BorderColor(deskColor(c, func(p palette) style.Color { return p.RuleFaint })),
	).Children(func() {
		legendDot(color, 8)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
			ui.Text(label).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.MaxLines(1),
			)
			ui.Text(formatCount(value)).Style(
				style.FontSize(TypeUISize),
				style.FontWeight(600),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
				style.FontFeatures("tnum"),
				style.MaxLines(1),
			)
		})
		ui.Textf("%d%%", share).Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
			style.FontFeatures("tnum"),
		)
	})
}

// contextMeter is the last request's context against the model's window. It
// turns the warning color past 90%, where the writer is close to trimming.
func (a *App) contextMeter(used, budget int) {
	if budget <= 0 {
		return
	}
	c := ui.Current()
	ratio := float64(used) / float64(budget)
	readout := deskColor(c, func(p palette) style.Color {
		if ratio >= 0.9 {
			return p.Warning
		}
		return p.InkMuted
	})
	percent := int(min(max(ratio, 0), 1)*100 + 0.5)
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
			ui.Text("上下文占用").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.Grow(1),
				style.MaxLines(1),
			)
			ui.Textf("%s / %s", formatCount(used), formatCount(budget)).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.FontFeatures("tnum"),
				style.MaxLines(1),
			)
			ui.Textf("%d%%", percent).Style(
				style.FontSize(TypeCaptionSize),
				style.FontWeight(600),
				style.TextColor(readout),
				style.FontFeatures("tnum"),
				style.MaxLines(1),
			)
		})
		ui.Dynamic(func() {
			p := deskPalette(c.Theme())
			levels := &ui.MeterLevels{
				Warning:       0.9 * float64(budget),
				Critical:      float64(budget),
				NormalColor:   p.ChartContext,
				WarningColor:  p.Warning,
				CriticalColor: p.Warning,
			}
			ui.Meter(float64(used), 0, float64(budget), levels).Label("上下文占用").Style(
				style.Width(style.Fill),
				style.Height(6),
				style.Radius(RadiusPill),
				style.Background(p.Rule),
			)
		})
	})
}

// legendDot is the small colored dot keying a chart series or cache share.
func legendDot(color func() style.Color, size float32) ui.Element {
	return ui.Box().Style(
		style.Width(size),
		style.Height(size),
		style.Radius(RadiusPill),
		style.Background(color),
		style.NoShrink(true),
	)
}
