package runtime

import (
	"context"
	"path/filepath"

	"frthink/internal/core/models"
	"frthink/internal/core/workflow"
	"frthink/internal/engine/workspace"
)

// StyleCheckpointStore returns a CheckpointStore rooted under ws's store directory.
func StyleCheckpointStore(ws *workspace.Service) *CheckpointStore[models.StyleCheckpoint] {
	if ws == nil || ws.Store() == nil {
		return nil
	}
	return NewCheckpointStore[models.StyleCheckpoint](filepath.Join(ws.Store().Root, "style_checkpoints"))
}

// HasStyleCheckpoint reports whether a resumable style checkpoint exists for taskID.
func HasStyleCheckpoint(ws *workspace.Service, taskID string) bool {
	cpStore := StyleCheckpointStore(ws)
	if cpStore == nil || taskID == "" {
		return false
	}
	_, ok, err := cpStore.Load(taskID)
	return err == nil && ok
}

// DeleteStyleCheckpoint removes any resumable style checkpoint for taskID.
func DeleteStyleCheckpoint(ws *workspace.Service, taskID string) {
	if cpStore := StyleCheckpointStore(ws); cpStore != nil && taskID != "" {
		_ = cpStore.Delete(taskID)
	}
}

// RunStyleLearning executes or resumes the three-stage style-learning pipeline
// using ModelRoleStyleEdit and persists checkpoints via store when provided.
func (r *ProviderRuntime) RunStyleLearning(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	taskID string,
	sourceText string,
	store *CheckpointStore[models.StyleCheckpoint],
	onStage func(stage string, done, total int, cp models.StyleCheckpoint),
) (models.StyleSkill, models.StyleCheckpoint, error) {
	model := ResolveRoleModel(settings, provider, models.ModelRoleStyleEdit)
	client := r.NewClient(provider, apiKey)

	var cpPtr *models.StyleCheckpoint
	if store != nil && taskID != "" {
		if loaded, ok, err := store.Load(taskID); err == nil && ok {
			cpPtr = &loaded
		}
	}

	var saveFn func(cp models.StyleCheckpoint) error
	if store != nil && taskID != "" {
		saveFn = func(cp models.StyleCheckpoint) error {
			return store.Save(taskID, cp)
		}
	}

	skill, finalCP, err := workflow.RunStyleLearning(ctx, workflow.StyleLearningOptions{
		Client:         client,
		Model:          model,
		SourceText:     sourceText,
		Checkpoint:     cpPtr,
		OnStage:        onStage,
		SaveCheckpoint: saveFn,
	})
	if err == nil && store != nil && taskID != "" {
		_ = store.Delete(taskID)
	}
	return skill, finalCP, err
}

// ConvertImportedAsset runs pure format conversion for an imported skill or
// writing style using ModelRoleStyleEdit.
func (r *ProviderRuntime) ConvertImportedAsset(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	mode string,
	rawText string,
	stripNames bool,
) (models.ImportedAsset, error) {
	model := ResolveRoleModel(settings, provider, models.ModelRoleStyleEdit)
	client := r.NewClient(provider, apiKey)
	return workflow.ConvertImportedAsset(ctx, client, model, mode, rawText, stripNames)
}
