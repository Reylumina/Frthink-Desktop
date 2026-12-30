package archive

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"

	"frthink/internal/core/models"
)

// ExportProject is one book in a full backup. Settings stays raw so the
// archive package does not need to know the desktop settings shape.
type ExportProject struct {
	Project         models.Project
	Payload         models.ProjectPayload
	Universe        []models.UniverseEntry
	Source          string
	Translations    []models.TranslationSegment
	Narrative       json.RawMessage
	StoryGraph      json.RawMessage
	RoleplayArchive json.RawMessage
}

// FullBackup is a decoded full backup. Settings is the raw settings object,
// because Android backups and desktop local files write different key sets in it.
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

// FullBackupStream describes a full backup whose books and shared sources are
// produced one at a time, so a large library never has to sit in memory at
// once. ProjectAt and SharedSourceAt are called once per array element.
type FullBackupStream struct {
	Settings          any
	Corpus            any
	ActiveProjectID   string
	Tombstones        []models.ProjectDeletionTombstone
	ProjectCount      int
	ProjectAt         func(index int) (ExportProject, error)
	SharedSourceCount int
	SharedSourceAt    func(index int) (models.LocalSourceDocument, error)
}

// WriteFullJSON streams an Android-compatible gzip+base64 full backup JSON
// document to w. Tombstones travel with the archive so a restore on another
// device does not resurrect books that were permanently deleted after the
// archive's books were last edited.
func WriteFullJSON(w io.Writer, stream FullBackupStream) error {
	now := models.Now().UnixMilli()
	return writeCompressedJSON(w, FullFormat, now, func(inner io.Writer) error {
		return writeFullInnerJSON(inner, stream, now)
	})
}

func writeFullInnerJSON(w io.Writer, stream FullBackupStream, now int64) error {
	rawSettings, err := json.Marshal(stream.Settings)
	if err != nil {
		return err
	}
	rawCorpus, err := json.Marshal(stream.Corpus)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(w, "{\n  \"formatVersion\": "+strconv.Itoa(PayloadVersion)+",\n"); err != nil {
		return err
	}
	if _, err := io.WriteString(w, "  \"createdAt\": "+strconv.FormatInt(now, 10)+",\n"); err != nil {
		return err
	}
	if err := writeIndentedField(w, "settings", rawSettings, true); err != nil {
		return err
	}
	if err := writeStreamArray(w, "projects", stream.ProjectCount, func(index int) (any, error) {
		if stream.ProjectAt == nil {
			return nil, fmt.Errorf("全量备份缺少书项目读取器")
		}
		entry, err := stream.ProjectAt(index)
		if err != nil {
			return nil, err
		}
		return buildProjectBackup(entry, now), nil
	}, true); err != nil {
		return err
	}
	rawActive, err := json.Marshal(stream.ActiveProjectID)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(w, "  \"activeProjectId\": "); err != nil {
		return err
	}
	if _, err := w.Write(rawActive); err != nil {
		return err
	}
	if _, err := io.WriteString(w, ",\n"); err != nil {
		return err
	}
	hasTombstones := len(stream.Tombstones) > 0
	hasShared := stream.SharedSourceCount > 0
	if err := writeIndentedField(w, "corpusLibrary", rawCorpus, hasTombstones || hasShared); err != nil {
		return err
	}
	if hasTombstones {
		rawTombstones, err := json.Marshal(stream.Tombstones)
		if err != nil {
			return err
		}
		if err := writeIndentedField(w, "projectDeletionTombstones", rawTombstones, hasShared); err != nil {
			return err
		}
	}
	if hasShared {
		if err := writeStreamArray(w, "sharedSources", stream.SharedSourceCount, func(index int) (any, error) {
			if stream.SharedSourceAt == nil {
				return nil, fmt.Errorf("全量备份缺少共享资料读取器")
			}
			return stream.SharedSourceAt(index)
		}, false); err != nil {
			return err
		}
	}
	_, err = io.WriteString(w, "}\n")
	return err
}

func writeIndentedField(w io.Writer, name string, raw []byte, trailingComma bool) error {
	var indented bytes.Buffer
	if err := json.Indent(&indented, raw, "  ", "  "); err != nil {
		return err
	}
	if _, err := io.WriteString(w, "  "+strconv.Quote(name)+": "); err != nil {
		return err
	}
	if _, err := w.Write(indented.Bytes()); err != nil {
		return err
	}
	if trailingComma {
		_, err := io.WriteString(w, ",\n")
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}

func writeStreamArray(w io.Writer, name string, count int, at func(int) (any, error), trailingComma bool) error {
	if _, err := io.WriteString(w, "  "+strconv.Quote(name)+": "); err != nil {
		return err
	}
	if count == 0 {
		if trailingComma {
			_, err := io.WriteString(w, "[],\n")
			return err
		}
		_, err := io.WriteString(w, "[]\n")
		return err
	}
	if _, err := io.WriteString(w, "[\n"); err != nil {
		return err
	}
	for index := range count {
		item, err := at(index)
		if err != nil {
			return err
		}
		raw, err := json.MarshalIndent(item, "", "  ")
		if err != nil {
			return err
		}
		if err := writeIndentedLines(w, raw, "    "); err != nil {
			return err
		}
		if index < count-1 {
			if _, err := io.WriteString(w, ",\n"); err != nil {
				return err
			}
		} else if _, err := io.WriteString(w, "\n"); err != nil {
			return err
		}
	}
	if trailingComma {
		_, err := io.WriteString(w, "  ],\n")
		return err
	}
	_, err := io.WriteString(w, "  ]\n")
	return err
}

func writeIndentedLines(w io.Writer, raw []byte, prefix string) error {
	for start := 0; start < len(raw); {
		end := bytes.IndexByte(raw[start:], '\n')
		if end < 0 {
			end = len(raw)
		} else {
			end += start
		}
		if _, err := io.WriteString(w, prefix); err != nil {
			return err
		}
		if _, err := w.Write(raw[start:end]); err != nil {
			return err
		}
		if end >= len(raw) {
			return nil
		}
		if _, err := io.WriteString(w, "\n"); err != nil {
			return err
		}
		start = end + 1
	}
	return nil
}

// ExportFullJSON writes every book and the shared settings as one readable
// JSON document. It keeps the in-memory signature for callers with ready
// projects; ExportFullBackup streams from disk through WriteFullJSON.
func ExportFullJSON(settings any, projects []ExportProject, activeProjectID string, corpus any, tombstones []models.ProjectDeletionTombstone, sharedSources []models.LocalSourceDocument) ([]byte, error) {
	var buffer bytes.Buffer
	err := WriteFullJSON(&buffer, FullBackupStream{
		Settings:          settings,
		Corpus:            corpus,
		ActiveProjectID:   activeProjectID,
		Tombstones:        tombstones,
		ProjectCount:      len(projects),
		ProjectAt:         func(index int) (ExportProject, error) { return projects[index], nil },
		SharedSourceCount: len(sharedSources),
		SharedSourceAt:    func(index int) (models.LocalSourceDocument, error) { return sharedSources[index], nil },
	})
	if err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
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
	resolved, temporary, err := resolveArchiveFile(path)
	if err != nil {
		return FullBackup{}, err
	}
	if temporary {
		defer func() { _ = os.Remove(resolved) }()
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		return FullBackup{}, err
	}
	return parseFullPlain(data)
}

// ParseFull reads a full backup JSON or .frthink envelope. Unlike Parse, it
// keeps the settings object and the active project id.
func ParseFull(data []byte) (FullBackup, error) {
	if len(data) > MaxBytes {
		return FullBackup{}, fmt.Errorf("存档超过 300 MiB，拒绝读取")
	}
	plain, err := unwrapEnvelope(data)
	if err != nil {
		return FullBackup{}, err
	}
	return parseFullPlain(plain)
}

func parseFullPlain(plain []byte) (FullBackup, error) {
	var inner fullPayload
	if err := json.Unmarshal(plain, &inner); err != nil {
		return FullBackup{}, fmt.Errorf("存档内容无法解析：%w", err)
	}
	if err := validateFormatVersion(inner.FormatVersion); err != nil {
		return FullBackup{}, err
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
	keptItems := make([]ProjectBackup, 0, len(inner.Projects))
	projects := make([]Backup, 0, len(inner.Projects))
	for _, item := range inner.Projects {
		// A tombstone in the same archive wins over the book it names: the
		// deleting device wrote both, and the archive should not undo a delete.
		if tombstoned[item.ProjectID] {
			continue
		}
		keptItems = append(keptItems, item)
		if err := validateSnapshotSchemaVersion(item.Snapshot.SchemaVersion); err != nil {
			return FullBackup{}, err
		}
		projects = append(projects, importProject(item))
	}
	idMap := remapProjectRelations(keptItems, projects)
	activeProjectID := inner.ActiveProjectID
	if mapped, ok := idMap[activeProjectID]; ok {
		activeProjectID = mapped
	}
	return FullBackup{
		Settings:           inner.Settings,
		CorpusLibrary:      inner.CorpusLibrary,
		Projects:           projects,
		ActiveProjectID:    activeProjectID,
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
		RoleplayArchive:  item.RoleplayArchive,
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
		backup.Snapshot.EnabledUniverseEntryIDs = slices.DeleteFunc(
			slices.Clone(backup.Snapshot.EnabledUniverseEntryIDs),
			func(id string) bool { return !included[id] },
		)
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
