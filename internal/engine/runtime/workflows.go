package runtime

import (
	"context"
	"strings"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/workflow"
)

// ResolveRoleModel prefers settings.ResolveModel(role) and falls back to
// provider.ResolvedModel() when the role has no explicit model override.
func ResolveRoleModel(settings models.AppSettings, provider models.ProviderSetting, role models.ModelRole) string {
	if model := strings.TrimSpace(settings.ResolveModel(role)); model != "" {
		return model
	}
	return provider.ResolvedModel()
}

// ExtractCharacterCard runs the single-shot character card extraction workflow
// against provider and returns the parsed card.
func (r *ProviderRuntime) ExtractCharacterCard(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	content string,
) (models.CharacterCard, error) {
	model := ResolveRoleModel(settings, provider, models.ModelRoleSummary)
	client := r.NewClient(provider, apiKey)
	return workflow.ExtractCharacterCard(ctx, client, model, content, provider.MaxTokens)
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
	req.Model = ResolveRoleModel(settings, provider, models.ModelRoleWorld)
	client := r.NewClient(provider, apiKey)
	raw, err = client.Complete(ctx, req)
	return raw, "", err
}

// RunCorpusExtract sends the corpus extraction request and parses the result.
func (r *ProviderRuntime) RunCorpusExtract(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	library models.CorpusLibrary,
	fragments []string,
	sourceLabel string,
) workflow.CorpusExtractResult {
	provider.Model = ResolveRoleModel(settings, provider, models.ModelRoleSummary)
	client := r.NewClient(provider, apiKey)
	return workflow.RunCorpusExtract(ctx, client, provider, library, fragments, sourceLabel)
}

// RunRewrite executes an inline rewrite request, streaming deltas to onDelta
// when streaming is enabled.
func (r *ProviderRuntime) RunRewrite(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	streamByDefault bool,
	in workflow.RewriteInput,
	onDelta func(string),
) (string, error) {
	req := workflow.BuildRewriteRequest(provider, streamByDefault, in)
	req.Model = ResolveRoleModel(settings, provider, models.ModelRoleStyleEdit)
	client := r.NewClient(provider, apiKey)
	return workflow.RunRewrite(ctx, client, req, onDelta)
}

// RunMaterialExtract runs standalone plot-event or imitation-template
// extraction routed through models.ModelRoleWorld.
func (r *ProviderRuntime) RunMaterialExtract(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	mode workflow.MaterialExtractMode,
	world *models.WorldBook,
	manuscript string,
	instruction string,
	onProgress func(done, total int),
) workflow.MaterialExtractResult {
	model := ResolveRoleModel(settings, provider, models.ModelRoleWorld)
	req := llm.NewRequest(model, nil)
	req.Stream = false
	req.Temperature = workflow.MaterialExtractTemperature
	req.MaxTokens = max(provider.MaxTokens, workflow.MinCompletionTokens)
	req.FailOnLength = true
	client := r.NewClient(provider, apiKey)
	return workflow.RunMaterialExtract(workflow.MaterialExtractJob{
		Ctx:         ctx,
		Client:      client,
		Request:     req,
		Mode:        mode,
		World:       world,
		Manuscript:  manuscript,
		Instruction: instruction,
		OnProgress:  onProgress,
	})
}

// RunTranslationBatch translates targets sequentially against provider.
func (r *ProviderRuntime) RunTranslationBatch(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	targets []models.PlannedTranslation,
	glossary []models.TranslationGlossaryEntry,
	onTranslated func(models.PlannedTranslation, string) bool,
	onItemError func(models.PlannedTranslation, error),
) bool {
	client := r.NewClient(provider, apiKey)
	requestBase := workflow.BuildTranslationRequest(provider)
	requestBase.Model = ResolveRoleModel(settings, provider, models.ModelRoleTranslation)
	return workflow.RunTranslationBatch(workflow.TranslationBatchJob{
		Ctx:          ctx,
		Client:       client,
		RequestBase:  requestBase,
		Targets:      targets,
		Glossary:     glossary,
		OnTranslated: onTranslated,
		OnItemError:  onItemError,
	})
}
