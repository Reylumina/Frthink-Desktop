package runtime

import (
	"cmp"
	"context"

	"frthink/internal/core/enhance"
	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

type runtimeEnhanceCaller struct {
	runtime  *ProviderRuntime
	settings models.AppSettings
	provider models.ProviderSetting
	apiKey   string
	maxToks  int
}

func (c runtimeEnhanceCaller) Call(
	ctx context.Context,
	role models.ModelRole,
	messages []models.LLMMessage,
	attemptID string,
) (string, error) {
	model := ResolveRoleModel(c.settings, c.provider, role)
	req := llm.NewRequest(model, messages)
	req.Stream = false
	req.AttemptID = attemptID
	req.MaxTokens = max(c.maxToks, 1024)
	switch role {
	case models.ModelRolePrimary:
		req.Temperature = 0.7
	case models.ModelRoleRoleplay:
		req.Temperature = 0.65
	default:
		req.Temperature = 0.2
	}
	client := c.runtime.NewClient(c.provider, c.apiKey)
	return client.Complete(ctx, req)
}

// RunEnhancedWriting executes the v0.8.405 5-stage local Enhanced Writing
// pipeline, routing each stage to its designated ModelRole via ResolveRoleModel.
func (r *ProviderRuntime) RunEnhancedWriting(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	in enhance.Input,
	onStep func([]enhance.Step),
) (enhance.Result, error) {
	if in.WritingModel == "" {
		in.WritingModel = ResolveRoleModel(settings, provider, models.ModelRolePrimary)
	}
	maxToks := cmp.Or(in.MaxOutputTokens, provider.MaxTokens, 4096)
	caller := runtimeEnhanceCaller{
		runtime:  r,
		settings: settings,
		provider: provider,
		apiKey:   apiKey,
		maxToks:  maxToks,
	}
	return enhance.Run(ctx, caller, in, onStep)
}
