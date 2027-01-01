package archive

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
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
	if err := writeFullPreamble(w, now); err != nil {
		return err
	}
	if err := writeIndentedField(w, "settings", rawSettings, true); err != nil {
		return err
	}
	if err := writeFullProjects(w, stream, now); err != nil {
		return err
	}
	if err := writeActiveProjectField(w, stream.ActiveProjectID); err != nil {
		return err
	}
	return writeFullTailSections(w, stream, rawCorpus)
}

func writeFullPreamble(w io.Writer, now int64) error {
	if _, err := io.WriteString(w, "{\n  \"formatVersion\": "+strconv.Itoa(PayloadVersion)+",\n"); err != nil {
		return err
	}
	_, err := io.WriteString(w, "  \"createdAt\": "+strconv.FormatInt(now, 10)+",\n")
	return err
}

func writeFullProjects(w io.Writer, stream FullBackupStream, now int64) error {
	return writeStreamArray(w, "projects", stream.ProjectCount, func(index int) (any, error) {
		if stream.ProjectAt == nil {
			return nil, fmt.Errorf("全量备份缺少书项目读取器")
		}
		entry, err := stream.ProjectAt(index)
		if err != nil {
			return nil, err
		}
		return buildProjectBackup(entry, now), nil
	}, true)
}

func writeActiveProjectField(w io.Writer, activeProjectID string) error {
	rawActive, err := json.Marshal(activeProjectID)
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
	return nil
}

func writeFullTailSections(w io.Writer, stream FullBackupStream, rawCorpus []byte) error {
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
	_, err := io.WriteString(w, "}\n")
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
		return writeEmptyStreamArray(w, trailingComma)
	}
	if _, err := io.WriteString(w, "[\n"); err != nil {
		return err
	}
	for index := range count {
		item, err := at(index)
		if err != nil {
			return err
		}
		if err := writeStreamArrayItem(w, item, index, count); err != nil {
			return err
		}
	}
	return writeStreamArrayClose(w, trailingComma)
}

func writeEmptyStreamArray(w io.Writer, trailingComma bool) error {
	if trailingComma {
		_, err := io.WriteString(w, "[],\n")
		return err
	}
	_, err := io.WriteString(w, "[]\n")
	return err
}

func writeStreamArrayItem(w io.Writer, item any, index, count int) error {
	raw, err := json.MarshalIndent(item, "", "  ")
	if err != nil {
		return err
	}
	if err := writeIndentedLines(w, raw, "    "); err != nil {
		return err
	}
	if index < count-1 {
		_, err = io.WriteString(w, ",\n")
		return err
	}
	_, err = io.WriteString(w, "\n")
	return err
}

func writeStreamArrayClose(w io.Writer, trailingComma bool) error {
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
