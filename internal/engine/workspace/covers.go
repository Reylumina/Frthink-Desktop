package workspace

import (
	"fmt"
	"path/filepath"
)

// CoverPath returns the expected external cover file path for projectID.
func (s *Service) CoverPath(projectID string) string {
	if s == nil || s.store == nil {
		return ""
	}
	return filepath.Join(s.store.ProjectDir(projectID), "cover.b64")
}

// LoadCover returns the base64 cover payload for projectID from its external
// file, falling back to any legacy inline project.json cover.
func (s *Service) LoadCover(projectID string) (string, error) {
	if s == nil || s.store == nil {
		return "", nil
	}
	return s.store.LoadProjectCover(projectID)
}

// HasCover reports whether projectID has a stored cover payload.
func (s *Service) HasCover(projectID string) bool {
	if s == nil || s.store == nil {
		return false
	}
	return s.store.HasProjectCover(projectID)
}

// SaveCover writes the encrypted cover file for projectID.
func (s *Service) SaveCover(projectID, payload string) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("workspace store is not initialized")
	}
	return s.store.SaveProjectCover(projectID, payload)
}

// DeleteCover removes an external cover file for projectID.
func (s *Service) DeleteCover(projectID string) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("workspace store is not initialized")
	}
	return s.store.DeleteProjectCover(projectID)
}
