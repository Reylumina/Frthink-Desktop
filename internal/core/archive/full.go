package archive

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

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
}

type fullPayload struct {
	FormatVersion      int                               `json:"formatVersion"`
	CreatedAt          int64                             `json:"createdAt"`
	Settings           json.RawMessage                   `json:"settings"`
	Projects           []ProjectBackup                   `json:"projects"`
	ActiveProjectID    string                            `json:"activeProjectId"`
	CorpusLibrary      json.RawMessage                   `json:"corpusLibrary"`
	DeletionTombstones []models.ProjectDeletionTombstone `json:"projectDeletionTombstones,omitempty"`
}

// ExportFull writes every book and the shared settings as one full backup.
// Tombstones travel with the archive so a restore on another device does not
// resurrect books that were permanently deleted after the archive's books
// were last edited.
func ExportFull(settings any, projects []ExportProject, activeProjectID string, corpus any, tombstones []models.ProjectDeletionTombstone) ([]byte, error) {
	now := models.Now().UnixMilli()
	rawSettings, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	rawCorpus, err := json.Marshal(corpus)
	if err != nil {
		return nil, err
	}
	backups := make([]ProjectBackup, 0, len(projects))
	for _, item := range projects {
		backups = append(backups, buildProjectBackup(item, now))
	}
	inner := fullPayload{
		FormatVersion:      PayloadVersion,
		CreatedAt:          now,
		Settings:           rawSettings,
		Projects:           backups,
		ActiveProjectID:    activeProjectID,
		CorpusLibrary:      rawCorpus,
		DeletionTombstones: tombstones,
	}
	return encodeEnvelope(FullFormat, inner)
}

// ReadFull parses a full backup from disk. A single-book archive is
// rejected; use ReadFile for that.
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

// ParseFull reads a full backup envelope. Unlike Parse, it keeps the settings
// object and the active project id.
func ParseFull(data []byte) (FullBackup, error) {
	plain, envelope, err := openEnvelope(data)
	if err != nil {
		return FullBackup{}, err
	}
	var inner fullPayload
	if err := json.Unmarshal(plain, &inner); err != nil {
		return FullBackup{}, fmt.Errorf("存档内容无法解析：%w", err)
	}
	if inner.FormatVersion > PayloadVersion {
		return FullBackup{}, fmt.Errorf("存档内容版本过新：%d", inner.FormatVersion)
	}
	// The format decides what the file is, so it is checked before the contents: a
	// single-book archive brought here is a wrong button, not a damaged full backup.
	// Android full backups may also use writing-workspace-backup or *-full-backup,
	// distinguished by the presence of settings.
	if !isFullBackupFormat(envelope.Format) && envelope.Format != ProjectFormat && !strings.HasSuffix(envelope.Format, "-backup") {
		return FullBackup{}, fmt.Errorf("这不是全量备份：单本书的存档请在书架用「导入」打开")
	}
	if len(inner.Settings) == 0 || string(inner.Settings) == "null" {
		if envelope.Format == ProjectFormat {
			return FullBackup{}, fmt.Errorf("这不是全量备份：单本书的存档请在书架用「导入」打开")
		}
		return FullBackup{}, fmt.Errorf("全量备份里没有设置，无法恢复")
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

func encodeEnvelope(format string, inner any) ([]byte, error) {
	plain, err := json.Marshal(inner)
	if err != nil {
		return nil, err
	}
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write(plain); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	now := models.Now().UnixMilli()
	envelope := Envelope{
		Format:      format,
		Version:     EnvelopeVersion,
		Compression: CompressionName,
		CreatedAt:   now,
		Payload:     base64.StdEncoding.EncodeToString(compressed.Bytes()),
	}
	return json.MarshalIndent(envelope, "", "  ")
}

func openEnvelope(data []byte) ([]byte, Envelope, error) {
	var envelope Envelope
	if len(data) > MaxBytes {
		return nil, envelope, fmt.Errorf("存档超过 300 MiB，拒绝读取")
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, envelope, fmt.Errorf("存档信封无法解析：%w", err)
	}
	if envelope.Version != EnvelopeVersion {
		return nil, envelope, fmt.Errorf("不支持的存档版本：%d", envelope.Version)
	}
	if envelope.Compression != CompressionName {
		return nil, envelope, fmt.Errorf("不支持的压缩方式：%s", envelope.Compression)
	}
	if envelope.Format != ProjectFormat && !isFullBackupFormat(envelope.Format) && !strings.HasSuffix(envelope.Format, "-backup") {
		return nil, envelope, fmt.Errorf("不支持的存档类型：%s", envelope.Format)
	}
	compressed, err := base64.StdEncoding.DecodeString(envelope.Payload)
	if err != nil {
		return nil, envelope, fmt.Errorf("存档载荷不是有效的 base64：%w", err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, envelope, fmt.Errorf("存档载荷不是有效的 gzip：%w", err)
	}
	defer func() { _ = reader.Close() }()
	plain, err := io.ReadAll(io.LimitReader(reader, MaxBytes))
	if err != nil {
		return nil, envelope, fmt.Errorf("存档载荷解压失败：%w", err)
	}
	return plain, envelope, nil
}

func isFullBackupFormat(format string) bool {
	return format == FullFormat || strings.HasSuffix(format, "-full-backup")
}
