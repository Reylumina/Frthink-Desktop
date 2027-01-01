package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/writerview"
	"frthink/internal/engine/runtime"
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
	RetryCount       int
	FinishReason     string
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

func (g generationStats) snapshot(live, agentMode bool) writerview.StatsSnapshot {
	return writerview.StatsSnapshot{
		Model:            g.Model,
		PromptTokens:     g.PromptTokens,
		CompletionTokens: g.CompletionTokens,
		CacheReadTokens:  g.CacheReadTokens,
		CacheWriteTokens: g.CacheWriteTokens,
		Reported:         g.Reported,
		Estimated:        g.Estimated,
		TTFT:             g.TTFT,
		Duration:         g.Duration,
		TPS:              g.TPS,
		ContextTokens:    g.ContextTokens,
		ContextBudget:    g.ContextBudget,
		Live:             live,
		AgentMode:        agentMode,
	}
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
		stats.runeWeight += runtime.RuneWeight(r)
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
func (s *Session) finishGenerationStats(exact runtime.UsageDetail) {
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
func (c *writerController) liveGenerationStats(s *Session) (generationStats, bool, bool) {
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
func (c *writerController) composerStatus(s *Session, narrow bool) {
	if s.Streaming {
		ui.Dynamic(func() {
			s.streamSignal().Get()
			c.composerStatusBody(s, narrow)
		})
		return
	}
	c.composerStatusBody(s, narrow)
}

func (c *writerController) composerStatusBody(s *Session, narrow bool) {
	a := c.app
	stats, hasStats, live := c.liveGenerationStats(s)
	if !hasStats {
		return
	}
	if narrow && live {
		stats.CacheReadTokens = 0
	}
	snap := stats.snapshot(live, a.settingsCtrl.agentMode)
	label := writerview.CapsuleLabel(snap)
	anchor := writerview.Chip(label, live).Key("composer-stats-chip").Tooltip("查看生成速度、KV Cache 命中与 Token 用量")
	anchor.OnClick(func() {
		next := !c.chatStatsOpen.Peek()
		c.closeWriterPopovers()
		writeSignal(a, c.chatStatsOpen, next)
	})
	kit.PopoverBase(anchor, c.chatStatsOpen, func(panel ui.Element) {
		writerview.StatsPanel(panel, writerview.StatsPanelProps{
			Stats:   snap,
			Actions: c,
		})
	})
}

func (c *writerController) CloseStats() {
	writeSignal(c.app, c.chatStatsOpen, false)
}
