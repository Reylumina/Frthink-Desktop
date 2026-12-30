package workflow

import (
	"context"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

// BuildCorpusExtractRequest builds the non-streaming request that extracts
// reusable corpus entries from fragments using prompts.CorpusMessages.
func BuildCorpusExtractRequest(provider models.ProviderSetting, library models.CorpusLibrary, fragments []string) llm.Request {
	request := llm.NewRequest(provider.ResolvedModel(), prompts.CorpusMessages(
		library.Rules,
		fragments,
		models.CorpusLibraryCategories(library),
	))
	request.Stream = false
	request.Temperature = 0.2
	request.MaxTokens = max(provider.MaxTokens, MinCompletionTokens)
	return request
}

// CorpusExtractResult holds the outcome of a single corpus extraction run.
// When Err is non-nil, Stage is either "complete" or "parse".
type CorpusExtractResult struct {
	Entries []models.CorpusEntry
	Stage   string
	Err     error
}

// RunCorpusExtract sends the corpus extraction request and parses the model
// response into CorpusEntry items tagged with sourceLabel.
func RunCorpusExtract(
	ctx context.Context,
	client llm.Client,
	provider models.ProviderSetting,
	library models.CorpusLibrary,
	fragments []string,
	sourceLabel string,
) CorpusExtractResult {
	request := BuildCorpusExtractRequest(provider, library, fragments)
	raw, err := client.Complete(ctx, request)
	if err != nil {
		return CorpusExtractResult{Stage: "complete", Err: err}
	}
	extracted, parseErr := models.ParseCorpusExtractionResponse(raw, library, sourceLabel)
	if parseErr != nil {
		return CorpusExtractResult{Stage: "parse", Err: parseErr}
	}
	return CorpusExtractResult{Entries: extracted, Stage: "complete"}
}
