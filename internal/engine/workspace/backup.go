package workspace

import (
	"fmt"

	"frthink/internal/core/archive"
	"frthink/internal/core/backup"
	"frthink/internal/core/models"
)

// FullBackupPlan aliases a streaming full-backup import plan.
type FullBackupPlan = archive.FullBackupPlan

// FullBackupSource aliases the snapshot required to write a full backup file.
type FullBackupSource = backup.Source

// LocalBackupState aliases the local workspace state checked during streaming import.
type LocalBackupState = backup.LocalState

// ImportJob aliases a prepared streaming full-backup import job.
type ImportJob = backup.ImportJob

// LoadDeletionTombstones reads persisted project deletion tombstones.
func (s *Service) LoadDeletionTombstones() ([]models.ProjectDeletionTombstone, error) {
	if s == nil || s.store == nil {
		return nil, fmt.Errorf("workspace store is not initialized")
	}
	return s.store.LoadDeletionTombstones()
}

// SettingsObject returns the full-backup settings snapshot map for settings.
func (s *Service) SettingsObject(settings models.AppSettings) map[string]any {
	return backup.SettingsObject(settings)
}

// WriteFullBackup streams source and all workspace books to path.
func (s *Service) WriteFullBackup(path string, source FullBackupSource) (int, error) {
	if s == nil || s.store == nil {
		return 0, fmt.Errorf("workspace store is not initialized")
	}
	return backup.WriteFile(path, s.store, source)
}

// PlanFullImport opens and indexes a full backup JSON file for streaming import.
func (s *Service) PlanFullImport(path string) (*FullBackupPlan, error) {
	return archive.PlanFullImport(path)
}

// PrepareStreamingImport validates plan against local state and builds an ImportJob.
func (s *Service) PrepareStreamingImport(
	plan *FullBackupPlan,
	existingTombstones []models.ProjectDeletionTombstone,
	local LocalBackupState,
) (*ImportJob, error) {
	return backup.PrepareImport(plan, existingTombstones, local)
}

// ExecuteStreamingImport applies a prepared streaming import job to the store.
func (s *Service) ExecuteStreamingImport(
	plan *FullBackupPlan,
	job *ImportJob,
) ([]models.UniverseEntry, int, error) {
	if s == nil || s.store == nil {
		return nil, 0, fmt.Errorf("workspace store is not initialized")
	}
	return backup.ExecuteImport(s.store, plan, job)
}
