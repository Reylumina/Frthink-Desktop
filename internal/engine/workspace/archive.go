package workspace

import (
	"fmt"

	"frthink/internal/core/archive"
	"frthink/internal/core/backup"
	"frthink/internal/core/models"
)

// BookArchive aliases a decoded single-book archive entry.
type BookArchive = archive.Backup

// ExportBookInput holds the snapshot required to encode an open book as JSON.
type ExportBookInput struct {
	Project      models.Project
	Payload      models.ProjectPayload
	Settings     models.AppSettings
	Source       string
	Translations []models.TranslationSegment
}

// ImportArchiveResult reports the read and write outcomes of ImportArchive.
type ImportArchiveResult struct {
	Backups        []BookArchive
	SharedUniverse []models.UniverseEntry
	Imported       int
	ReadErr        error
	WriteErr       error
}

// ExportBook encodes an open book snapshot into archive JSON, loading any
// paged body, external cover, narrative, and story graph data from disk.
func (s *Service) ExportBook(in ExportBookInput) ([]byte, error) {
	if s == nil || s.store == nil {
		return nil, fmt.Errorf("workspace store is not initialized")
	}
	st := s.store
	project := in.Project
	payload := in.Payload
	if err := backup.EnsurePayloadBody(st, &payload, project.ID); err != nil {
		return nil, fmt.Errorf("读取正文分页失败：%w", err)
	}
	if err := backup.EnsurePayloadChat(st, &payload, project.ID); err != nil {
		return nil, fmt.Errorf("读取聊天记录分片失败：%w", err)
	}
	if project.CoverImagePayload == nil && project.CoverImageExternal {
		cover, err := st.LoadProjectCover(project.ID)
		if err != nil {
			return nil, fmt.Errorf("读取封面失败：%w", err)
		}
		if cover != "" {
			project.CoverImagePayload = &cover
		}
	}
	narrativeData, err := st.LoadNarrative(project.ID)
	if err != nil {
		return nil, fmt.Errorf("读取剧情线失败：%w", err)
	}
	graphData, err := st.LoadStoryGraph(project.ID)
	if err != nil {
		return nil, fmt.Errorf("读取剧情线失败：%w", err)
	}
	roleplayRaw, err := st.LoadRoleplayArchiveRaw(project.ID)
	if err != nil {
		return nil, fmt.Errorf("读取演绎存档失败：%w", err)
	}
	data, err := archive.ExportProjectWithRoleplayJSON(
		project,
		payload,
		in.Settings.EnabledUniverseEntries(payload.EnabledUniverseEntryIDs),
		in.Source,
		in.Translations,
		narrativeData,
		graphData,
		roleplayRaw,
	)
	if err != nil {
		return nil, fmt.Errorf("导出失败：%w", err)
	}
	return data, nil
}

// ExportStoredBook reads a closed book from disk and encodes it as archive JSON.
func (s *Service) ExportStoredBook(settings models.AppSettings, project models.Project) ([]byte, error) {
	if s == nil || s.store == nil {
		return nil, fmt.Errorf("workspace store is not initialized")
	}
	item, err := backup.ReadExportProject(s.store, settings, project)
	if err != nil {
		return nil, err
	}
	return archive.ExportProjectWithRoleplayJSON(
		item.Project, item.Payload, item.Universe, item.Source,
		item.Translations, item.Narrative, item.StoryGraph, item.RoleplayArchive,
	)
}

// LoadBodyText reads the persisted plain-text manuscript for projectID.
func (s *Service) LoadBodyText(projectID string) (string, bool, error) {
	if s == nil || s.store == nil {
		return "", false, fmt.Errorf("workspace store is not initialized")
	}
	return s.store.LoadBody(projectID)
}

// ExportAllBooks writes one archive JSON file per project using pathFor.
// It returns the failing book title (if any) alongside the written count and error.
func (s *Service) ExportAllBooks(
	settings models.AppSettings,
	projects []models.Project,
	pathFor func(title string) string,
) (written int, failedTitle string, phase string, err error) {
	if s == nil || s.store == nil {
		return 0, "", "read", fmt.Errorf("workspace store is not initialized")
	}
	for _, project := range projects {
		entry, readErr := backup.ReadExportProject(s.store, settings, project)
		if readErr != nil {
			return written, project.Title, "read", readErr
		}
		data, encodeErr := archive.ExportProjectWithRoleplayJSON(
			entry.Project, entry.Payload, entry.Universe, entry.Source,
			entry.Translations, entry.Narrative, entry.StoryGraph, entry.RoleplayArchive,
		)
		if encodeErr != nil {
			return written, entry.Project.Title, "encode", encodeErr
		}
		if writeErr := s.WriteBytesAtomic(pathFor(entry.Project.Title), data); writeErr != nil {
			return written, entry.Project.Title, "write", writeErr
		}
		written++
	}
	return written, "", "", nil
}

// ImportArchive reads an archive JSON file and persists all contained books.
func (s *Service) ImportArchive(path, ownerID string) ImportArchiveResult {
	backups, readErr := archive.ReadFile(path)
	if readErr != nil {
		return ImportArchiveResult{ReadErr: readErr}
	}
	shared, imported, writeErr := s.ApplyArchives(ownerID, backups)
	return ImportArchiveResult{
		Backups:        backups,
		SharedUniverse: shared,
		Imported:       imported,
		WriteErr:       writeErr,
	}
}

// ApplyArchives persists decoded book archives into the workspace store.
func (s *Service) ApplyArchives(ownerID string, backups []BookArchive) ([]models.UniverseEntry, int, error) {
	if s == nil || s.store == nil {
		return nil, 0, fmt.Errorf("workspace store is not initialized")
	}
	return backup.ImportBooks(s.store, ownerID, backups)
}
