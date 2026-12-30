package app

import (
	"slices"

	"github.com/egoist/mygo/style"

	"frthink/internal/app/settingsview"
	"frthink/internal/app/usagechart"
	"frthink/internal/core/models"
)

// The app keeps these thin aliases so existing app tests can still address the
// chart geometry and color by their historical names; the implementation lives
// in internal/app/usagechart.
const (
	cacheRingSize   float32 = usagechart.CacheRingSize
	cacheRingInset  float32 = usagechart.CacheRingInset
	cacheRingInner  float32 = usagechart.CacheRingInner
	turnChartHeight float32 = usagechart.TurnChartHeight
)

func cacheHitColor(p palette) style.Color { return usagechart.CacheHitColor(p) }

// turnBar is one reply's estimated token split in the app's own vocabulary;
// chartBars maps it into the usagechart package's TurnBar.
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
		streaming := s.Streaming && s.StreamingMessageID == message.ID
		entry := bufferedMessageTokens(s, message, streaming)
		bar := turnBar{body: entry.bodyTokens, reasoning: entry.reasoningTokens}
		if bar.body+bar.reasoning <= 0 {
			continue
		}
		bars = append(bars, bar)
	}
	slices.Reverse(bars)
	return bars
}

func chartBars(bars []turnBar) []usagechart.TurnBar {
	out := make([]usagechart.TurnBar, len(bars))
	for i, bar := range bars {
		out[i] = usagechart.TurnBar{Body: bar.body, Reasoning: bar.reasoning}
	}
	return out
}

func (c *settingsController) tokenUsageCard() {
	a := c.app
	var bars []usagechart.TurnBar
	settingsview.UsageCard(settingsview.UsageProps{
		Rev: &c.usageRev,
		Snapshot: func() settingsview.UsageSnapshot {
			bars = nil
			snap := settingsview.UsageSnapshot{
				TotalTokens:         a.settings.TokenUsageTotal,
				CacheHitTokens:      int(a.settings.GlobalPromptCacheHitTokens),
				CacheMissTokens:     int(a.settings.GlobalPromptCacheMissTokens),
				CacheMetricRequests: int(a.settings.GlobalCacheMetricsRequests),
			}
			s := a.session
			if s == nil {
				return snap
			}
			s.usageFloor = a.settings.UsageResetFloors[s.Project.ID]
			stats := s.lastGeneration
			snap.HasSession = true
			snap.LastStats = settingsview.UsageStats{
				PromptTokens:     stats.PromptTokens,
				CompletionTokens: stats.CompletionTokens,
				ContextTokens:    stats.ContextTokens,
				ContextBudget:    stats.ContextBudget,
			}
			bars = chartBars(sessionTurnUsage(s))
			snap.TurnTotal = usagechart.TurnUsageTotal(bars)
			return snap
		},
		OnReset: func() {
			a.confirm.ask("清零累计 Token 用量？", "只清空统计数字，不影响任何正文。", true, func() {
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
				a.providerCtrl.SaveSettings()
				writeSignal(a, &c.usageRev, c.usageRev.Peek()+1)
				a.Toast("累计用量已清零")
			})
		},
		RenderCache:        usagechart.CacheBreakdown,
		RenderEmpty:        usagechart.EmptyState,
		RenderTurnChart:    func(total int) { usagechart.TurnUsageChart(bars, total) },
		RenderContextMeter: usagechart.ContextMeter,
		RenderLegendDot:    func(color func() style.Color, size float32) { usagechart.LegendDot(color, size) },
	})
}
