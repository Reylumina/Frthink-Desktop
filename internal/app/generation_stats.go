package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/llm"
	"frthink/internal/kit"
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
func (a *App) composerStatus(s *Session, narrow bool) {
	if s.Streaming {
		ui.Dynamic(func() {
			s.streamSignal().Get()
			a.composerStatusBody(s, narrow)
		})
		return
	}
	a.composerStatusBody(s, narrow)
}

func (a *App) composerStatusBody(s *Session, narrow bool) {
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
	anchor := generationChip(label, live).Key("composer-stats-chip").Tooltip("查看生成速度、KV Cache 命中与 Token 用量")
	anchor.OnClick(func() {
		next := !a.chatStatsOpen
		a.closeWriterPopovers()
		a.chatStatsOpen = next
		a.Invalidate()
	})
	kit.PopoverBase(anchor, &a.chatStatsOpen, func(panel ui.Element) {
		a.generationStatsPanel(stats, live, panel)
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
func generationChip(label string, live bool) ui.Element {
	c := ui.Current()
	button := clickableBase().Label("本轮生成状态").Style(
		style.Height(24),
		style.Padding(0, Space2),
		style.Radius(RadiusTight),
		style.Background(style.Transparent),
		style.BorderWidth(0),
		style.BorderColor(style.Transparent),
		deskStyle(c, func(p palette) style.Attr {
			return style.Hover(style.Background(p.Field))
		}),
		motionHover,
	).Tooltip("本轮生成")
	button.Children(func() {
		ui.Text(label).Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color {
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

func (a *App) generationStatsPanel(stats generationStats, live bool, panel ui.Element) {
	c := ui.Current()
	panel = stylePopover(panel, 252, Space3)
	panel.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space3)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				ui.Text("本轮生成").Style(style.FontSize(TypeSmallSize), style.FontWeight(600), style.Grow(1))
				if live {
					ui.Text("进行中").Style(
						style.FontSize(TypeMicroSize),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.Accent })),
					)
				} else if stats.Estimated {
					ui.Text("含估算").Style(
						style.FontSize(TypeMicroSize),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
					)
				}
				iconButton(iconX, "收起").OnClick(func() {
					a.chatStatsOpen = false
					a.Invalidate()
				})
			})
			ui.Column().Style(style.Width(style.Fill)).Children(func() {
				statLine("模型", stats.Model)
				statLine("输出速度", rateLabel(stats.TPS))
				statLine("首字延迟", durationLabel(stats.TTFT))
				statLine("耗时", durationLabel(stats.Duration))
			})
			divider()
			ui.Column().Style(style.Width(style.Fill)).Children(func() {
				statLine("输出", tokenLabel(stats.CompletionTokens))
				statLine("输入", tokenLabel(stats.PromptTokens))
				a.cacheBar(stats)
			})
			a.contextBar(stats)
		})
	})
}

func statLine(label, value string) {
	c := ui.Current()
	ui.Row().Style(style.Width(style.Fill), style.Height(24), style.Align(style.Center)).Children(func() {
		ui.Text(label).Style(
			style.FontSize(TypeMicroSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			style.Grow(1),
		)
		if value == "" {
			value = "—"
		}
		ui.Text(value).Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
			style.FontFeatures("tnum"),
			style.MaxLines(1),
		)
	})
}

func (a *App) cacheBar(stats generationStats) {
	c := ui.Current()
	rate, ok := stats.CacheRate()
	if !ok {
		statLine("缓存命中", "—")
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space1)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(24), style.Align(style.Center)).Children(func() {
			ui.Text("缓存命中").Style(
				style.FontSize(TypeMicroSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.Grow(1),
			)
			ui.Textf("%d%%", int(rate*100+0.5)).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
				style.FontFeatures("tnum"),
			)
		})
		hit := float32(rate * 100)
		ui.Row().Style(
			style.Width(style.Fill),
			style.Height(4),
			style.Radius(RadiusPill),
			style.Background(deskColor(c, func(p palette) style.Color { return p.Rule })),
			style.Overflow(style.Clip),
		).Children(func() {
			if hit > 0 {
				ui.Box().Style(
					style.Grow(hit),
					style.Height(style.Fill),
					style.Background(deskColor(c, cacheHitColor)),
				)
			}
			if hit < 100 {
				ui.Box().Style(style.Grow(100-hit), style.Height(style.Fill))
			}
		})
		ui.Textf("命中 %s · 未命中 %s",
			tokenLabel(stats.CacheReadTokens), tokenLabel(stats.PromptTokens-stats.CacheReadTokens)).Style(
			style.FontSize(TypeMicroSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
			style.FontFeatures("tnum"),
		)
	})
}

func (a *App) contextBar(stats generationStats) {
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
	fill := deskColor(c, func(p palette) style.Color {
		if ratio >= 0.9 {
			return p.Warning
		}
		return p.ChartContext
	})
	readout := deskColor(c, func(p palette) style.Color {
		if ratio >= 0.9 {
			return p.Warning
		}
		return p.Ink
	})
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space1)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(24), style.Align(style.Center)).Children(func() {
			ui.Text("上下文占用").Style(
				style.FontSize(TypeMicroSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.Grow(1),
			)
			ui.Textf("%d%%", percent).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(readout),
				style.FontFeatures("tnum"),
			)
		})
		ui.Row().Style(
			style.Width(style.Fill),
			style.Height(4),
			style.Radius(RadiusPill),
			style.Background(deskColor(c, func(p palette) style.Color { return p.Rule })),
			style.Overflow(style.Clip),
		).Children(func() {
			if percent > 0 {
				ui.Box().Style(style.Grow(float32(percent)), style.Height(style.Fill), style.Background(fill))
			}
			if percent < 100 {
				ui.Box().Style(style.Grow(float32(100-percent)), style.Height(style.Fill))
			}
		})
		ui.Textf("%s / %s token", formatTokens(stats.ContextTokens), formatTokens(stats.ContextBudget)).Style(
			style.FontSize(TypeMicroSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
			style.FontFeatures("tnum"),
		)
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
