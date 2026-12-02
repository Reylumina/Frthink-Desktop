package store

import (
	"path/filepath"
)

// LoadStoryGraph reads the encrypted story graph. A missing file returns nil.
func (s *Store) LoadStoryGraph(projectID string) ([]byte, error) {
	data, exists, err := s.readEncryptedFile(filepath.Join(s.projectDir(projectID), "story_graph.json"))
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	return data, nil
}

// SaveStoryGraph writes the graph without its checkpoint cache. The caller
// strips checkpoints before persisting, as the iOS build does.
func (s *Store) SaveStoryGraph(projectID string, data []byte) error {
	return s.writeEncryptedFile(
		filepath.Join(s.projectDir(projectID), "story_graph.json"),
		data,
	)
}
