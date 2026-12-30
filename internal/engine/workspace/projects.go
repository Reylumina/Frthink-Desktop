package workspace

import (
	"fmt"

	"frthink/internal/core/models"
)

// LoadProjects reads all project metadata records from disk.
func (s *Service) LoadProjects() ([]models.Project, error) {
	if s == nil || s.store == nil {
		return nil, fmt.Errorf("workspace store is not initialized")
	}
	return s.store.LoadProjects()
}

// CreateProject initializes a new book project and its empty payload.
func (s *Service) CreateProject(title string) (models.Project, error) {
	if s == nil || s.store == nil {
		return models.Project{}, fmt.Errorf("workspace store is not initialized")
	}
	return s.store.CreateProject(title)
}

// SaveProject persists project metadata.
func (s *Service) SaveProject(project models.Project) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("workspace store is not initialized")
	}
	return s.store.SaveProject(project)
}

// DeleteProject removes the project directory for id.
func (s *Service) DeleteProject(id string) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("workspace store is not initialized")
	}
	return s.store.DeleteProject(id)
}

// RecordDeletionTombstone records a deleted project id so backups do not
// resurrect it during streaming imports.
func (s *Service) RecordDeletionTombstone(projectID string) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("workspace store is not initialized")
	}
	return s.store.RecordDeletionTombstone(projectID)
}

// HasPayload reports whether payload.json exists for projectID.
func (s *Service) HasPayload(projectID string) (bool, error) {
	if s == nil || s.store == nil {
		return false, fmt.Errorf("workspace store is not initialized")
	}
	return s.store.HasPayload(projectID)
}

// LoadPayload reads the persisted payload for projectID.
func (s *Service) LoadPayload(projectID string) (models.ProjectPayload, error) {
	if s == nil || s.store == nil {
		return models.ProjectPayload{}, fmt.Errorf("workspace store is not initialized")
	}
	return s.store.LoadPayload(projectID)
}

// SavePayload writes payload to disk for projectID.
func (s *Service) SavePayload(projectID string, payload models.ProjectPayload) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("workspace store is not initialized")
	}
	return s.store.SavePayload(projectID, payload)
}

// LoadSource reads the translation source text for projectID.
func (s *Service) LoadSource(projectID string) (string, error) {
	if s == nil || s.store == nil {
		return "", fmt.Errorf("workspace store is not initialized")
	}
	return s.store.LoadSource(projectID)
}

// SaveSource writes the translation source text for projectID.
func (s *Service) SaveSource(projectID, source string) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("workspace store is not initialized")
	}
	return s.store.SaveSource(projectID, source)
}

// LoadTranslations reads the translation segments for projectID.
func (s *Service) LoadTranslations(projectID string) ([]models.TranslationSegment, error) {
	if s == nil || s.store == nil {
		return nil, fmt.Errorf("workspace store is not initialized")
	}
	return s.store.LoadTranslations(projectID)
}

// SaveTranslations writes the translation segments for projectID.
func (s *Service) SaveTranslations(projectID string, segments []models.TranslationSegment) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("workspace store is not initialized")
	}
	return s.store.SaveTranslations(projectID, segments)
}

// LoadNarrative reads the serialized narrative JSON for projectID.
func (s *Service) LoadNarrative(projectID string) ([]byte, error) {
	if s == nil || s.store == nil {
		return nil, fmt.Errorf("workspace store is not initialized")
	}
	return s.store.LoadNarrative(projectID)
}

// LoadStoryGraph reads the serialized story graph JSON for projectID.
func (s *Service) LoadStoryGraph(projectID string) ([]byte, error) {
	if s == nil || s.store == nil {
		return nil, fmt.Errorf("workspace store is not initialized")
	}
	return s.store.LoadStoryGraph(projectID)
}
