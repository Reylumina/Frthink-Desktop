package runtime

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"frthink/internal/core/distill"
	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

// QuickDistillCheckpointStore persists resumable Quick Distillation checkpoints
// as JSON files on disk (or in memory when dir is empty).
type QuickDistillCheckpointStore struct {
	mu  sync.Mutex
	dir string
	mem map[string]distill.QuickCheckpoint
}

// NewQuickDistillCheckpointStore creates a checkpoint store rooted at dir.
func NewQuickDistillCheckpointStore(dir string) *QuickDistillCheckpointStore {
	return &QuickDistillCheckpointStore{
		dir: strings.TrimSpace(dir),
		mem: map[string]distill.QuickCheckpoint{},
	}
}

func (s *QuickDistillCheckpointStore) pathFor(taskID string) string {
	safe := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, taskID)
	if safe == "" {
		safe = "default"
	}
	return filepath.Join(s.dir, safe+".json")
}

// Save persists cp atomically under cp.TaskID.
func (s *QuickDistillCheckpointStore) Save(cp distill.QuickCheckpoint) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dir == "" {
		s.mem[cp.TaskID] = cp
		return nil
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(cp)
	if err != nil {
		return err
	}
	target := s.pathFor(cp.TaskID)
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

// Load reads a saved checkpoint for taskID.
func (s *QuickDistillCheckpointStore) Load(taskID string) (distill.QuickCheckpoint, bool, error) {
	if s == nil {
		return distill.QuickCheckpoint{}, false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dir == "" {
		cp, ok := s.mem[taskID]
		return cp, ok, nil
	}
	data, err := os.ReadFile(s.pathFor(taskID))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return distill.QuickCheckpoint{}, false, nil
		}
		return distill.QuickCheckpoint{}, false, err
	}
	var cp distill.QuickCheckpoint
	if err := json.Unmarshal(data, &cp); err != nil {
		return distill.QuickCheckpoint{}, false, err
	}
	return cp, true, nil
}

// HasQuickDistillCheckpoint reports whether a checkpoint exists for taskID.
func (s *QuickDistillCheckpointStore) HasQuickDistillCheckpoint(taskID string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dir == "" {
		_, ok := s.mem[taskID]
		return ok
	}
	_, err := os.Stat(s.pathFor(taskID))
	return err == nil
}

// DeleteQuickDistillCheckpoint removes the checkpoint for taskID.
func (s *QuickDistillCheckpointStore) DeleteQuickDistillCheckpoint(taskID string) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dir == "" {
		delete(s.mem, taskID)
		return nil
	}
	err := os.Remove(s.pathFor(taskID))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// QuickDistillInput configures one ProviderRuntime.RunQuickDistill call.
type QuickDistillInput struct {
	TaskID             string
	Manuscript         string
	BodyRevision       int
	DistillInstruction string
	IncludeEvidence    bool
	EnableReread       bool
	MaxOutputTokens    int
	CheckpointStore    *QuickDistillCheckpointStore
}

type runtimeQuickCaller struct {
	runtime  *ProviderRuntime
	settings models.AppSettings
	provider models.ProviderSetting
	apiKey   string
	maxToks  int
}

func (c runtimeQuickCaller) Call(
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
	req.Temperature = 0.2
	client := c.runtime.NewClient(c.provider, c.apiKey)
	return client.Complete(ctx, req)
}

// RunQuickDistill executes the resumable v0.8.405 Quick Distillation pipeline,
// routing requests through models.ModelRoleWorld and persisting checkpoints
// after each stage when CheckpointStore is provided.
func (r *ProviderRuntime) RunQuickDistill(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	in QuickDistillInput,
	onProgress func(*distill.QuickCheckpoint),
) (distill.QuickResult, error) {
	var cp distill.QuickCheckpoint
	if in.CheckpointStore != nil && in.TaskID != "" {
		if saved, ok, err := in.CheckpointStore.Load(in.TaskID); err == nil && ok && saved.Status != "completed" {
			cp = saved
		}
	}
	if cp.TaskID == "" {
		cp = distill.NewQuickCheckpoint(in.TaskID)
	}
	maxToks := cmp.Or(in.MaxOutputTokens, provider.MaxTokens, 4096)
	caller := runtimeQuickCaller{
		runtime:  r,
		settings: settings,
		provider: provider,
		apiKey:   apiKey,
		maxToks:  maxToks,
	}
	return distill.RunQuick(ctx, caller, &cp, distill.QuickInput{
		TaskID:             in.TaskID,
		Manuscript:         in.Manuscript,
		BodyRevision:       in.BodyRevision,
		DistillInstruction: in.DistillInstruction,
		IncludeEvidence:    in.IncludeEvidence,
		EnableReread:       in.EnableReread,
	}, func(cur *distill.QuickCheckpoint) {
		if in.CheckpointStore != nil {
			_ = in.CheckpointStore.Save(*cur)
		}
		if onProgress != nil {
			onProgress(cur)
		}
	})
}

// ValidateDistillBinding delegates heavy distillation job binding and
// workspace protocol validation to internal/core/distill.
func ValidateDistillBinding(job models.DistillationJob, expected models.DistillationJobBinding) error {
	return distill.ValidateBinding(job, expected)
}

// VerifyWorldEvidence verifies a slice of evidence facts verbatim against body.
func VerifyWorldEvidence(body string, facts []models.WorldEvidenceFact, bodyRevision int) distill.VerifyReport {
	return distill.VerifyFacts(body, facts, bodyRevision)
}
