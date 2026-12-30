// Package runtime owns provider operations, token/budget estimation, the
// PC Core server host, and resumable multi-stage pipelines without UI imports.
package runtime

import (
	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

// UsageDetail holds provider-reported token counts for a single request.
// PromptTokens includes cached tokens; CacheReadTokens is the cached portion.
type UsageDetail struct {
	PromptTokens     int
	CompletionTokens int
	CacheReadTokens  int
	CacheWriteTokens int
	Reported         bool
}

// UsageDetailFromLLM converts a core/llm UsageDetail into runtime.UsageDetail.
func UsageDetailFromLLM(d llm.UsageDetail) UsageDetail {
	return UsageDetail{
		PromptTokens:     d.PromptTokens,
		CompletionTokens: d.CompletionTokens,
		CacheReadTokens:  d.CacheReadTokens,
		CacheWriteTokens: d.CacheWriteTokens,
		Reported:         d.Reported,
	}
}

// Budget is the derived input/output token budget for one request.
type Budget struct {
	ContextWindow        int
	InputBudget          int
	EffectiveInputBudget int
	ReservedOutput       int
}

// RuneWeight returns the token weight of a single rune.
func RuneWeight(r rune) float64 {
	return llm.Weight(r)
}

// EstimateText returns the estimated token count for text.
func EstimateText(text string) int {
	return llm.Estimate(text)
}

// EstimateMessages sums the estimated token count across all messages.
func EstimateMessages(msgs []models.LLMMessage) int {
	return llm.EstimateMessages(msgs)
}

// MakeBudget derives the effective input and reserved output budgets from
// application settings and the target model's context window.
func MakeBudget(settings models.AppSettings, model string, contextWindow int) (Budget, error) {
	b, err := llm.MakeBudget(settings, model, contextWindow)
	if err != nil {
		return Budget{}, err
	}
	return Budget{
		ContextWindow:        b.ContextWindow,
		InputBudget:          b.InputBudget,
		EffectiveInputBudget: b.EffectiveInputBudget,
		ReservedOutput:       b.OutputBudget,
	}, nil
}
