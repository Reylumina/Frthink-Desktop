package runtime

import (
	"cmp"
	"context"
	"strings"

	"frthink/internal/core/models"
	"frthink/internal/core/workflow"
)

// GenerateWritingPlan calls the primary role model to generate a new writing
// plan from goal, totalTargetWords, manuscript tail, and world context.
func (r *ProviderRuntime) GenerateWritingPlan(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	in workflow.WritingPlanInput,
) (models.WritingPlan, error) {
	model := ResolveRoleModel(settings, provider, models.ModelRolePrimary)
	messages := workflow.BuildWritingPlanGenerateMessages(in)
	req := workflow.WritingPlanRequestParams(model, messages)
	client := r.NewClient(provider, apiKey)
	raw, err := client.Complete(ctx, req)
	if err != nil {
		return models.WritingPlan{}, err
	}
	plan, err := workflow.ParseWritingPlanResponse(raw)
	if err != nil {
		return models.WritingPlan{}, err
	}
	if in.TotalTargetWords > 0 {
		plan.TotalTargetWords = in.TotalTargetWords
	}
	plan.Goal = cmp.Or(strings.TrimSpace(plan.Goal), strings.TrimSpace(in.Goal))
	plan.SourceMessageID = in.SourceMessageID
	return plan, nil
}

// PatchWritingPlan calls the primary role model to patch an existing writing
// plan in place while preserving its id, enabled state, and totalTargetWords.
func (r *ProviderRuntime) PatchWritingPlan(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	in workflow.WritingPlanInput,
	existing models.WritingPlan,
	revisionNote string,
) (models.WritingPlan, error) {
	model := ResolveRoleModel(settings, provider, models.ModelRolePrimary)
	messages := workflow.BuildWritingPlanPatchMessages(in, existing, revisionNote)
	req := workflow.WritingPlanRequestParams(model, messages)
	client := r.NewClient(provider, apiKey)
	raw, err := client.Complete(ctx, req)
	if err != nil {
		return models.WritingPlan{}, err
	}
	return workflow.ParseWritingPlanPatchResponse(raw, existing)
}
