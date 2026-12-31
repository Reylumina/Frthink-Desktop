package workspace

import (
	"fmt"

	"frthink/internal/core/archive"
	"frthink/internal/core/models"
)

// LoadSettings reads persisted application settings from the store.
func (s *Service) LoadSettings() (models.AppSettings, error) {
	if s == nil || s.store == nil {
		return models.NewSettings(), fmt.Errorf("workspace store is not initialized")
	}
	return s.store.LoadSettings()
}

// SaveSettings serializes and persists application settings.
func (s *Service) SaveSettings(settings models.AppSettings) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("workspace store is not initialized")
	}
	return s.store.SaveSettings(settings)
}

// SaveSettingsJSON writes pre-encoded settings JSON atomically.
func (s *Service) SaveSettingsJSON(data []byte) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("workspace store is not initialized")
	}
	return s.store.SaveSettingsJSON(data)
}

// BackupCorpusNode returns the serializable corpus node expected by full backups.
func BackupCorpusNode(settings models.AppSettings) *archive.PortableCorpusNode {
	return archive.BackupCorpusNode(settings)
}

// ApplyBackupSettings overlays keys present in raw onto dst without writing disk.
func ApplyBackupSettings(dst *models.AppSettings, raw []byte) error {
	return archive.ApplyBackupSettings(dst, raw)
}

// MergeUniverseEntries appends shared universe entries without duplicating IDs.
func MergeUniverseEntries(dst *models.AppSettings, entries []models.UniverseEntry) bool {
	return archive.MergeUniverseEntries(dst, entries)
}

// MergeBackupCorpus folds an archived corpus JSON node into dst.
func MergeBackupCorpus(dst *models.AppSettings, raw []byte) (bool, error) {
	return archive.MergeBackupCorpus(dst, raw)
}
