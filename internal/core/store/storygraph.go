package store

import (
	"path/filepath"
)

// LoadStoryGraph reads the encrypted story graph. A missing file returns nil.
func (s *Store) LoadStoryGraph(projectID string) ([]byte, error) {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return nil, err
	}
	data, exists, err := s.readEncryptedFile(filepath.Join(dir, "story_graph.json"))
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	return data, nil
}

// SaveStoryGraph writes the graph without its checkpoint cache. The caller
// strips checkpoints before persisting so stored graphs stay compact.
func (s *Store) SaveStoryGraph(projectID string, data []byte) error {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return err
	}
	return s.writeEncryptedFile(filepath.Join(dir, "story_graph.json"), data)
}
