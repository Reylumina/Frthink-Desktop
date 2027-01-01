package workflow

import (
	"context"
	"strings"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

// SelectTranslationTargets resolves the requested indexes against the plan
// and, unless force is true, drops segments that already have a cached
// translation. The returned reason explains an empty result.
func SelectTranslationTargets(plan []models.PlannedTranslation, cache map[string]string, indexes []int, force bool) ([]models.PlannedTranslation, string) {
	targets := make([]models.PlannedTranslation, 0, len(indexes))
	for _, index := range indexes {
		if index >= 0 && index < len(plan) {
			targets = append(targets, plan[index])
		}
	}
	if len(targets) == 0 {
		return nil, "没有需要翻译的段落"
	}
	if force {
		return targets, ""
	}
	pending := targets[:0]
	for _, item := range targets {
		if strings.TrimSpace(cache[item.Hash]) == "" {
			pending = append(pending, item)
		}
	}
	if len(pending) == 0 {
		return nil, "没有新的段落需要翻译"
	}
	return pending, ""
}

// BuildTranslationRequest creates the base request settings for translating
// individual segments.
func BuildTranslationRequest(provider models.ProviderSetting) llm.Request {
	request := llm.NewRequest(provider.ResolvedModel(), nil)
	request.Stream = false
	request.Temperature = provider.Temperature
	request.MaxTokens = provider.MaxTokens
	if request.MaxTokens <= 0 {
		request.MaxTokens = 4096
	}
	request.FailOnLength = true
	return request
}

// TranslationBatchJob describes one sequential batch translation run.
type TranslationBatchJob struct {
	Ctx          context.Context
	Client       llm.Client
	RequestBase  llm.Request
	Targets      []models.PlannedTranslation
	Glossary     []models.TranslationGlossaryEntry
	OnTranslated func(item models.PlannedTranslation, text string) bool
	OnItemError  func(item models.PlannedTranslation, err error)
}

// RunTranslationBatch translates one segment at a time. It returns true when
// the run reached its end (including cancellation), and false when stopped by
// an item error or by OnTranslated returning false.
func RunTranslationBatch(job TranslationBatchJob) bool {
	glossary := models.CompileGlossary(job.Glossary)
	for _, item := range job.Targets {
		if job.Ctx.Err() != nil {
			return true
		}
		switch translateBatchItem(job, glossary, item) {
		case translationBatchContinue:
		case translationBatchDone:
			return true
		case translationBatchStopped:
			return false
		}
	}
	return true
}

type translationBatchOutcome int

const (
	translationBatchContinue translationBatchOutcome = iota
	translationBatchDone
	translationBatchStopped
)

func translateBatchItem(job TranslationBatchJob, glossary models.GlossaryIndex, item models.PlannedTranslation) translationBatchOutcome {
	request := job.RequestBase
	expectedSystem, messages := prompts.TranslationWithGlossaryHits(item.Text, glossary.Match(item.Text, models.MaxTranslationGlossaryHitsPerSegment))
	request.Messages = messages
	if err := prompts.ValidateDedicatedMessages(prompts.PurposeTranslation, request.Messages, expectedSystem); err != nil {
		notifyTranslationItemError(job, item, err)
		return translationBatchStopped
	}
	text, err := job.Client.Complete(job.Ctx, request)
	if err != nil {
		if llm.IsCancelled(err) {
			return translationBatchDone
		}
		notifyTranslationItemError(job, item, err)
		return translationBatchStopped
	}
	if job.OnTranslated != nil && !job.OnTranslated(item, strings.TrimSpace(text)) {
		return translationBatchStopped
	}
	return translationBatchContinue
}

func notifyTranslationItemError(job TranslationBatchJob, item models.PlannedTranslation, err error) {
	if job.OnItemError != nil {
		job.OnItemError(item, err)
	}
}
