package workspace

import (
	"fmt"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// BodyPageSize is the target UTF-16 length per paged body chunk.
const BodyPageSize = store.BodyPageSize

// BodyMeta aliases the persisted paged-body metadata record.
type BodyMeta = store.BodyMeta

// BodyInline reports whether a body with pageCount pages is stored inline
// inside payload.json rather than as separate page files.
func BodyInline(pageCount int) bool {
	return store.BodyInline(pageCount)
}

// HasBodyPages reports whether projectID has paged body files on disk.
func (s *Service) HasBodyPages(projectID string) bool {
	if s == nil || s.store == nil {
		return false
	}
	return s.store.HasBodyPages(projectID)
}

// LoadBodyMeta reads paged body metadata for projectID, returning nil if absent.
func (s *Service) LoadBodyMeta(projectID string) (*BodyMeta, error) {
	if s == nil || s.store == nil {
		return nil, fmt.Errorf("workspace store is not initialized")
	}
	return s.store.LoadBodyMeta(projectID)
}

// LoadBodyPage reads a single body page by 0-based index.
func (s *Service) LoadBodyPage(projectID string, index int) (string, bool, error) {
	if s == nil || s.store == nil {
		return "", false, fmt.Errorf("workspace store is not initialized")
	}
	return s.store.LoadBodyPage(projectID, index)
}

// LoadBodyRange reads and concatenates body pages in [start, end).
func (s *Service) LoadBodyRange(projectID string, start, end int) (string, error) {
	if s == nil || s.store == nil {
		return "", fmt.Errorf("workspace store is not initialized")
	}
	return s.store.LoadBodyRange(projectID, start, end)
}

// LoadBody reads the full persisted manuscript text for projectID.
func (s *Service) LoadBody(projectID string) (string, bool, error) {
	if s == nil || s.store == nil {
		return "", false, fmt.Errorf("workspace store is not initialized")
	}
	return s.store.LoadBody(projectID)
}

// SaveBodyWindow persists the edited body window and updates paged metadata.
func (s *Service) SaveBodyWindow(
	projectID, text string,
	startPage, windowStart, prefixCharacterCount int,
	chapters []models.Chapter,
) (*BodyMeta, error) {
	if s == nil || s.store == nil {
		return nil, fmt.Errorf("workspace store is not initialized")
	}
	return s.store.SaveBodyWindow(projectID, text, startPage, windowStart, prefixCharacterCount, chapters)
}

// LoadDraftJournal reads the incremental draft recovery journal for projectID.
func (s *Service) LoadDraftJournal(projectID string) (models.IncrementalDraftJournal, error) {
	if s == nil || s.store == nil {
		return models.IncrementalDraftJournal{}, fmt.Errorf("workspace store is not initialized")
	}
	return s.store.LoadDraftJournal(projectID)
}

// SaveDraftJournal writes an incremental draft recovery journal snapshot.
func (s *Service) SaveDraftJournal(journal models.IncrementalDraftJournal) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("workspace store is not initialized")
	}
	return s.store.SaveDraftJournal(journal)
}

// ClearDraftJournal removes the incremental draft recovery journal for projectID.
func (s *Service) ClearDraftJournal(projectID string) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("workspace store is not initialized")
	}
	return s.store.ClearDraftJournal(projectID)
}
