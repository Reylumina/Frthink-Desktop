package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
	"frthink/internal/core/revision"
	"frthink/internal/engine/workspace"
)

// RevisionCheckpointStore returns a CheckpointStore rooted under ws's store directory.
func RevisionCheckpointStore(ws *workspace.Service) *CheckpointStore[revision.Manifest] {
	root := ws.Root()
	if root == "" {
		return nil
	}
	return NewCheckpointStore[revision.Manifest](filepath.Join(root, "revision_checkpoints"))
}

// HasRevisionCheckpoint reports whether a resumable revision checkpoint exists for key.
func HasRevisionCheckpoint(ws *workspace.Service, key string) bool {
	cpStore := RevisionCheckpointStore(ws)
	if cpStore == nil || key == "" {
		return false
	}
	_, ok, err := cpStore.Load(key)
	return err == nil && ok
}

// BubbleRevisionRequest supplies all inputs for a resumable self-revision run.
type BubbleRevisionRequest struct {
	ProjectID       string
	MessageID       string
	VersionIndex    int
	VersionID       string
	Content         string
	Mode            revision.Mode
	Context         revision.Context
	POV             *prompts.POVResolution
	MaxInputTokens  int
	MaxOutputTokens int
	Store           *CheckpointStore[revision.Manifest]
}

// BubbleRevisionProgress reports batch-level progress to the caller/UI.
type BubbleRevisionProgress struct {
	Done   int
	Total  int
	Reused bool
	Label  string
}

// RunBubbleRevision executes or resumes the v0.8.405 Bubble Self-Revision
// pipeline with role-based model routing, batch-level CheckpointStore
// persistence, and strict per-batch validation.
func (r *ProviderRuntime) RunBubbleRevision(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	req BubbleRevisionRequest,
	onProgress func(BubbleRevisionProgress),
) (revision.Result, error) {
	mode := revision.NormalizeMode(req.Mode)
	model := ResolveRoleModel(settings, provider, revisionModelRole(mode))
	if model == "" {
		return revision.Result{Error: "请先配置可用于自修改的模型"}, errors.New("请先配置可用于自修改的模型")
	}

	sentences := revision.Split(req.Content)
	if len(sentences) == 0 {
		return revision.Result{
			Error: "没有可修改的正文",
		}, errors.New("没有可修改的正文")
	}

	budget := revision.NewBudget(
		cmp.Or(req.MaxInputTokens, 16000),
		cmp.Or(req.MaxOutputTokens, provider.MaxTokens, 4096),
		mode,
		req.Context,
	)
	plan := revision.Pack(sentences, budget)
	identity := revisionTaskIdentity(req, mode, model, budget)
	cpKey := identity.Key()

	res := revision.Result{
		Identity:     identity,
		Sentences:    sentences,
		TotalBatches: len(plan.Batches),
	}

	completed := loadCompletedBatches(req.Store, cpKey, identity)
	appendOversizedIssues(&res, plan.Oversized)

	client := r.NewClient(provider, apiKey)
	run := revisionBatchRun{
		client:          client,
		model:           model,
		maxOutputTokens: budget.MaxOutputTokens,
		mode:            mode,
		req:             req,
		sentences:       sentences,
		plan:            plan,
		identity:        identity,
		cpKey:           cpKey,
		completed:       completed,
		onProgress:      onProgress,
		res:             &res,
	}
	if err := runRevisionBatches(ctx, run); err != nil {
		return res, err
	}
	finalizeRevisionResult(&res, sentences, req.Store, cpKey)
	return res, nil
}

type revisionBatchRun struct {
	client          llm.Client
	model           string
	maxOutputTokens int
	mode            revision.Mode
	req             BubbleRevisionRequest
	sentences       []revision.Sentence
	plan            revision.Plan
	identity        revision.TaskIdentity
	cpKey           string
	completed       map[int]revision.BatchCheckpoint
	onProgress      func(BubbleRevisionProgress)
	res             *revision.Result
}

func revisionModelRole(mode revision.Mode) models.ModelRole {
	if mode == revision.ModeStructure {
		return models.ModelRoleStructureEdit
	}
	return models.ModelRoleStyleEdit
}

func revisionTaskIdentity(
	req BubbleRevisionRequest,
	mode revision.Mode,
	model string,
	budget revision.Budget,
) revision.TaskIdentity {
	return revision.TaskIdentity{
		ProjectID:          req.ProjectID,
		MessageID:          req.MessageID,
		VersionID:          req.VersionID,
		VersionIndex:       req.VersionIndex,
		Mode:               mode,
		ContentFingerprint: revision.ContentFingerprint(req.Content),
		ModelID:            model,
		InputBudgetTokens:  budget.MaxInputTokens,
		OutputBudgetTokens: budget.MaxOutputTokens,
	}
}

func runRevisionBatches(ctx context.Context, run revisionBatchRun) error {
	for _, batch := range run.plan.Batches {
		if err := revisionContextError(ctx); err != nil {
			markRevisionFailure(run.res, batch.Index, "自修改未完成，请稍后重试")
			return err
		}
		if prev, ok := run.completed[batch.Index]; ok {
			applyBatchCheckpoint(run.res, prev, batch, true, run.onProgress)
			continue
		}
		cp, err := executeRevisionBatch(
			ctx, run.client, run.model, run.maxOutputTokens, run.mode,
			run.req, run.sentences, batch, run.identity,
		)
		if err != nil {
			markRevisionFailure(run.res, batch.Index, err.Error())
			return err
		}
		applyBatchCheckpoint(run.res, cp, batch, false, nil)
		if saveErr := persistRevisionManifest(
			run.req.Store, run.cpKey, run.identity, run.res.Batches, run.res.TotalBatches,
		); saveErr != nil {
			markRevisionFailure(run.res, batch.Index, "断点保存失败，未推进本批进度")
			return saveErr
		}
		if run.onProgress != nil {
			run.onProgress(BubbleRevisionProgress{
				Done:  run.res.CompletedBatchCount,
				Total: run.res.TotalBatches,
				Label: batch.Label(),
			})
		}
	}
	return nil
}

func revisionContextError(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

func markRevisionFailure(res *revision.Result, batchIndex int, message string) {
	res.Error = message
	res.FailedBatchIndex = batchIndex
	res.CheckpointNotice = revision.FormatNotice(res.Issues)
}

func finalizeRevisionResult(
	res *revision.Result,
	sentences []revision.Sentence,
	store *CheckpointStore[revision.Manifest],
	cpKey string,
) {
	res.Ops, res.Issues = revision.ValidateCombination(sentences, res.Ops, res.Issues)
	revised, diff := revision.Apply(sentences, res.Ops)
	res.RevisedText = revised
	res.Diff = diff
	if len(res.Ops) == 0 {
		res.ValidEmpty = true
	}
	res.CheckpointNotice = revision.FormatNotice(res.Issues)
	if store != nil {
		_ = store.Delete(cpKey)
	}
}

func loadCompletedBatches(store *CheckpointStore[revision.Manifest], cpKey string, id revision.TaskIdentity) map[int]revision.BatchCheckpoint {
	completed := make(map[int]revision.BatchCheckpoint)
	if store == nil {
		return completed
	}
	manifest, ok, err := store.Load(cpKey)
	if err != nil || !ok {
		return completed
	}
	if manifest.Identity.ContentFingerprint != id.ContentFingerprint ||
		manifest.Identity.Mode != id.Mode ||
		manifest.Identity.MessageID != id.MessageID ||
		manifest.Identity.VersionIndex != id.VersionIndex {
		return completed
	}
	for _, b := range manifest.Batches {
		if b.Status == "completed" {
			completed[b.BatchIndex] = b
		}
	}
	return completed
}

func appendOversizedIssues(res *revision.Result, oversized []revision.Batch) {
	for _, ob := range oversized {
		for _, s := range ob.Sentences {
			res.Issues = append(res.Issues, revision.Issue{
				Code:       "oversized_sentence",
				SentenceID: s.ID,
				Message:    ob.OversizedReason,
			})
		}
	}
}

func applyBatchCheckpoint(res *revision.Result, cp revision.BatchCheckpoint, batch revision.Batch, reused bool, onProgress func(BubbleRevisionProgress)) {
	res.Batches = append(res.Batches, cp)
	res.Ops = append(res.Ops, cp.Ops...)
	res.Issues = append(res.Issues, cp.Issues...)
	if reused {
		res.Issues = append(res.Issues, revision.Issue{
			Code:    "checkpoint_reused",
			Message: fmt.Sprintf("已复用%s断点结果", batch.Label()),
		})
		res.BatchUsage = append(res.BatchUsage, cp.Usage)
		res.ReusedBatchCount++
	}
	res.CompletedBatchCount++
	if onProgress != nil {
		onProgress(BubbleRevisionProgress{
			Done:   res.CompletedBatchCount,
			Total:  res.TotalBatches,
			Reused: reused,
			Label:  batch.Label(),
		})
	}
}

func executeRevisionBatch(
	ctx context.Context,
	client llm.Client,
	model string,
	maxOutputTokens int,
	mode revision.Mode,
	req BubbleRevisionRequest,
	sentences []revision.Sentence,
	batch revision.Batch,
	identity revision.TaskIdentity,
) (revision.BatchCheckpoint, error) {
	msgs, err := revision.Prompt(batch, sentences, mode, req.Context, req.POV)
	if err != nil {
		return revision.BatchCheckpoint{}, err
	}
	llmReq := llm.NewRequest(model, msgs)
	llmReq.Stream = false
	llmReq.Temperature = 0.2
	llmReq.MaxTokens = max(maxOutputTokens, 1024)
	llmReq.AttemptID = fmt.Sprintf("%s-b%d", identity.Key(), batch.Index)

	raw, err := client.Complete(ctx, llmReq)
	if err != nil {
		return revision.BatchCheckpoint{}, fmt.Errorf("自修改未完成（%s）：%w", batch.Label(), err)
	}

	allowed := make(map[string]struct{}, len(batch.Sentences))
	for _, s := range batch.Sentences {
		allowed[s.ID] = struct{}{}
	}
	batchOps, batchIssues, parseErr := revision.Parse(raw, sentences, allowed)
	if parseErr != nil && len(batchIssues) == 0 {
		return revision.BatchCheckpoint{}, fmt.Errorf("自修改未完成（%s）：%w", batch.Label(), parseErr)
	}

	return revision.BatchCheckpoint{
		Identity:    identity,
		BatchIndex:  batch.Index,
		BatchCount:  batch.Total,
		SentenceIDs: batch.SentenceIDs(),
		Status:      "completed",
		Ops:         batchOps,
		Issues:      batchIssues,
		CompletedAt: time.Now().UnixMilli(),
	}, nil
}

func persistRevisionManifest(store *CheckpointStore[revision.Manifest], cpKey string, identity revision.TaskIdentity, batches []revision.BatchCheckpoint, total int) error {
	if store == nil {
		return nil
	}
	return store.Save(cpKey, revision.Manifest{
		Identity:   identity,
		Batches:    slices.Clone(batches),
		BatchCount: total,
		UpdatedAt:  time.Now().UnixMilli(),
	})
}
