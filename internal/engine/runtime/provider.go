package runtime

import (
	"context"
	"time"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/workflow"
)

type reasoningLister interface {
	ModelReasoning(context.Context) (map[string]models.ReasoningCapability, error)
}

// ProviderRuntime owns LLM client creation and high-level provider operations
// with a shared token-usage callback.
type ProviderRuntime struct {
	onUsage func(tokens int)
}

// NewProviderRuntime creates a ProviderRuntime that forwards reported token
// usage to onUsage when non-nil.
func NewProviderRuntime(onUsage func(tokens int)) *ProviderRuntime {
	return &ProviderRuntime{onUsage: onUsage}
}

// NewClient constructs a protocol client for provider using apiKey and the
// runtime's token-usage callback.
func (r *ProviderRuntime) NewClient(provider models.ProviderSetting, apiKey string) llm.Client {
	var onUsage func(int)
	if r != nil {
		onUsage = r.onUsage
	}
	return llm.NewClient(provider.BaseURLForDisplay(), apiKey, provider, onUsage)
}

// TestConnection sends a short probe request to provider and returns the
// round-trip duration and any connection error.
func (r *ProviderRuntime) TestConnection(ctx context.Context, provider models.ProviderSetting, apiKey string) (time.Duration, error) {
	started := time.Now()
	client := llm.NewClient(provider.BaseURLForDisplay(), apiKey, provider, nil)
	err := client.TestConnection(ctx)
	return time.Since(started), err
}

// ListModels queries the provider's model listing endpoint.
func (r *ProviderRuntime) ListModels(ctx context.Context, provider models.ProviderSetting, apiKey string) ([]string, error) {
	client := r.NewClient(provider, apiKey)
	return client.ListModels(ctx)
}

// ProbeReasoning queries per-model reasoning metadata when the provider client
// supports it. supported is false when the client does not expose reasoning caps.
func (r *ProviderRuntime) ProbeReasoning(ctx context.Context, provider models.ProviderSetting, apiKey string) (caps map[string]models.ReasoningCapability, supported bool, err error) {
	lister, ok := r.NewClient(provider, apiKey).(reasoningLister)
	if !ok {
		return nil, false, nil
	}
	caps, err = lister.ModelReasoning(ctx)
	return caps, true, err
}

// RunWorldRefresh builds the non-streaming extraction request and executes
// incremental world refresh chunks against provider.
func (r *ProviderRuntime) RunWorldRefresh(
	ctx context.Context,
	provider models.ProviderSetting,
	apiKey string,
	model string,
	world *models.WorldBook,
	manuscript string,
	chunks []workflow.Chunk,
	totalRunes int,
	sourceHash string,
	instruction string,
	onProgress func(done, total int),
) workflow.WorldRefreshResult {
	client := r.NewClient(provider, apiKey)
	request := llm.NewRequest(model, nil)
	request.Stream = false
	request.Temperature = 0.2
	request.MaxTokens = max(provider.MaxTokens, workflow.MinCompletionTokens)
	request.FailOnLength = true
	return workflow.RunWorldRefreshChunks(workflow.WorldRefreshJob{
		Ctx:                   ctx,
		Client:                client,
		Request:               request,
		World:                 world,
		Manuscript:            manuscript,
		Chunks:                chunks,
		TotalRunes:            totalRunes,
		SourceHash:            sourceHash,
		WorldBuildInstruction: instruction,
		OnProgress:            onProgress,
	})
}
