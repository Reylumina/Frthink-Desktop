package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"frthink/internal/core/store"
)

// CheckpointStore persists typed pipeline state as atomic JSON files under dir.
type CheckpointStore[S any] struct {
	dir string
}

// NewCheckpointStore creates a CheckpointStore rooted at dir.
func NewCheckpointStore[S any](dir string) *CheckpointStore[S] {
	return &CheckpointStore[S]{dir: dir}
}

func (c *CheckpointStore[S]) pathFor(id string) string {
	safe := strings.ReplaceAll(strings.TrimSpace(id), string(os.PathSeparator), "_")
	safe = strings.ReplaceAll(safe, "/", "_")
	if safe == "" {
		safe = "default"
	}
	return filepath.Join(c.dir, safe+".json")
}

// Load reads the persisted state for id. It returns (zero, false, nil) when
// no checkpoint exists yet.
func (c *CheckpointStore[S]) Load(id string) (S, bool, error) {
	var zero S
	data, err := os.ReadFile(c.pathFor(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return zero, false, nil
		}
		return zero, false, err
	}
	var state S
	if err := json.Unmarshal(data, &state); err != nil {
		return zero, false, err
	}
	return state, true, nil
}

// Save atomically persists state for id as JSON.
func (c *CheckpointStore[S]) Save(id string, state S) error {
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteFileAtomic(c.pathFor(id), func(w io.Writer) error {
		_, err := w.Write(raw)
		return err
	})
}

// Delete removes the persisted checkpoint for id if it exists.
func (c *CheckpointStore[S]) Delete(id string) error {
	err := os.Remove(c.pathFor(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Stage is a single named step in a multi-stage pipeline over state S.
type Stage[S any] struct {
	Name string
	Run  func(ctx context.Context, state *S) error
}

// RunStages executes stages sequentially on state, checking ctx cancellation
// between stages and invoking onStage after each stage completes.
func RunStages[S any](
	ctx context.Context,
	stages []Stage[S],
	state *S,
	onStage func(done, total int, name string),
) error {
	_, err := RunResumableStages(ctx, stages, state, 0, onStage, nil)
	return err
}

// RunResumableStages runs stages starting at startIndex, checking ctx
// cancellation before each stage, calling onStage after completion, and
// persisting progress via saveCheckpoint(nextIndex, *state) when provided.
// It returns the index of the next stage to run (len(stages) when complete).
func RunResumableStages[S any](
	ctx context.Context,
	stages []Stage[S],
	state *S,
	startIndex int,
	onStage func(done, total int, name string),
	saveCheckpoint func(nextIndex int, state S) error,
) (int, error) {
	if state == nil {
		return startIndex, errors.New("pipeline state must not be nil")
	}
	if startIndex < 0 {
		startIndex = 0
	}
	total := len(stages)
	for i := startIndex; i < total; i++ {
		if ctx != nil {
			if err := ctx.Err(); err != nil {
				return i, err
			}
		}
		stage := stages[i]
		if stage.Run != nil {
			if err := stage.Run(ctx, state); err != nil {
				return i, err
			}
		}
		next := i + 1
		if saveCheckpoint != nil {
			if err := saveCheckpoint(next, *state); err != nil {
				return next, err
			}
		}
		if onStage != nil {
			onStage(next, total, stage.Name)
		}
	}
	return total, nil
}
