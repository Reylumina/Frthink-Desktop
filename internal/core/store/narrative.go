package store

import (
	"path/filepath"
)

// LoadNarrative reads the narrative workspace JSON. A missing file returns
// nil so a new book starts with an empty workspace.
func (s *Store) LoadNarrative(projectID string) ([]byte, error) {
	data, exists, err := s.readEncryptedFile(filepath.Join(s.projectDir(projectID), "narrative.json"))
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	return data, nil
}

// SaveNarrative writes the narrative workspace encrypted and atomically.
func (s *Store) SaveNarrative(projectID string, data []byte) error {
	return s.writeEncryptedFile(
		filepath.Join(s.projectDir(projectID), "narrative.json"),
		data,
	)
}
