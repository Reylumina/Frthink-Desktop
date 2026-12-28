package app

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

type distillBackend string

const (
	distillBackendOnline distillBackend = "online"
	distillBackendPCCore distillBackend = "pc_core"
)

func configuredDistillBackend(settings models.AppSettings) distillBackend {
	if distillBackend(settings.HeavyDistillationBackend) == distillBackendPCCore {
		return distillBackendPCCore
	}
	return distillBackendOnline
}

// distillationRunner is the signature shared by the in-process online path
// and the local PC Core HTTP path.
type distillationRunner func(
	ctx context.Context,
	sourceText string,
	baseline *models.DistillationBaseline,
	onProgress func(done, total int, stage string),
) (models.VerifiedPatch, error)

// distillRunner selects the configured backend. When pc_core
// is selected but its server is not listening, the online in-process path is
// used, so a stopped server never blocks a distillation.
func (a *App) distillRunner() distillationRunner {
	online := a.runPCCoreDistillation
	if configuredDistillBackend(a.settings) != distillBackendPCCore {
		return online
	}
	running, addr := false, ""
	if a.pcCore != nil {
		running, addr = a.pcCore.Status()
	}
	if !running || strings.TrimSpace(addr) == "" {
		a.Toast("本地 PC Core 未运行，已回退在线蒸馏")
		return online
	}
	client := pccore.NewDistillClient(addr, a.settings.CoreDeviceToken)
	return func(ctx context.Context, sourceText string, baseline *models.DistillationBaseline, onProgress func(done, total int, stage string)) (models.VerifiedPatch, error) {
		patch, err := client.Run(ctx, sourceText, baseline, onProgress)
		if err == nil || ctx.Err() != nil || errors.Is(err, pccore.ErrJobCancelled) {
			return patch, err
		}
		a.Update(func() {
			a.Toast("PC Core 蒸馏失败，已回退在线蒸馏：" + err.Error())
		})
		return online(ctx, sourceText, baseline, onProgress)
	}
}

func (a *App) runPCCoreDistillation(
	ctx context.Context,
	sourceText string,
	baseline *models.DistillationBaseline,
	onProgress func(done, total int, stage string),
) (models.VerifiedPatch, error) {
	started := time.Now()
	state := a.coreState.Load()
	if state == nil {
		return models.VerifiedPatch{}, errors.New("未配置可用的 AI 服务商")
	}
	providerCopy := state.provider
	hasProvider := state.hasProvider
	apiKey := state.apiKey
	worldBuildInstruction := state.worldBuildInstruction
	summaryModel := state.summaryModel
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
	if !hasProvider {
		return models.VerifiedPatch{}, errors.New("未配置可用的 AI 服务商")
	}
	if strings.TrimSpace(apiKey) == "" && !isLoopbackBaseURL(providerCopy.BaseURLForDisplay()) {
		return models.VerifiedPatch{}, fmt.Errorf("未配置 %s 的 API Key", providerCopy.DisplayTitle())
	}
	model := cmp.Or(strings.TrimSpace(summaryModel), providerCopy.ResolvedModel())
	budgetSettings := models.AppSettings{
		InputBudgetTokens:    state.inputBudgetTokens,
		ReservedOutputTokens: state.reservedOutputTokens,
	}
	chunkRunes, overlapRunes, winErr := worldRefreshWindowFor(worldRefreshWindowParams{
		settings:      budgetSettings,
		contextWindow: state.contextWindowTokens,
		model:         model,
		characters:    baseChars,
		styleTemplate: baseStyle,
		instruction:   worldBuildInstruction,
	})
	if winErr != nil {
		return models.VerifiedPatch{}, winErr
	}

	startRune := pccore.RuneIndexForUTF16Offset(sourceText, startUTF16)
	chunks := worldRefreshChunks(sourceText, startRune, chunkRunes, overlapRunes)
	if len(chunks) == 0 {
		return models.VerifiedPatch{
			SchemaVersion: models.DistillationPatchSchemaVersion,
			Cursor:        models.DistillationCursor{ProcessedUTF16: models.UTF16Length(sourceText)},
		}, nil
	}

	client := a.newProviderClient(&providerCopy, apiKey)
	request := llm.NewRequest(model, nil)
	request.Stream = false
	request.Temperature = 0.2
	request.MaxTokens = max(providerCopy.MaxTokens, minCompletionTokens)
	request.FailOnLength = true

	results, processed, err := a.distillChunks(distillChunkJob{
		ctx:                   ctx,
		client:                client,
		request:               request,
		sourceText:            sourceText,
		chunks:                chunks,
		baseline:              baselineCopy,
		worldBuildInstruction: worldBuildInstruction,
		startRune:             startRune,
		started:               started,
		onProgress:            onProgress,
	})
	if err != nil {
		return models.VerifiedPatch{}, err
	}

	patch := finalizeDistillationPatch(sourceText, results, baselineCopy, processed)
	a.recordDistillDiagnostic("complete", "ok", "", len(chunks), len(chunks), started)
	return patch, nil
}

type distillChunkJob struct {
	ctx                   context.Context
	client                llm.Client
	request               llm.Request
	sourceText            string
	chunks                []worldChunk
	baseline              *models.DistillationBaseline
	worldBuildInstruction string
	startRune             int
	started               time.Time
	onProgress            func(done, total int, stage string)
}

func (a *App) distillChunks(job distillChunkJob) ([]models.WorldRefreshPayload, int, error) {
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
		segment := &prompts.Segment{Index: i + 1, Total: len(job.chunks), Start: chunk.start + 1, End: chunk.end}
		job.request.Messages = prompts.WorldRefreshMessages(
			baseChars, baseStyle, chunk.textFrom(job.sourceText),
			len(baseChars) > 0, false, segment, "",
			job.worldBuildInstruction,
		)
		chunkCtx, cancel := context.WithTimeout(job.ctx, 180*time.Second)
		resp, err := job.client.Complete(chunkCtx, job.request)
		cancel()
		if err != nil {
			a.recordDistillDiagnostic("extract", "error", err.Error(), i, len(job.chunks), job.started)
			return nil, 0, err
		}
		parsed, err := parseWorldRefresh(resp)
		if err != nil {
			a.recordDistillDiagnostic("parse", "error", err.Error(), i, len(job.chunks), job.started)
			return nil, 0, err
		}
		results = append(results, parsed)
		processed = max(processed, chunk.end)
	}
	return results, processed, nil
}

func finalizeDistillationPatch(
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

func (a *App) recordDistillDiagnostic(stage, result, failure string, completed, total int, started time.Time) {
	a.recordDiagnostic(models.DiagnosticEvent{
		Operation: "distillation",
		Stage:     stage,
		Result:    result,
		Failure:   failure,
		Completed: completed,
		Total:     total,
		ElapsedMs: time.Since(started).Milliseconds(),
	})
}

func (a *App) startHeavyDistillation(s *Session) {
	if s == nil || a.worldTask.active() {
		return
	}
	const label = "重型蒸馏"
	world := s.Payload.World
	baseline := &models.DistillationBaseline{
		SourceID:          s.Project.ID,
		BaselineRevision:  s.Project.Revision,
		Characters:        models.CloneCharacterCards(world.Characters),
		PlotEvents:        models.CloneEventCards(world.Events),
		ImitationTemplate: world.StyleTemplate,
	}
	var checkpoint models.OnlineDistillationCheckpoint
	hasCheckpoint := false
	if saved := s.Payload.OnlineDistillationCheckpoint; saved != nil {
		checkpoint = *saved
		checkpoint.Characters = models.CloneCharacterCards(saved.Characters)
		checkpoint.Events = models.CloneEventCards(saved.Events)
		hasCheckpoint = true
	}
	bodySnapshot := s.Body.Snapshot()
	var window *BodyWindow
	if s.BodyWindow != nil {
		copied := *s.BodyWindow
		window = &copied
	}
	st := a.store
	projectID := s.Project.ID

	ctx, run, stop := a.worldTask.start(a.lifecycleContext())
	a.worldRefresh = "正在执行" + label + "…"
	a.worldTaskLabel = label
	a.Invalidate()

	runner := a.distillRunner()

	go func() {
		defer stop()
		finishEarly := func(message string) {
			a.runOnUI(func() {
				if a.session != s || !a.worldTask.current(run) {
					return
				}
				a.worldTask.finish(run)
				a.worldRefresh = ""
				a.worldTaskLabel = ""
				a.Invalidate()
				a.Toast(message)
			})
		}
		manuscript, err := snapshotManuscript(st, projectID, bodySnapshot, window)
		if err != nil {
			finishEarly("正文读取失败：" + err.Error())
			return
		}
		if strings.TrimSpace(manuscript) == "" {
			finishEarly("当前正文为空，无法执行重型蒸馏。")
			return
		}
		if ctx.Err() != nil {
			finishEarly("已停止" + label)
			return
		}
		sourceHash := sha256Hex(manuscript)
		baseline.SourceSHA256 = sourceHash
		if hasCheckpoint && checkpoint.SourceHash == sourceHash && checkpoint.Start > 0 {
			baseline.Cursor.ProcessedUTF16 = checkpoint.Start
		}
		patch, err := runner(ctx, manuscript, baseline, func(done, total int, stage string) {
			a.Update(func() {
				if a.session != s || !a.worldTask.current(run) {
					return
				}
				a.worldRefresh = fmt.Sprintf("正在%s %d/%d（%s）…", label, done, total, stage)
				a.Invalidate()
			})
		})
		a.finishHeavyDistillation(ctx, s, run, label, sourceHash, patch, err)
	}()
}

func (a *App) finishHeavyDistillation(
	ctx context.Context,
	s *Session,
	run uint64,
	label string,
	sourceHash string,
	patch models.VerifiedPatch,
	err error,
) {
	a.runOnUI(func() {
		if a.session != s || !a.worldTask.current(run) {
			return
		}
		a.worldTask.finish(run)
		a.worldRefresh = ""
		a.worldTaskLabel = ""
		a.Invalidate()

		if ctx.Err() == context.Canceled {
			a.Toast("已停止" + label)
			return
		}
		if err != nil {
			a.Toast(label + "失败：" + err.Error())
			return
		}
		updateCheckpoint := func() {
			s.Payload.OnlineDistillationCheckpoint = &models.OnlineDistillationCheckpoint{
				SourceHash: sourceHash,
				Start:      patch.Cursor.ProcessedUTF16,
				Stage:      3,
			}
		}
		applyPatch := func() (int, int) {
			ac, ae := pccore.ApplyVerifiedPatch(&s.Payload.World, patch, true)
			updateCheckpoint()
			s.SaveNow(a)
			return ac, ae
		}
		if len(patch.Characters) == 0 && len(patch.PlotEvents) == 0 && patch.Imitation == nil {
			updateCheckpoint()
			s.SaveNow(a)
			a.Toast(label + "已完成，正文无新增变更")
			return
		}
		if len(patch.Conflicts) > 0 {
			a.askConfirm(
				label+"发现设定冲突",
				fmt.Sprintf("检测到 %d 处人物设定差异（例如「%s」）。\n确定 = 合并全部新设定（含冲突项），取消 = 暂不合入本次蒸馏结果。", len(patch.Conflicts), patch.Conflicts[0].Subject),
				false,
				func() {
					if a.session != s {
						return
					}
					ac, ae := applyPatch()
					a.Toast(fmt.Sprintf("%s完成：新增 %d 人物、%d 事件", label, ac, ae))
					a.Invalidate()
				},
			)
			return
		}
		summary := fmt.Sprintf("将%s结果合入世界书（预计变更 %d 处），是否批准？", label, len(patch.Characters)+len(patch.PlotEvents))
		a.requestAgentApproval(agentApprovalWorld, summary, func() {
			if a.session != s {
				return
			}
			ac, ae := applyPatch()
			quotePct := 0.0
			if patch.Imitation != nil {
				quotePct = patch.Imitation.QuoteRatio * 100
			}
			a.Toast(fmt.Sprintf("%s完成：新增 %d 人物、%d 事件（对白占比 %.1f%%）", label, ac, ae, quotePct))
			a.Invalidate()
		})
	})
}
