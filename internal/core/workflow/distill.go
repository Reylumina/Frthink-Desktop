package workflow

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/pccore"
	"frthink/internal/core/prompts"
)

// MinCompletionTokens keeps room for a structured extraction or distillation
// reply even when a provider's default completion budget is lower.
const MinCompletionTokens = 2048

// DistillConfig provides the provider credentials, token budgets, and client
// constructor required to run heavy distillation without touching UI state.
type DistillConfig struct {
	Provider              models.ProviderSetting
	APIKey                string
	SummaryModel          string
	WorldBuildInstruction string
	InputBudgetTokens     int
	ReservedOutputTokens  int
	ContextWindowTokens   int
	NewClient             func(provider models.ProviderSetting, apiKey string) llm.Client
}

// NewDistillFunc adapts a dynamic config loader and optional diagnostic sink
// into the pccore.DistillChunkFunc signature.
func NewDistillFunc(loadConfig func() (DistillConfig, error), onDiag func(models.DiagnosticEvent)) pccore.DistillChunkFunc {
	return func(
		ctx context.Context,
		sourceText string,
		baseline *models.DistillationBaseline,
		onProgress func(done, total int, stage string),
	) (models.VerifiedPatch, error) {
		cfg, err := loadConfig()
		if err != nil {
			return models.VerifiedPatch{}, err
		}
		return RunDistillation(ctx, cfg, sourceText, baseline, onProgress, onDiag)
	}
}

// RunDistillation chunks sourceText from the baseline cursor, extracts world
// updates through the configured LLM client, and returns a VerifiedPatch.
func RunDistillation(
	ctx context.Context,
	cfg DistillConfig,
	sourceText string,
	baseline *models.DistillationBaseline,
	onProgress func(done, total int, stage string),
	onDiag func(models.DiagnosticEvent),
) (models.VerifiedPatch, error) {
	started := time.Now()
	if strings.TrimSpace(cfg.APIKey) == "" && !IsLoopbackBaseURL(cfg.Provider.BaseURLForDisplay()) {
		return models.VerifiedPatch{}, fmt.Errorf("未配置 %s 的 API Key", cfg.Provider.DisplayTitle())
	}
	var baseChars []models.CharacterCard
	var baselineCopy *models.DistillationBaseline
	var baseStyle string
	startUTF16 := 0
	if baseline != nil {
		copied := *baseline
		copied.Characters = models.CloneCharacterCards(baseline.Characters)
		copied.PlotEvents = models.CloneEventCards(baseline.PlotEvents)
		baselineCopy = &copied
		baseChars = copied.Characters
		baseStyle = copied.ImitationTemplate
		if copied.Cursor.ProcessedUTF16 > 0 {
			startUTF16 = copied.Cursor.ProcessedUTF16
		}
	}
	model := cmp.Or(strings.TrimSpace(cfg.SummaryModel), cfg.Provider.ResolvedModel())
	budgetSettings := models.AppSettings{
		InputBudgetTokens:    cfg.InputBudgetTokens,
		ReservedOutputTokens: cfg.ReservedOutputTokens,
	}
	chunkRunes, overlapRunes, winErr := WindowSize(WindowParams{
		Settings:      budgetSettings,
		ContextWindow: cfg.ContextWindowTokens,
		Model:         model,
		Characters:    baseChars,
		StyleTemplate: baseStyle,
		Instruction:   cfg.WorldBuildInstruction,
	})
	if winErr != nil {
		return models.VerifiedPatch{}, winErr
	}

	startRune := pccore.RuneIndexForUTF16Offset(sourceText, startUTF16)
	chunks := PlanChunks(sourceText, startRune, chunkRunes, overlapRunes)
	if len(chunks) == 0 {
		return models.VerifiedPatch{
			SchemaVersion: models.DistillationPatchSchemaVersion,
			Cursor:        models.DistillationCursor{ProcessedUTF16: models.UTF16Length(sourceText)},
		}, nil
	}

	if cfg.NewClient == nil {
		return models.VerifiedPatch{}, errors.New("未配置蒸馏 LLM 客户端")
	}
	client := cfg.NewClient(cfg.Provider, cfg.APIKey)
	request := llm.NewRequest(model, nil)
	request.Stream = false
	request.Temperature = 0.2
	request.MaxTokens = max(cfg.Provider.MaxTokens, MinCompletionTokens)
	request.FailOnLength = true

	results, processed, err := distillChunks(distillChunkJob{
		ctx:                   ctx,
		client:                client,
		request:               request,
		sourceText:            sourceText,
		chunks:                chunks,
		baseline:              baselineCopy,
		worldBuildInstruction: cfg.WorldBuildInstruction,
		startRune:             startRune,
		started:               started,
		onProgress:            onProgress,
		onDiag:                onDiag,
	})
	if err != nil {
		return models.VerifiedPatch{}, err
	}

	patch := FinalizeDistillationPatch(sourceText, results, baselineCopy, processed)
	emitDistillDiag(onDiag, "complete", "ok", "", len(chunks), len(chunks), started)
	return patch, nil
}

type distillChunkJob struct {
	ctx                   context.Context
	client                llm.Client
	request               llm.Request
	sourceText            string
	chunks                []Chunk
	baseline              *models.DistillationBaseline
	worldBuildInstruction string
	startRune             int
	started               time.Time
	onProgress            func(done, total int, stage string)
	onDiag                func(models.DiagnosticEvent)
}

func distillChunks(job distillChunkJob) ([]models.WorldRefreshPayload, int, error) {
	var baseChars []models.CharacterCard
	baseStyle := ""
	if job.baseline != nil {
		baseChars = job.baseline.Characters
		baseStyle = job.baseline.ImitationTemplate
	}
	results := make([]models.WorldRefreshPayload, 0, len(job.chunks))
	processed := job.startRune
	for i, chunk := range job.chunks {
		if job.ctx.Err() != nil {
			return nil, 0, job.ctx.Err()
		}
		if job.onProgress != nil {
			job.onProgress(i+1, len(job.chunks), "extracting")
		}
		segment := &prompts.Segment{Index: i + 1, Total: len(job.chunks), Start: chunk.Start + 1, End: chunk.End}
		req := job.request
		req.Messages = prompts.WorldRefreshMessages(
			baseChars, baseStyle, chunk.TextFrom(job.sourceText),
			len(baseChars) > 0, false, segment, "",
			job.worldBuildInstruction,
		)
		chunkCtx, cancel := context.WithTimeout(job.ctx, 180*time.Second)
		resp, err := job.client.Complete(chunkCtx, req)
		cancel()
		if err != nil {
			emitDistillDiag(job.onDiag, "extract", "error", err.Error(), i, len(job.chunks), job.started)
			return nil, 0, err
		}
		parsed, err := ParseWorldRefresh(resp)
		if err != nil {
			emitDistillDiag(job.onDiag, "parse", "error", err.Error(), i, len(job.chunks), job.started)
			return nil, 0, err
		}
		results = append(results, parsed)
		processed = max(processed, chunk.End)
	}
	return results, processed, nil
}

// FinalizeDistillationPatch merges per-chunk extraction results into a
// VerifiedPatch and attaches local quote ratio and chapter evidence metadata.
func FinalizeDistillationPatch(
	sourceText string,
	results []models.WorldRefreshPayload,
	baseline *models.DistillationBaseline,
	processed int,
) models.VerifiedPatch {
	patch := pccore.BuildVerifiedPatch(results, baseline, pccore.UTF16OffsetForRuneIndex(sourceText, processed))
	if quoteRatio := pccore.ComputeLocalQuoteRatio(sourceText); quoteRatio > 0 {
		if patch.Imitation == nil {
			patch.Imitation = &models.ImitationPatch{}
		}
		patch.Imitation.QuoteRatio = quoteRatio
	}
	if len(patch.Evidences) == 0 {
		patch.Evidences = pccore.ExtractChapterEvidences(sourceText)
	}
	return patch
}

func emitDistillDiag(onDiag func(models.DiagnosticEvent), stage, result, failure string, completed, total int, started time.Time) {
	if onDiag == nil {
		return
	}
	onDiag(models.DiagnosticEvent{
		Operation: "distillation",
		Stage:     stage,
		Result:    result,
		Failure:   failure,
		Completed: completed,
		Total:     total,
		ElapsedMs: time.Since(started).Milliseconds(),
	})
}
