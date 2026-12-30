package runtime

import (
	"context"

	"frthink/internal/core/models"
	"frthink/internal/core/workflow"
)

// ExtractCharacterCard runs the single-shot character card extraction workflow
// against provider and returns the parsed card.
func (r *ProviderRuntime) ExtractCharacterCard(
	ctx context.Context,
	provider models.ProviderSetting,
	apiKey string,
	content string,
) (models.CharacterCard, error) {
	client := r.NewClient(provider, apiKey)
	return workflow.ExtractCharacterCard(ctx, client, provider.ResolvedModel(), content, provider.MaxTokens)
}

// ValidateLongTermRules checks whether a long-term rules update request fits
// the configured budget and returns a user-facing status string when it cannot
// be sent.
func ValidateLongTermRules(
	settings models.AppSettings,
	provider models.ProviderSetting,
	currentRules string,
	turns []string,
) string {
	_, status := workflow.BuildLongTermRulesRequest(settings, provider, currentRules, turns)
	return status
}

// RunLongTermRules builds and executes the long-term rules summary request.
// When status is non-empty, the request failed preflight validation and was
// not sent.
func (r *ProviderRuntime) RunLongTermRules(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	currentRules string,
	turns []string,
) (raw string, status string, err error) {
	req, status := workflow.BuildLongTermRulesRequest(settings, provider, currentRules, turns)
	if status != "" {
		return "", status, nil
	}
	client := r.NewClient(provider, apiKey)
	raw, err = client.Complete(ctx, req)
	return raw, "", err
}

// RunCorpusExtract sends the corpus extraction request and parses the result.
func (r *ProviderRuntime) RunCorpusExtract(
	ctx context.Context,
	provider models.ProviderSetting,
	apiKey string,
	library models.CorpusLibrary,
	fragments []string,
	sourceLabel string,
) workflow.CorpusExtractResult {
	client := r.NewClient(provider, apiKey)
	return workflow.RunCorpusExtract(ctx, client, provider, library, fragments, sourceLabel)
}

// RunRewrite executes an inline rewrite request, streaming deltas to onDelta
// when streaming is enabled.
func (r *ProviderRuntime) RunRewrite(
	ctx context.Context,
	provider models.ProviderSetting,
	apiKey string,
	streamByDefault bool,
	in workflow.RewriteInput,
	onDelta func(string),
) (string, error) {
	req := workflow.BuildRewriteRequest(provider, streamByDefault, in)
	client := r.NewClient(provider, apiKey)
	return workflow.RunRewrite(ctx, client, req, onDelta)
}

// RunTranslationBatch translates targets sequentially against provider.
func (r *ProviderRuntime) RunTranslationBatch(
	ctx context.Context,
	provider models.ProviderSetting,
	apiKey string,
	targets []models.PlannedTranslation,
	onTranslated func(models.PlannedTranslation, string) bool,
	onItemError func(models.PlannedTranslation, error),
) bool {
	client := r.NewClient(provider, apiKey)
	requestBase := workflow.BuildTranslationRequest(provider)
	return workflow.RunTranslationBatch(workflow.TranslationBatchJob{
		Ctx:          ctx,
		Client:       client,
		RequestBase:  requestBase,
		Targets:      targets,
		OnTranslated: onTranslated,
		OnItemError:  onItemError,
	})
}
