package workspace

import (
	"fmt"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// SharedSourcesMeta aliases the persisted metadata index for shared reference documents.
type SharedSourcesMeta = store.SharedSourcesMeta

// LoadSharedSourcesMeta reads the shared source library metadata without loading
// document body files into memory.
func (s *Service) LoadSharedSourcesMeta() (SharedSourcesMeta, error) {
	if s == nil || s.store == nil {
		return SharedSourcesMeta{}, fmt.Errorf("workspace store is not initialized")
	}
	return s.store.LoadSharedSourcesMeta()
}

// LoadSharedSourceContent reads the full text body of a shared source document.
func (s *Service) LoadSharedSourceContent(id string) (string, error) {
	if s == nil || s.store == nil {
		return "", fmt.Errorf("workspace store is not initialized")
	}
	return s.store.LoadSharedSourceContent(id)
}

// SaveSharedSources persists the shared source document library.
func (s *Service) SaveSharedSources(documents []models.LocalSourceDocument) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("workspace store is not initialized")
	}
	return s.store.SaveSharedSources(documents)
}
