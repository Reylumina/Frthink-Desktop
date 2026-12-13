package store

import (
	"path/filepath"
)

// LoadNarrative reads the narrative workspace JSON. A missing file returns
// nil so a new book starts with an empty workspace.
func (s *Store) LoadNarrative(projectID string) ([]byte, error) {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return nil, err
	}
	data, exists, err := s.readEncryptedFile(filepath.Join(dir, "narrative.json"))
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
	dir, err := s.projectDir(projectID)
	if err != nil {
		return err
	}
	return s.writeEncryptedFile(filepath.Join(dir, "narrative.json"), data)
}
