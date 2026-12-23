package app

import (
	"slices"

	"github.com/egoist/mygo/style"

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
