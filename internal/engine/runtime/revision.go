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
	if ws == nil || ws.Store() == nil {
		return nil
	}
	return NewCheckpointStore[revision.Manifest](filepath.Join(ws.Store().Root, "revision_checkpoints"))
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

// DeleteRevisionCheckpoint removes any resumable revision checkpoint for key.
func DeleteRevisionCheckpoint(ws *workspace.Service, key string) {
	if cpStore := RevisionCheckpointStore(ws); cpStore != nil && key != "" {
		_ = cpStore.Delete(key)
	}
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
	role := models.ModelRoleStyleEdit
	if mode == revision.ModeStructure {
		role = models.ModelRoleStructureEdit
	}
	model := ResolveRoleModel(settings, provider, role)
	if model == "" {
		return revision.Result{Error: "请先配置可用于自修改的模型"}, errors.New("请先配置可用于自修改的模型")
	}

	contentHash := revision.ContentFingerprint(req.Content)
	sentences := revision.Split(req.Content)
	if len(sentences) == 0 {
		return revision.Result{
			Error: "没有可修改的正文",
		}, errors.New("没有可修改的正文")
	}

	maxIn := cmp.Or(req.MaxInputTokens, 16000)
	maxOut := cmp.Or(req.MaxOutputTokens, provider.MaxTokens, 4096)
	budget := revision.NewBudget(maxIn, maxOut, mode, req.Context)
	plan := revision.Pack(sentences, budget)

	identity := revision.TaskIdentity{
		ProjectID:          req.ProjectID,
		MessageID:          req.MessageID,
		VersionID:          req.VersionID,
		VersionIndex:       req.VersionIndex,
		Mode:               mode,
		ContentFingerprint: contentHash,
		ModelID:            model,
		InputBudgetTokens:  budget.MaxInputTokens,
		OutputBudgetTokens: budget.MaxOutputTokens,
	}
	cpKey := identity.Key()

	res := revision.Result{
		Identity:     identity,
		Sentences:    sentences,
		TotalBatches: len(plan.Batches),
	}

	completed := loadCompletedBatches(req.Store, cpKey, identity)
	appendOversizedIssues(&res, plan.Oversized)

	client := r.NewClient(provider, apiKey)
	for _, batch := range plan.Batches {
		if ctx != nil {
			if err := ctx.Err(); err != nil {
				res.Error = "自修改未完成，请稍后重试"
				res.FailedBatchIndex = batch.Index
				res.CheckpointNotice = revision.FormatNotice(res.Issues)
				return res, err
			}
		}

		if prev, ok := completed[batch.Index]; ok {
			applyBatchCheckpoint(&res, prev, batch, true, onProgress)
			continue
		}

		cp, err := executeRevisionBatch(ctx, client, model, budget.MaxOutputTokens, mode, req, sentences, batch, identity)
		if err != nil {
			res.Error = err.Error()
			res.FailedBatchIndex = batch.Index
			res.CheckpointNotice = revision.FormatNotice(res.Issues)
			return res, err
		}

		applyBatchCheckpoint(&res, cp, batch, false, nil)
		if saveErr := persistRevisionManifest(req.Store, cpKey, identity, res.Batches, res.TotalBatches); saveErr != nil {
			res.Error = "断点保存失败，未推进本批进度"
			res.FailedBatchIndex = batch.Index
			res.CheckpointNotice = revision.FormatNotice(res.Issues)
			return res, saveErr
		}
		if onProgress != nil {
			onProgress(BubbleRevisionProgress{
				Done:  res.CompletedBatchCount,
				Total: res.TotalBatches,
				Label: batch.Label(),
			})
		}
	}

	res.Ops, res.Issues = revision.ValidateCombination(sentences, res.Ops, res.Issues)
	revised, diff := revision.Apply(sentences, res.Ops)
	res.RevisedText = revised
	res.Diff = diff
	if len(res.Ops) == 0 {
		res.ValidEmpty = true
	}
	res.CheckpointNotice = revision.FormatNotice(res.Issues)
	if req.Store != nil {
		_ = req.Store.Delete(cpKey)
	}
	return res, nil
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
