package workspace

import (
	"frthink/internal/core/models"
)

// SharedSourcesMeta is the persisted metadata index for shared reference documents.
type SharedSourcesMeta struct {
	Documents    []models.LocalSourceDocument
	ContentRunes map[string]int
	Previews     map[string]string
}

// LoadSharedSourcesMeta reads the shared source library metadata without loading
// document body files into memory.
func (s *Service) LoadSharedSourcesMeta() (SharedSourcesMeta, error) {
	meta, err := s.store.LoadSharedSourcesMeta()
	if err != nil {
		return SharedSourcesMeta{}, err
	}
	return SharedSourcesMeta{
		Documents:    meta.Documents,
		ContentRunes: meta.ContentRunes,
		Previews:     meta.Previews,
	}, nil
}

// LoadSharedSourceContent reads the full text body of a shared source document.
func (s *Service) LoadSharedSourceContent(id string) (string, error) {
	return s.store.LoadSharedSourceContent(id)
}

// SaveSharedSources persists the shared source document library.
func (s *Service) SaveSharedSources(documents []models.LocalSourceDocument) error {
	return s.store.SaveSharedSources(documents)
}
