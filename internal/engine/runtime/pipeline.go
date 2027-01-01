package runtime

import (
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
