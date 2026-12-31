package workspace

import (
	"encoding/json"
	"slices"

	"frthink/internal/core/archive"
	"frthink/internal/core/backup"
	"frthink/internal/core/models"
)

// FullBackupPlan is the indexed full-backup file opened for streaming restore.
type FullBackupPlan struct {
	Settings      json.RawMessage
	CorpusLibrary json.RawMessage
	projectIDs    []string
	core          *archive.FullBackupPlan
}

// ProjectIDs returns the generated ids of the books this plan will import.
func (p *FullBackupPlan) ProjectIDs() []string {
	return slices.Clone(p.projectIDs)
}

// Close releases the temporary file backing an envelope archive.
func (p *FullBackupPlan) Close() error {
	return p.core.Close()
}

// FullBackupSource is the snapshot required to write a full backup file.
type FullBackupSource struct {
	Projects      []models.Project
	Settings      models.AppSettings
	ActiveID      string
	SettingsValue any
	CorpusValue   any
	Tombstones    []models.ProjectDeletionTombstone
	SharedSources []models.LocalSourceDocument
}

// LocalBackupState is the local workspace state checked during streaming import.
type LocalBackupState struct {
	OwnerID          string
	SharedSourcesErr string
	SharedSources    []models.LocalSourceDocument
	SharedRunes      map[string]int
	SharedPreviews   map[string]string
	Projects         []models.Project
}

// ImportJob is a prepared streaming full-backup import job.
type ImportJob struct {
	DeleteProjects  []models.Project
	DeletedIDs      []string
	HasShared       bool
	SharedCandidate []models.LocalSourceDocument
	SharedRunes     map[string]int
	SharedPreviews  map[string]string
	core            *backup.ImportJob
}

// LoadDeletionTombstones reads persisted project deletion tombstones.
func (s *Service) LoadDeletionTombstones() ([]models.ProjectDeletionTombstone, error) {
	return s.store.LoadDeletionTombstones()
}

// SettingsObject returns the typed full-backup settings snapshot for settings.
func (s *Service) SettingsObject(settings models.AppSettings) archive.PortableSettings {
	return archive.EncodePortableSettings(settings)
}

// WriteFullBackup streams source and all workspace books to path.
func (s *Service) WriteFullBackup(path string, source FullBackupSource) (int, error) {
	return backup.WriteFile(path, s.store, backup.Source{
		Projects:      source.Projects,
		Settings:      source.Settings,
		ActiveID:      source.ActiveID,
		SettingsValue: source.SettingsValue,
		CorpusValue:   source.CorpusValue,
		Tombstones:    source.Tombstones,
		SharedSources: source.SharedSources,
	})
}

// PlanFullImport opens and indexes a full backup JSON file for streaming import.
func (s *Service) PlanFullImport(path string) (*FullBackupPlan, error) {
	core, err := archive.PlanFullImport(path)
	if err != nil {
		return nil, err
	}
	return &FullBackupPlan{
		Settings:      core.Header.Settings,
		CorpusLibrary: core.Header.CorpusLibrary,
		projectIDs:    core.ProjectIDs(),
		core:          core,
	}, nil
}

// PrepareStreamingImport validates plan against local state and builds an ImportJob.
func (s *Service) PrepareStreamingImport(
	plan *FullBackupPlan,
	existingTombstones []models.ProjectDeletionTombstone,
	local LocalBackupState,
) (*ImportJob, error) {
	core, err := backup.PrepareImport(plan.core, existingTombstones, backup.LocalState{
		OwnerID:          local.OwnerID,
		SharedSourcesErr: local.SharedSourcesErr,
		SharedSources:    local.SharedSources,
		SharedRunes:      local.SharedRunes,
		SharedPreviews:   local.SharedPreviews,
		Projects:         local.Projects,
	})
	if err != nil {
		return nil, err
	}
	return &ImportJob{
		DeleteProjects:  core.DeleteProjects,
		DeletedIDs:      core.DeletedIDs,
		HasShared:       core.HasShared,
		SharedCandidate: core.SharedCandidate,
		SharedRunes:     core.SharedRunes,
		SharedPreviews:  core.SharedPreviews,
		core:            core,
	}, nil
}

// ExecuteStreamingImport applies a prepared streaming import job to the store.
func (s *Service) ExecuteStreamingImport(
	plan *FullBackupPlan,
	job *ImportJob,
) ([]models.UniverseEntry, int, error) {
	return backup.ExecuteImport(s.store, plan.core, job.core)
}
