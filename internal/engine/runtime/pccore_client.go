package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

// RemoteCoreStatus summarizes a paired remote PC Core server's health and capabilities.
type RemoteCoreStatus struct {
	Status       string                          `json:"status"`
	Service      string                          `json:"service"`
	Version      string                          `json:"version"`
	Protocol     string                          `json:"protocol"`
	Capabilities models.DistillationCapabilities `json:"capabilities"`
}

func remoteCoreHTTPClient() *http.Client {
	return &http.Client{Timeout: remoteCoreHTTPTimeout}
}

func normalizeRemoteCoreConfig(cfg workspace.RemoteCoreConfig) (workspace.RemoteCoreConfig, error) {
	cfg = cfg.Normalized()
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
	return RemoteCoreStatus{
		Status:       health.Status,
		Service:      health.Service,
		Version:      health.Version,
		Protocol:     health.Protocol,
		Capabilities: caps,
	}, nil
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
func (r *ProviderRuntime) ListRemoteTranslationTasks(ctx context.Context, cfg workspace.RemoteCoreConfig) ([]TranslationTask, error) {
	cfg, err := normalizeRemoteCoreConfig(cfg)
	if err != nil {
		return nil, err
	}
	client := pccore.NewClient(cfg.BaseURL, cfg.Token, remoteCoreHTTPClient())
	return client.ListTranslationTasks(ctx)
}

// CreateRemoteTranslationTask submits a managed translation task to a remote PC Core.
func (r *ProviderRuntime) CreateRemoteTranslationTask(ctx context.Context, cfg workspace.RemoteCoreConfig, req TranslationTaskRequest) (TranslationTask, error) {
	cfg, err := normalizeRemoteCoreConfig(cfg)
	if err != nil {
		return TranslationTask{}, err
	}
	client := pccore.NewClient(cfg.BaseURL, cfg.Token, remoteCoreHTTPClient())
	return client.CreateTranslationTask(ctx, req)
}

// PauseRemoteTranslationTask pauses a managed translation task on a remote PC Core.
func (r *ProviderRuntime) PauseRemoteTranslationTask(ctx context.Context, cfg workspace.RemoteCoreConfig, id string) (TranslationTask, error) {
	cfg, err := normalizeRemoteCoreConfig(cfg)
	if err != nil {
		return TranslationTask{}, err
	}
	client := pccore.NewClient(cfg.BaseURL, cfg.Token, remoteCoreHTTPClient())
	return client.PauseTranslationTask(ctx, id)
}

// ResumeRemoteTranslationTask resumes a paused managed translation task on a remote PC Core.
func (r *ProviderRuntime) ResumeRemoteTranslationTask(ctx context.Context, cfg workspace.RemoteCoreConfig, id string) (TranslationTask, error) {
	cfg, err := normalizeRemoteCoreConfig(cfg)
	if err != nil {
		return TranslationTask{}, err
	}
	client := pccore.NewClient(cfg.BaseURL, cfg.Token, remoteCoreHTTPClient())
	return client.ResumeTranslationTask(ctx, id)
}

// BuildRemoteTranslationRequest builds a v0.8.405 TranslationTaskRequest with
// a deterministic 64-hex client_id and filtered glossary snapshot.
func BuildRemoteTranslationRequest(
	projectID string,
	target string,
	sourceText string,
	model string,
	chunks []string,
	glossary []models.TranslationGlossaryEntry,
) TranslationTaskRequest {
	sourceSum := sha256.Sum256([]byte(sourceText))
	sourceHash := hex.EncodeToString(sourceSum[:])
	clientSum := sha256.Sum256([]byte(projectID + "\x00" + target + "\x00" + sourceHash + "\x00" + model))
	clientID := hex.EncodeToString(clientSum[:])

	var terms map[string]string
	for _, entry := range glossary {
		if !entry.IsEnabled() {
			continue
		}
		src := strings.TrimSpace(entry.Source)
		dst := strings.TrimSpace(entry.Target)
		if src == "" || dst == "" {
			continue
		}
		if terms == nil {
			terms = make(map[string]string)
		}
		if _, exists := terms[src]; !exists {
			terms[src] = dst
		}
	}

	return TranslationTaskRequest{
		ClientID:         clientID,
		ProjectID:        projectID,
		Target:           target,
		SourceHash:       sourceHash,
		Model:            strings.TrimSpace(model),
		Chunks:           chunks,
		StartIndex:       0,
		TranslationTerms: terms,
	}
}
