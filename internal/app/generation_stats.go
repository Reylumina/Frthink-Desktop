package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/llm"
)

// These are measurement windows, not interaction timings.
const (
	generationSampleEvery = 400 * time.Millisecond
	generationMinWindow   = 100 * time.Millisecond
)

// generationStats is what one turn cost: the token split the provider
// reported, the latency the stream measured and the rates derived from both.
// It is display state only; the request path never reads it.
type generationStats struct {
	Model            string
	PromptTokens     int
	CompletionTokens int
	CacheReadTokens  int
	CacheWriteTokens int
	VisibleChunks    int
	ReasoningChunks  int
	// Reported is true when the provider sent exact counts. Estimated says
	// the numbers came from the local estimator instead, and the panel
	// labels them rather than mixing them with measured values.
	Reported  bool
	Estimated bool
	TTFT      time.Duration
	Duration  time.Duration
	TPS       float64

	ContextTokens int
	ContextBudget int
	Samples       []float32

	Started    time.Time
	FirstToken time.Time
	LastToken  time.Time
	runeWeight float64
}

// CacheRate is the share of the prompt that the provider served from its
// cache. A gateway that reports no cache breakdown returns false, which the
// panel shows as a dash instead of a zero.
func (g generationStats) CacheRate() (float64, bool) {
	if !g.Reported || g.PromptTokens <= 0 || g.CacheReadTokens <= 0 {
		return 0, false
	}
	rate := float64(g.CacheReadTokens) / float64(g.PromptTokens)
	if rate > 1 {
		rate = 1
	}
	return rate, true
}

// beginGeneration resets the live counters when a turn starts. The previous
// turn stays in lastGeneration until this one finishes.
func (s *Session) beginGeneration(model string) {
	s.generation = generationStats{Model: model, Started: time.Now()}
	s.generationAt = time.Time{}
}

// noteGenerationDelta advances the live estimate. The provider's exact counts
// arrive with the finish event; until then the composer reports a local
// estimate over the time actually spent streaming.
func (s *Session) noteGenerationDelta(text string) {
	if text == "" {
		return
	}
	now := time.Now()
	stats := &s.generation
	if stats.FirstToken.IsZero() {
		stats.FirstToken = now
	}
	stats.LastToken = now
	for _, r := range text {
		stats.runeWeight += llm.Weight(r)
	}
	stats.CompletionTokens = int(math.Ceil(stats.runeWeight*1.2)) + 6
	if s.generationAt.IsZero() || now.Sub(s.generationAt) >= generationSampleEvery {
		if elapsed := now.Sub(stats.FirstToken).Seconds(); elapsed >= 0.15 {
			stats.Samples = append(stats.Samples, float32(float64(stats.CompletionTokens)/elapsed))
			if len(stats.Samples) > 48 {
				stats.Samples = stats.Samples[len(stats.Samples)-48:]
			}
		}
		s.generationAt = now
	}
}

// finishGenerationStats freezes one turn. exact carries the provider's split
// when it reported one; otherwise the estimates stay and are marked.
func (s *Session) finishGenerationStats(exact llm.UsageDetail) {
	stats := s.generation
	if stats.Started.IsZero() {
		return
	}
	if exact.Reported {
		stats.PromptTokens = exact.PromptTokens
		stats.CompletionTokens = exact.CompletionTokens
		stats.CacheReadTokens = exact.CacheReadTokens
		stats.CacheWriteTokens = exact.CacheWriteTokens
		stats.Reported = true
	} else {
		stats.Estimated = true
	}
	if stats.CompletionTokens <= 0 {
		stats.CompletionTokens = int(math.Ceil(stats.runeWeight*1.2)) + 6
	}
	stats.ContextTokens, stats.ContextBudget = s.lastRequestBudget()
	if stats.PromptTokens <= 0 && stats.ContextTokens > 0 {
		stats.PromptTokens = stats.ContextTokens
	}
	switch {
	case !stats.FirstToken.IsZero():
		stats.TTFT = stats.FirstToken.Sub(stats.Started)
		streaming := stats.LastToken.Sub(stats.FirstToken)
		if streaming > generationMinWindow && stats.CompletionTokens > 0 {
			stats.TPS = float64(stats.CompletionTokens) / streaming.Seconds()
		}
		stats.Duration = stats.LastToken.Sub(stats.Started)
	default:
		stats.Duration = time.Since(stats.Started)
		if stats.Duration > generationMinWindow && stats.CompletionTokens > 0 {
			stats.TPS = float64(stats.CompletionTokens) / stats.Duration.Seconds()
		}
	}
	s.lastGeneration = stats
	s.generation = generationStats{}
}

// lastRequestBudget reads the budget the last request snapshot recorded, so
// the panel can show how much of the context the prompt used.
func (s *Session) lastRequestBudget() (used, budget int) {
	snapshots := s.Payload.RequestSnapshots
	if len(snapshots) == 0 {
		return 0, 0
	}
	last := snapshots[len(snapshots)-1]
	return last.EstimatedInputTokens, last.InputBudgetTokens
}

// liveGenerationStats returns the numbers to show and whether they describe a
// running turn. A live turn has no provider split yet, so its cache rate is
// unknown; the TPS is measured over the stream so far.
func (a *App) liveGenerationStats(s *Session) (generationStats, bool, bool) {
	if s.Streaming {
		stats := s.generation
		if stats.Started.IsZero() {
			return stats, false, true
		}
		stats.ContextTokens, stats.ContextBudget = s.lastRequestBudget()
		if !stats.FirstToken.IsZero() {
			stats.TTFT = stats.FirstToken.Sub(stats.Started)
			if elapsed := s.generation.LastToken.Sub(stats.FirstToken).Seconds(); elapsed >= 0.15 {
				stats.TPS = float64(stats.CompletionTokens) / elapsed
			}
		}
		return stats, true, true
	}
	if s.lastGeneration.Started.IsZero() {
		return generationStats{}, false, false
	}
	return s.lastGeneration, true, false
}

// composerStatus is the capsule beside the send button. It reports the live
// turn while one runs and the previous turn after it ends. With no numbers to
// show it renders nothing, as the harness status lines do: quiet when healthy.
func (a *App) composerStatus(c *ui.Context, s *Session, narrow bool) {
	stats, hasStats, live := a.liveGenerationStats(s)
	if !hasStats {
		return
	}
	if narrow && live {
		stats.CacheReadTokens = 0
	}
	label := generationCapsuleLabel(stats, live)
	if live && a.agentMode {
		label = "Agent · " + label
	}
	anchor := generationChip(c.Key("composer-stats-chip"), label, live).Tooltip("查看生成速度、KV Cache 命中与 Token 用量")
	if anchor.Clicked() {
		next := !a.chatStatsOpen
		a.closeWriterPopovers()
		a.chatStatsOpen = next
	}
	ui.PopoverBase(c, anchor, &a.chatStatsOpen, func(panel ui.Element) {
		a.generationStatsPanel(c, stats, live, panel)
	})
}

func generationCapsuleLabel(stats generationStats, live bool) string {
	parts := make([]string, 0, 3)
	if rate, ok := stats.CacheRate(); ok {
		parts = append(parts, fmt.Sprintf("%d%%", int(rate*100+0.5)))
	}
	if stats.TPS > 0 {
		parts = append(parts, fmt.Sprintf("%.0f tok/s", stats.TPS))
	}
	if len(parts) == 0 {
		if live {
			return "生成中"
		}
		return "上一轮已结束"
	}
	if live {
		return "生成中 · " + strings.Join(parts, " · ")
	}
	return strings.Join(parts, " · ")
}

// generationChip is a quiet readout, not a second button: no border and no
// fill at rest, a field behind it on hover, and a tooltip that names the panel.
func generationChip(c *ui.Context, label string, live bool) ui.Element {
	t := c.Theme()
	p := deskPalette(t)
	button := clickableBase(c).Label("本轮生成状态").Height(24).Padding(0, Space2).
		Radius(RadiusTight).Background(ui.Transparent).Border(0, ui.Transparent).
		Transition(motionHover).Tooltip("本轮生成")
	if button.Hovered() {
		button.Background(p.Field)
	}
	button.Children(func() {
		color := p.InkTertiary
		if live {
			color = p.InkMuted
		}
		ui.Text(c, label).FontSize(TypeCaptionSize).TextColor(color).FontFeatures("tnum")
	})
	return button
}

func (a *App) generationStatsPanel(c *ui.Context, stats generationStats, live bool, panel ui.Element) {
	p := deskPalette(c.Theme())
	panel = stylePopover(c, panel, 252, Space3)
	panel.Children(func() {
		ui.Column(c).FillWidth().Gap(Space3).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "本轮生成").FontSize(TypeSmallSize).FontWeight(600).Grow(1)
				if live {
					ui.Text(c, "进行中").FontSize(TypeMicroSize).TextColor(p.Accent)
				} else if stats.Estimated {
					ui.Text(c, "含估算").FontSize(TypeMicroSize).TextColor(p.InkTertiary)
				}
				if iconButton(c, iconX, "收起").Clicked() {
					a.chatStatsOpen = false
				}
			})
			ui.Column(c).FillWidth().Children(func() {
				statLine(c, "模型", stats.Model)
				statLine(c, "输出速度", rateLabel(stats.TPS))
				statLine(c, "首字延迟", durationLabel(stats.TTFT))
				statLine(c, "耗时", durationLabel(stats.Duration))
			})
			divider(c)
			ui.Column(c).FillWidth().Children(func() {
				statLine(c, "输出", tokenLabel(stats.CompletionTokens))
				statLine(c, "输入", tokenLabel(stats.PromptTokens))
				a.cacheBar(c, stats)
			})
			a.contextBar(c, stats)
		})
	})
}

func statLine(c *ui.Context, label, value string) {
	p := deskPalette(c.Theme())
	ui.Row(c).FillWidth().Height(24).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(TypeMicroSize).TextColor(p.InkMuted).Grow(1)
		if value == "" {
			value = "—"
		}
		ui.Text(c, value).FontSize(TypeCaptionSize).TextColor(p.Ink).FontFeatures("tnum").MaxLines(1)
	})
}

func (a *App) cacheBar(c *ui.Context, stats generationStats) {
	p := deskPalette(c.Theme())
	rate, ok := stats.CacheRate()
	if !ok {
		statLine(c, "缓存命中", "—")
		return
	}
	ui.Column(c).FillWidth().Gap(Space1).Children(func() {
		ui.Row(c).FillWidth().Height(24).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "缓存命中").FontSize(TypeMicroSize).TextColor(p.InkMuted).Grow(1)
			ui.Text(c, fmt.Sprintf("%d%%", int(rate*100+0.5))).FontSize(TypeCaptionSize).
				TextColor(p.Ink).FontFeatures("tnum")
		})
		hit := float32(rate * 100)
		ui.Row(c).FillWidth().Height(4).Radius(RadiusPill).Background(p.Rule).Clip().Children(func() {
			if hit > 0 {
				ui.Box(c).Grow(hit).FillHeight().Background(cacheHitColor(p))
			}
			if hit < 100 {
				ui.Box(c).Grow(100 - hit).FillHeight()
			}
		})
		ui.Text(c, fmt.Sprintf("命中 %s · 未命中 %s",
			tokenLabel(stats.CacheReadTokens), tokenLabel(stats.PromptTokens-stats.CacheReadTokens))).
			FontSize(TypeMicroSize).TextColor(p.InkTertiary).FontFeatures("tnum")
	})
}

func (a *App) contextBar(c *ui.Context, stats generationStats) {
	p := deskPalette(c.Theme())
	if stats.ContextBudget <= 0 {
		statLine(c, "上下文", "—")
		return
	}
	ratio := float64(stats.ContextTokens) / float64(stats.ContextBudget)
	if ratio > 1 {
		ratio = 1
	}
	percent := int(ratio*100 + 0.5)
	fill, readout := p.ChartContext, p.Ink
	if ratio >= 0.9 {
		fill, readout = p.Warning, p.Warning
	}
	ui.Column(c).FillWidth().Gap(Space1).Children(func() {
		ui.Row(c).FillWidth().Height(24).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "上下文占用").FontSize(TypeMicroSize).TextColor(p.InkMuted).Grow(1)
			ui.Text(c, fmt.Sprintf("%d%%", percent)).FontSize(TypeCaptionSize).
				TextColor(readout).FontFeatures("tnum")
		})
		ui.Row(c).FillWidth().Height(4).Radius(RadiusPill).Background(p.Rule).Clip().Children(func() {
			if percent > 0 {
				ui.Box(c).Grow(float32(percent)).FillHeight().Background(fill)
			}
			if percent < 100 {
				ui.Box(c).Grow(float32(100 - percent)).FillHeight()
			}
		})
		ui.Text(c, fmt.Sprintf("%s / %s token", formatTokens(stats.ContextTokens), formatTokens(stats.ContextBudget))).
			FontSize(TypeMicroSize).TextColor(p.InkTertiary).FontFeatures("tnum")
	})
}

func rateLabel(tps float64) string {
	if tps <= 0 {
		return ""
	}
	return fmt.Sprintf("%.0f tok/s", tps)
}

func durationLabel(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	if d < 10*time.Second {
		return fmt.Sprintf("%.2fs", d.Seconds())
	}
	return fmt.Sprintf("%.1fs", d.Seconds())
}

func tokenLabel(count int) string {
	if count <= 0 {
		return ""
	}
	return formatTokens(count) + " token"
}

func formatTokens(count int) string {
	if count < 1000 {
		return fmt.Sprintf("%d", count)
	}
	return fmt.Sprintf("%.1fk", float64(count)/1000)
}
