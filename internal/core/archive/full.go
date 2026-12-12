package archive

import (
	"encoding/json"
	"fmt"
	"os"

	"frthink/internal/core/models"
)

// ExportProject is one book in a full backup. Settings stays raw so the
// archive package does not need to know the desktop settings shape.
type ExportProject struct {
	Project      models.Project
	Payload      models.ProjectPayload
	Universe     []models.UniverseEntry
	Source       string
	Translations []models.TranslationSegment
	Narrative    json.RawMessage
	StoryGraph   json.RawMessage
}

// FullBackup is a decoded full backup. Settings is the raw settings object,
// because iOS, Android and the desktop write different key sets in it.
type FullBackup struct {
	Settings           json.RawMessage
	CorpusLibrary      json.RawMessage
	Projects           []Backup
	ActiveProjectID    string
	DeletionTombstones []models.ProjectDeletionTombstone
	SharedSources      []models.LocalSourceDocument
}

type fullPayload struct {
	FormatVersion      int                               `json:"formatVersion"`
	CreatedAt          int64                             `json:"createdAt"`
	Settings           json.RawMessage                   `json:"settings"`
	Projects           []ProjectBackup                   `json:"projects"`
	ActiveProjectID    string                            `json:"activeProjectId"`
	CorpusLibrary      json.RawMessage                   `json:"corpusLibrary"`
	DeletionTombstones []models.ProjectDeletionTombstone `json:"projectDeletionTombstones,omitempty"`
	SharedSources      []models.LocalSourceDocument      `json:"sharedSources,omitempty"`
}

// ExportFull writes every book and the shared settings as one full backup.
// Tombstones travel with the archive so a restore on another device does not
// resurrect books that were permanently deleted after the archive's books
// were last edited.
func buildFullPayload(settings any, projects []ExportProject, activeProjectID string, corpus any, tombstones []models.ProjectDeletionTombstone, sharedSources []models.LocalSourceDocument) (fullPayload, error) {
	now := models.Now().UnixMilli()
	rawSettings, err := json.Marshal(settings)
	if err != nil {
		return fullPayload{}, err
	}
	rawCorpus, err := json.Marshal(corpus)
	if err != nil {
		return fullPayload{}, err
	}
	backups := make([]ProjectBackup, 0, len(projects))
	for _, item := range projects {
		backups = append(backups, buildProjectBackup(item, now))
	}
	return fullPayload{
		FormatVersion:      PayloadVersion,
		CreatedAt:          now,
		Settings:           rawSettings,
		Projects:           backups,
		ActiveProjectID:    activeProjectID,
		CorpusLibrary:      rawCorpus,
		DeletionTombstones: tombstones,
		SharedSources:      sharedSources,
	}, nil
}

// ExportFullJSON writes every book and the shared settings as one readable
// JSON document.
func ExportFullJSON(settings any, projects []ExportProject, activeProjectID string, corpus any, tombstones []models.ProjectDeletionTombstone, sharedSources []models.LocalSourceDocument) ([]byte, error) {
	inner, err := buildFullPayload(settings, projects, activeProjectID, corpus, tombstones, sharedSources)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(inner, "", "  ")
}

// ExportFullEnvelope writes the full backup in the gzip+base64 envelope the
// iOS and Android clients exchange.
func ExportFullEnvelope(settings any, projects []ExportProject, activeProjectID string, corpus any, tombstones []models.ProjectDeletionTombstone, sharedSources []models.LocalSourceDocument) ([]byte, error) {
	inner, err := buildFullPayload(settings, projects, activeProjectID, corpus, tombstones, sharedSources)
	if err != nil {
		return nil, err
	}
	return encodeEnvelope(FullFormat, inner)
}

// ReadFull parses a full backup from disk. A single-book JSON is rejected;
// use ReadFile for that.
func ReadFull(path string) (FullBackup, error) {
	info, err := os.Stat(path)
	if err != nil {
		return FullBackup{}, err
	}
	if info.Size() > MaxBytes {
		return FullBackup{}, fmt.Errorf("存档超过 300 MiB，拒绝读取")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return FullBackup{}, err
	}
	return ParseFull(data)
}

// ParseFull reads a full backup JSON. Unlike Parse, it keeps the settings
// object and the active project id.
func ParseFull(data []byte) (FullBackup, error) {
	if len(data) > MaxBytes {
		return FullBackup{}, fmt.Errorf("存档超过 300 MiB，拒绝读取")
	}
	plain, envelope, err := decodeArchive(data)
	if err != nil {
		return FullBackup{}, err
	}
	if envelope != nil && !isFullBackupFormat(envelope.Format) {
		return FullBackup{}, fmt.Errorf("这是单本书的存档，请使用「导入书项目存档」")
	}
	var inner fullPayload
	if err := json.Unmarshal(plain, &inner); err != nil {
		return FullBackup{}, fmt.Errorf("存档内容无法解析：%w", err)
	}
	if inner.FormatVersion > PayloadVersion {
		return FullBackup{}, fmt.Errorf("存档内容版本过新：%d", inner.FormatVersion)
	}
	if len(inner.Settings) == 0 || string(inner.Settings) == "null" {
		return FullBackup{}, fmt.Errorf("这不是全量备份：单本书的存档请用「导入书项目」")
	}
	tombstones := make([]models.ProjectDeletionTombstone, 0, len(inner.DeletionTombstones))
	tombstoned := make(map[string]bool, len(inner.DeletionTombstones))
	for _, item := range inner.DeletionTombstones {
		if item.ProjectID == "" || item.MarkedAt <= 0 {
			continue
		}
		tombstones = append(tombstones, item)
		tombstoned[item.ProjectID] = true
	}
	projects := make([]Backup, 0, len(inner.Projects))
	for _, item := range inner.Projects {
		// A tombstone in the same archive wins over the book it names: the
		// deleting device wrote both, and the archive should not undo a delete.
		if tombstoned[item.ProjectID] {
			continue
		}
		projects = append(projects, importProject(item))
	}
	return FullBackup{
		Settings:           inner.Settings,
		CorpusLibrary:      inner.CorpusLibrary,
		Projects:           projects,
		ActiveProjectID:    inner.ActiveProjectID,
		DeletionTombstones: tombstones,
		SharedSources:      append([]models.LocalSourceDocument(nil), inner.SharedSources...),
	}, nil
}

func buildProjectBackup(item ExportProject, now int64) ProjectBackup {
	project := item.Project
	payload := item.Payload
	backup := ProjectBackup{
		FormatVersion:    PayloadVersion,
		CreatedAt:        now,
		ProjectID:        project.ID,
		Title:            project.Title,
		Synopsis:         project.Synopsis,
		Snapshot:         snapshotFrom(project, payload),
		SourceText:       item.Source,
		Translations:     make([]archivedTranslation, 0, len(item.Translations)),
		Narrative:        item.Narrative,
		StoryGraph:       item.StoryGraph,
		UniverseEntries:  archiveUniverse(item.Universe, payload.EnabledUniverseEntryIDs),
		CoverImageBase64: "",
		BranchRootID:     project.BranchRootID,
		BranchOrder:      project.BranchOrder,
		TrashedAt:        0,
	}
	if len(backup.Snapshot.EnabledUniverseEntryIDs) > 0 {
		included := make(map[string]bool, len(backup.UniverseEntries))
		for _, entry := range backup.UniverseEntries {
			included[entry.ID] = true
		}
		filtered := make([]string, 0, len(backup.Snapshot.EnabledUniverseEntryIDs))
		for _, id := range backup.Snapshot.EnabledUniverseEntryIDs {
			if included[id] {
				filtered = append(filtered, id)
			}
		}
		backup.Snapshot.EnabledUniverseEntryIDs = filtered
	}
	if project.CoverImagePayload != nil {
		backup.CoverImageBase64 = *project.CoverImagePayload
	}
	if project.TrashedAt != nil {
		backup.TrashedAt = project.TrashedAt.UnixMilli()
	}
	for _, segment := range item.Translations {
		backup.Translations = append(backup.Translations, archiveTranslation(segment))
	}
	return backup
}
