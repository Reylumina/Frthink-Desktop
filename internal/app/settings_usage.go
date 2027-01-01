package app

import (
	"slices"

	"frthink/internal/app/settingsview"
	"frthink/internal/app/usagechart"
	"frthink/internal/core/models"
)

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

type tokenUsageCardState struct {
	settings   *settingsPort
	controller *settingsController
}

func (s *tokenUsageCardState) Snapshot() settingsview.UsageSnapshot {
	a := s.settings
	snap := settingsview.UsageSnapshot{
		TotalTokens:         a.settings.TokenUsageTotal,
		CacheHitTokens:      int(a.settings.GlobalPromptCacheHitTokens),
		CacheMissTokens:     int(a.settings.GlobalPromptCacheMissTokens),
		CacheMetricRequests: int(a.settings.GlobalCacheMetricsRequests),
	}
	session := a.session
	if session == nil {
		return snap
	}
	session.usageFloor = a.settings.UsageResetFloors[session.Project.ID]
	stats := session.lastGeneration
	snap.HasSession = true
	snap.LastStats = settingsview.UsageStats{
		PromptTokens:     stats.PromptTokens,
		CompletionTokens: stats.CompletionTokens,
		ContextTokens:    stats.ContextTokens,
		ContextBudget:    stats.ContextBudget,
	}
	snap.TurnBars = chartBars(sessionTurnUsage(session))
	snap.TurnTotal = usagechart.TurnUsageTotal(snap.TurnBars)
	return snap
}

func (s *tokenUsageCardState) Reset() {
	a := s.settings
	a.confirm.ask("清零累计 Token 用量？", "只清空统计数字，不影响任何正文。", true, func() {
		a.settings.TokenUsageTotal = 0
		a.settings.GlobalPromptCacheHitTokens = 0
		a.settings.GlobalPromptCacheMissTokens = 0
		a.settings.GlobalCacheMetricsRequests = 0
		if session := a.session; session != nil {
			session.lastGeneration = generationStats{}
			if a.settings.UsageResetFloors == nil {
				a.settings.UsageResetFloors = map[string]int{}
			}
			a.settings.UsageResetFloors[session.Project.ID] = len(session.Payload.Messages)
			session.usageFloor = len(session.Payload.Messages)
		}
		a.providerCtrl.SaveSettings()
		writeSignal(a, &s.controller.usageRev, s.controller.usageRev.Peek()+1)
		a.Toast("累计用量已清零")
	})
}

func (c *settingsController) tokenUsageCard() {
	state := &tokenUsageCardState{settings: c.app, controller: c}
	settingsview.UsageCard(settingsview.UsageProps{
		Rev:    &c.usageRev,
		Source: state,
	})
}

func (c *settingsController) RenderUsageCard() {
	c.tokenUsageCard()
}
