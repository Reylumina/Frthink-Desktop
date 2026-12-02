package store

import (
	"os"
	"path/filepath"
)

// graphWALPath is the story-graph write-ahead log beside the baseline graph file.
func (s *Store) graphWALPath(projectID string) string {
	return filepath.Join(s.projectDir(projectID), "story_graph.wal")
}

// LoadStoryGraphWAL returns the raw log, which is already sealed frame by frame. A
// missing file returns nil so a book without a log opens from its baseline.
func (s *Store) LoadStoryGraphWAL(projectID string) ([]byte, error) {
	data, err := os.ReadFile(s.graphWALPath(projectID))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return data, nil
}

// AppendStoryGraphWAL adds prepared frames to the end of the log and flushes them.
// The frames are sealed by the caller, because the log holds one cipher frame per
// record rather than one envelope around the file.
func (s *Store) AppendStoryGraphWAL(projectID string, frames []byte) error {
	if len(frames) == 0 {
		return nil
	}
	path := s.graphWALPath(projectID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.Write(frames); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// TruncateStoryGraphWAL cuts the log back to size, which drops a torn last frame
// after a crash.
func (s *Store) TruncateStoryGraphWAL(projectID string, size int64) error {
	path := s.graphWALPath(projectID)
	if size <= 0 {
		return os.Remove(path)
	}
	return os.Truncate(path, size)
}

// RemoveStoryGraphWAL deletes the log after it has been folded into the baseline.
func (s *Store) RemoveStoryGraphWAL(projectID string) error {
	err := os.Remove(s.graphWALPath(projectID))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
