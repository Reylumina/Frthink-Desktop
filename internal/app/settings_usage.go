package app

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

// The usage card is the settings page's one visualization. It shows the
// lifetime figure, the current book's last request split into input, output and
// context, and how much of the conversation each turn asked for. Every figure
// comes from numbers the app already keeps or estimates from the text it holds;
// the card invents no history.

func (a *App) tokenUsageCard(c *ui.Context) {
	p := deskPalette(c.Theme())
	moduleCard(c, moduleHead{Title: "用量概览", Hint: "跨书累计，清零只影响统计。"}, func() {
		ui.Row(c).FillWidth().AlignItems(ui.End).Gap(Space3).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, formatCount(a.settings.TokenUsageTotal)).FontSize(TypeTitleSize).
					FontWeight(600).FontFeatures("tnum").MaxLines(1)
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
		if totalCache := a.settings.GlobalPromptCacheHitTokens + a.settings.GlobalPromptCacheMissTokens; totalCache > 0 {
			hitRate := float64(a.settings.GlobalPromptCacheHitTokens) * 100 / float64(totalCache)
			divider(c)
			cacheSummary := fmt.Sprintf("%s / %s（%.1f%%）",
				formatCount(int(a.settings.GlobalPromptCacheHitTokens)),
				formatCount(int(a.settings.GlobalPromptCacheMissTokens)),
				hitRate)
			if a.settings.GlobalCacheMetricsRequests > 0 {
				cacheSummary += fmt.Sprintf(" · %d 次请求", a.settings.GlobalCacheMetricsRequests)
			}
			settingsValueRow(c, "KV Cache 命中 / 未命中", cacheSummary)
		}
		s := a.session
		if s == nil {
			ui.Text(c, "打开一本书后，这里会显示本次会话的输入、输出与上下文占用。").
				FontSize(TypeCaptionSize).TextColor(p.InkMuted)
			return
		}
		s.usageFloor = a.settings.UsageResetFloors[s.Project.ID]
		stats := s.lastGeneration
		bars := sessionTurnUsage(s)
		if stats.PromptTokens <= 0 && stats.CompletionTokens <= 0 && turnUsageTotal(bars) <= 0 {
			ui.Text(c, "在码字机里完成一次回复后，这里会显示本次会话的用量。").
				FontSize(TypeCaptionSize).TextColor(p.InkMuted)
			return
		}
		if total := turnUsageTotal(bars); total > 0 {
			divider(c)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "本对话各轮输出（估算）").FontSize(TypeCaptionSize).TextColor(p.InkMuted).Grow(1)
				ui.Text(c, fmt.Sprintf("%d 轮", len(bars))).FontSize(TypeMicroSize).TextColor(p.InkTertiary)
			})
			a.turnUsageBars(c, bars, p)
			body, thinking := turnUsageSum(bars, false), turnUsageSum(bars, true)
			ui.Row(c).FillWidth().Gap(Space2).Children(func() {
				a.tokenLegend(c, p.ChartOutput, "正文", body, total, p)
				a.tokenLegend(c, p.ChartInput, "思考", thinking, total, p)
			})
		}
		if stats.PromptTokens <= 0 && stats.CompletionTokens <= 0 {
			return
		}
		divider(c)
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(Space4).Children(func() {
			a.usageTile(c, p.ChartInput, "输入", formatCount(stats.PromptTokens), "上一次请求")
			a.usageTile(c, p.ChartOutput, "输出", formatCount(stats.CompletionTokens), "上一次请求")
			if stats.ContextBudget > 0 {
				a.usageTile(c, p.ChartContext, "上下文",
					fmt.Sprintf("%s / %s", formatCount(stats.ContextTokens), formatCount(stats.ContextBudget)),
					"占用模型窗口")
			}
		})
		if stats.ContextTokens > 0 && stats.ContextBudget > 0 {
			divider(c)
			a.contextMeter(c, stats.ContextTokens, stats.ContextBudget, p)
		}
	})
}

// usageTile is one series of the last request: a colored dot, a figure and the
// scope it was measured over.
func (a *App) usageTile(c *ui.Context, color ui.Color, label, value, caption string) {
	p := deskPalette(c.Theme())
	ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
		ui.Row(c).Gap(Space1).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(8, 8).Radius(2).Background(color)
			ui.Text(c, label).FontSize(TypeCaptionSize).TextColor(p.InkMuted)
		})
		ui.Text(c, value).FontSize(TypeUISize).FontWeight(600).FontFeatures("tnum").MaxLines(1)
		ui.Text(c, caption).FontSize(TypeMicroSize).TextColor(p.InkTertiary)
	})
}

// turnBar is one reply on the chart: the prose it wrote and the thinking it did.
type turnBar struct {
	body      int
	reasoning int
}

// sessionTurnUsage estimates what each reply in the open conversation asked
// for. The archive keeps no token counts per turn, so the figures come from the
// same estimator the transcript footer uses; the card says 估算 rather than
// presenting them as billed numbers. The card shows at most 16 bars, so the
// scan walks backwards and stops at 16 instead of estimating the whole
// conversation on every frame.
func sessionTurnUsage(s *Session) []turnBar {
	const most = 16
	start := min(max(s.usageFloor, 0), len(s.Payload.Messages))
	bars := make([]turnBar, 0, most)
	for i := len(s.Payload.Messages) - 1; i >= start && len(bars) < most; i-- {
		message := &s.Payload.Messages[i]
		if message.Role != models.RoleAssistant {
			continue
		}
		bar := turnBar{body: llm.Estimate(message.Content()), reasoning: llm.Estimate(message.Reasoning())}
		if bar.body+bar.reasoning <= 0 {
			continue
		}
		bars = append(bars, bar)
	}
	slices.Reverse(bars)
	return bars
}

func turnUsageTotal(bars []turnBar) int { return turnUsageSum(bars, false) + turnUsageSum(bars, true) }

func turnUsageSum(bars []turnBar, reasoning bool) int {
	total := 0
	for _, bar := range bars {
		if reasoning {
			total += bar.reasoning
			continue
		}
		total += bar.body
	}
	return total
}

// turnUsageBars draws the conversation as stacked columns: prose at the base in
// the output color, the thinking that produced it above it in the input color.
// The tallest turn sets the ceiling, so the chart shows the shape of the
// conversation rather than an absolute scale the reader would have to calibrate.
func (a *App) turnUsageBars(c *ui.Context, bars []turnBar, p palette) {
	if len(bars) == 0 {
		return
	}
	ceiling := 1
	for _, bar := range bars {
		if v := bar.body + bar.reasoning; v > ceiling {
			ceiling = v
		}
	}
	ui.Box(c).FillWidth().Height(64).Draw(func(painter *ui.Painter, r ui.Rect) {
		gap := float32(Space1)
		width := (r.W - gap*float32(len(bars)-1)) / float32(len(bars))
		if width < 2 {
			gap = 1
			width = (r.W - gap*float32(len(bars)-1)) / float32(len(bars))
		}
		if width < 1 {
			width = 1
		}
		for i, bar := range bars {
			x := r.X + float32(i)*(width+gap)
			top := r.Y + r.H
			if bodyH := r.H * float32(bar.body) / float32(ceiling); bodyH > 0 {
				painter.Fill(ui.Rect{X: x, Y: top - bodyH, W: width, H: bodyH}, p.ChartOutput, 2)
				top -= bodyH
			}
			if reasonH := r.H * float32(bar.reasoning) / float32(ceiling); reasonH > 0 {
				painter.Fill(ui.Rect{X: x, Y: top - reasonH, W: width, H: reasonH}, p.ChartInput, 2)
			}
		}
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
		Padding(Space2, Space3).Radius(RadiusControl).Background(p.Field).Children(func() {
		ui.Box(c).Width(8).Height(8).Radius(4).Background(color)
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
	levels := &ui.MeterLevels{
		Warning:       0.9 * float64(budget),
		Critical:      float64(budget),
		NormalColor:   p.ChartContext,
		WarningColor:  p.Warning,
		CriticalColor: p.Warning,
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
		ui.Text(c, "上下文").FontSize(TypeCaptionSize).TextColor(p.InkMuted).Width(52)
		ui.Meter(c, float64(used), 0, float64(budget), levels).Label("上下文占用").
			Grow(1).Height(6).Radius(3).Background(p.Field)
		ui.Text(c, fmt.Sprintf("%s / %s", formatCount(used), formatCount(budget))).
			FontSize(TypeCaptionSize).TextColor(p.InkMuted).FontFeatures("tnum")
	})
}
