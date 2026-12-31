package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"frthink/internal/core/models"
	"frthink/internal/core/pccore"
	"frthink/internal/engine/workspace"
)

const remoteCoreHTTPTimeout = 15 * time.Second

// RemoteTranslationPollInterval paces managed translation task polling.
const RemoteTranslationPollInterval = 1500 * time.Millisecond

// RemoteCoreStatus summarizes a paired remote PC Core server's health and capabilities.
type RemoteCoreStatus struct {
	Status          string                          `json:"status"`
	Service         string                          `json:"service"`
	Version         string                          `json:"version"`
	Protocol        string                          `json:"protocol"`
	Capabilities    models.DistillationCapabilities `json:"capabilities"`
	LauncherURL     string                          `json:"launcherUrl,omitempty"`
	LauncherHealthy bool                            `json:"launcherHealthy,omitempty"`
}

func remoteCoreHTTPClient() *http.Client {
	return &http.Client{Timeout: remoteCoreHTTPTimeout}
}

func normalizeRemoteCoreConfig(cfg workspace.RemoteCoreConfig) (workspace.RemoteCoreConfig, error) {
	cfg = cfg.Normalized()
	cfg.BaseURL = cfg.EffectiveBaseURL()
	if cfg.BaseURL == "" {
		return cfg, errors.New("请先填写远端 PC Core 地址")
	}
	if !strings.HasPrefix(cfg.BaseURL, "http://") && !strings.HasPrefix(cfg.BaseURL, "https://") {
		return cfg, errors.New("远端地址需以 http:// 或 https:// 开头")
	}
	return cfg, nil
}

func remoteCoreGetJSON(ctx context.Context, cfg workspace.RemoteCoreConfig, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.BaseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if cfg.Token != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.Token)
	}
	resp, err := remoteCoreHTTPClient().Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Core 请求失败 HTTP %d", resp.StatusCode) //nolint:staticcheck // exact v0.8.405 user-facing error prefix
	}
	if out != nil && len(strings.TrimSpace(string(raw))) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

// TestRemoteCore verifies connectivity against /v1/health and /v1/distillation/capabilities.
func (r *ProviderRuntime) TestRemoteCore(ctx context.Context, cfg workspace.RemoteCoreConfig) (RemoteCoreStatus, error) {
	cfg, err := normalizeRemoteCoreConfig(cfg)
	if err != nil {
		return RemoteCoreStatus{}, err
	}
	var health struct {
		Status   string `json:"status"`
		Service  string `json:"service"`
		Version  string `json:"version"`
		Protocol string `json:"protocol"`
	}
	if err := remoteCoreGetJSON(ctx, cfg, "/v1/health", &health); err != nil {
		return RemoteCoreStatus{}, err
	}
	var caps models.DistillationCapabilities
	if err := remoteCoreGetJSON(ctx, cfg, "/v1/distillation/capabilities", &caps); err != nil {
		return RemoteCoreStatus{}, err
	}
	status := RemoteCoreStatus{
		Status:       health.Status,
		Service:      health.Service,
		Version:      health.Version,
		Protocol:     health.Protocol,
		Capabilities: caps,
	}
	if launcherURL := cfg.EffectiveLauncherURL(); launcherURL != "" && (strings.HasPrefix(launcherURL, "http://") || strings.HasPrefix(launcherURL, "https://")) {
		launcherCfg := cfg
		launcherCfg.BaseURL = launcherURL
		if err := remoteCoreGetJSON(ctx, launcherCfg, "/v1/launcher/health", nil); err == nil {
			status.LauncherURL = launcherURL
			status.LauncherHealthy = true
		}
	}
	return status, nil
}

// RunRemoteDistillation runs heavy distillation on a paired remote PC Core server.
func (r *ProviderRuntime) RunRemoteDistillation(
	ctx context.Context,
	cfg workspace.RemoteCoreConfig,
	title string,
	text string,
	modelID string,
	baseline *models.DistillationBaseline,
	onProgress func(done, total int, stage string),
) (models.VerifiedPatch, error) {
	cfg, err := normalizeRemoteCoreConfig(cfg)
	if err != nil {
		return models.VerifiedPatch{}, err
	}
	_ = modelID
	if title = strings.TrimSpace(title); title != "" {
		if baseline == nil {
			baseline = &models.DistillationBaseline{SourceID: title}
		} else if strings.TrimSpace(baseline.SourceID) == "" {
			copied := *baseline
			copied.SourceID = title
			baseline = &copied
		}
	}
	client := pccore.NewDistillClientURL(cfg.BaseURL, cfg.Token)
	return client.Run(ctx, text, baseline, onProgress)
}

// ResolveRemoteDistillConflict forwards a conflict resolution to a paired remote PC Core server.
func (r *ProviderRuntime) ResolveRemoteDistillConflict(
	ctx context.Context,
	cfg workspace.RemoteCoreConfig,
	conflictID string,
	resolution string,
	note string,
) (models.ConflictCase, error) {
	cfg, err := normalizeRemoteCoreConfig(cfg)
	if err != nil {
		return models.ConflictCase{}, err
	}
	client := pccore.NewDistillClientURL(cfg.BaseURL, cfg.Token)
	return client.ResolveConflict(ctx, conflictID, resolution, note)
}

// PauseRemoteDistillJob requests pausing an active distillation job on a remote PC Core server.
func (r *ProviderRuntime) PauseRemoteDistillJob(ctx context.Context, cfg workspace.RemoteCoreConfig, jobID string) (models.DistillationJob, error) {
	cfg, err := normalizeRemoteCoreConfig(cfg)
	if err != nil {
		return models.DistillationJob{}, err
	}
	return pccore.NewDistillClientURL(cfg.BaseURL, cfg.Token).PauseJob(ctx, jobID)
}

// ResumeRemoteDistillJob requests resuming a paused distillation job on a remote PC Core server.
func (r *ProviderRuntime) ResumeRemoteDistillJob(ctx context.Context, cfg workspace.RemoteCoreConfig, jobID string) (models.DistillationJob, error) {
	cfg, err := normalizeRemoteCoreConfig(cfg)
	if err != nil {
		return models.DistillationJob{}, err
	}
	return pccore.NewDistillClientURL(cfg.BaseURL, cfg.Token).ResumeJob(ctx, jobID)
}

// DeleteRemoteDistillJob removes a distillation job on a remote PC Core server.
func (r *ProviderRuntime) DeleteRemoteDistillJob(ctx context.Context, cfg workspace.RemoteCoreConfig, jobID string) error {
	cfg, err := normalizeRemoteCoreConfig(cfg)
	if err != nil {
		return err
	}
	return pccore.NewDistillClientURL(cfg.BaseURL, cfg.Token).DeleteJob(ctx, jobID)
}

// ListRemoteLocalModels fetches discovered core-local/* model IDs from a remote PC Core.
func (r *ProviderRuntime) ListRemoteLocalModels(ctx context.Context, cfg workspace.RemoteCoreConfig) ([]string, error) {
	cfg, err := normalizeRemoteCoreConfig(cfg)
	if err != nil {
		return nil, err
	}
	client := pccore.NewClient(cfg.BaseURL, cfg.Token, remoteCoreHTTPClient())
	entries, err := client.ListLocalModels(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, entry.ID)
	}
	return ids, nil
}

// ListRemoteTranslationTasks lists managed translation tasks on a remote PC Core.
func (r *ProviderRuntime) ListRemoteTranslationTasks(ctx context.Context, cfg workspace.RemoteCoreConfig) ([]models.ManagedTranslationTask, error) {
	cfg, err := normalizeRemoteCoreConfig(cfg)
	if err != nil {
		return nil, err
	}
	client := pccore.NewClient(cfg.BaseURL, cfg.Token, remoteCoreHTTPClient())
	return client.ListTranslationTasks(ctx)
}

// CreateRemoteTranslationTask submits a managed translation task to a remote PC Core.
func (r *ProviderRuntime) CreateRemoteTranslationTask(ctx context.Context, cfg workspace.RemoteCoreConfig, req pccore.TranslationTaskRequest) (models.ManagedTranslationTask, error) {
	cfg, err := normalizeRemoteCoreConfig(cfg)
	if err != nil {
		return models.ManagedTranslationTask{}, err
	}
	client := pccore.NewClient(cfg.BaseURL, cfg.Token, remoteCoreHTTPClient())
	return client.CreateTranslationTask(ctx, req)
}

// GetRemoteTranslationTask fetches one page of segments for a managed translation task.
func (r *ProviderRuntime) GetRemoteTranslationTask(ctx context.Context, cfg workspace.RemoteCoreConfig, id string, after, limit int) (models.ManagedTranslationTask, error) {
	cfg, err := normalizeRemoteCoreConfig(cfg)
	if err != nil {
		return models.ManagedTranslationTask{}, err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return models.ManagedTranslationTask{}, errors.New("invalid translation task id")
	}
	if after < 0 {
		return models.ManagedTranslationTask{}, errors.New("after must be >= 0")
	}
	if limit <= 0 {
		limit = 16
	}
	path := fmt.Sprintf("/v1/translations/tasks/%s?after=%d&limit=%d", id, after, limit)
	var task models.ManagedTranslationTask
	if err := remoteCoreGetJSON(ctx, cfg, path, &task); err != nil {
		return models.ManagedTranslationTask{}, err
	}
	if task.Segments == nil {
		task.Segments = []models.ManagedTranslationSegment{}
	}
	return task, nil
}

// PauseRemoteTranslationTask pauses a managed translation task on a remote PC Core.
func (r *ProviderRuntime) PauseRemoteTranslationTask(ctx context.Context, cfg workspace.RemoteCoreConfig, id string) (models.ManagedTranslationTask, error) {
	cfg, err := normalizeRemoteCoreConfig(cfg)
	if err != nil {
		return models.ManagedTranslationTask{}, err
	}
	client := pccore.NewClient(cfg.BaseURL, cfg.Token, remoteCoreHTTPClient())
	return client.PauseTranslationTask(ctx, id)
}

// ResumeRemoteTranslationTask resumes a paused managed translation task on a remote PC Core.
func (r *ProviderRuntime) ResumeRemoteTranslationTask(ctx context.Context, cfg workspace.RemoteCoreConfig, id string) (models.ManagedTranslationTask, error) {
	cfg, err := normalizeRemoteCoreConfig(cfg)
	if err != nil {
		return models.ManagedTranslationTask{}, err
	}
	client := pccore.NewClient(cfg.BaseURL, cfg.Token, remoteCoreHTTPClient())
	return client.ResumeTranslationTask(ctx, id)
}

// BuildRemoteTranslationRequest builds a v0.8.405 TranslationTaskRequest with
// deterministic 64-hex project_id/client_id hashes and a normalized glossary snapshot.
func BuildRemoteTranslationRequest(
	owner string,
	projectID string,
	target string,
	sourceText string,
	model string,
	startIndex int,
	chunks []string,
	glossary []models.TranslationGlossaryEntry,
) pccore.TranslationTaskRequest {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		owner = "local"
	}
	if startIndex < 0 {
		startIndex = 0
	}
	trimmedModel := strings.TrimSpace(model)
	sourceHash := models.ContentHash(sourceText)
	managedProjectID := models.ManagedTranslationProjectID(owner, projectID)
	clientID := models.ManagedTranslationClientID(owner, projectID, target, sourceHash, trimmedModel, startIndex)

	var terms map[string]string
	for _, entry := range models.NormalizeGlossary(glossary) {
		if terms == nil {
			terms = make(map[string]string)
		}
		terms[entry.Source] = entry.Target
	}

	return pccore.TranslationTaskRequest{
		ClientID:         clientID,
		ProjectID:        managedProjectID,
		Target:           target,
		SourceHash:       sourceHash,
		Model:            trimmedModel,
		Chunks:           chunks,
		StartIndex:       startIndex,
		TranslationTerms: terms,
	}
}
