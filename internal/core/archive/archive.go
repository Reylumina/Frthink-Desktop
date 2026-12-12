// Package archive reads and writes Frthink backups. The desktop writes the
// readable JSON document by default and can also write the gzip+base64
// envelope the iOS and Android clients exchange. The importer accepts both
// forms, so a file from either client opens here.
//
// The snapshot keys follow the Android backup shape that iOS already reads,
// so a desktop export opens on both clients. The importer also accepts the
// iOS-native keys written by older builds.
package archive

import (
	"encoding/json"
	"fmt"
	"os"

	"frthink/internal/core/models"
)

const (
	// MaxBytes is the same 300 MiB ceiling as the original clients.
	MaxBytes       = 314_572_800
	PayloadVersion = 1
)

// ProjectBackup is one book inside a backup payload.
type ProjectBackup struct {
	FormatVersion    int                     `json:"formatVersion"`
	CreatedAt        int64                   `json:"createdAt"`
	ProjectID        string                  `json:"projectId"`
	Title            string                  `json:"title"`
	Synopsis         string                  `json:"synopsis"`
	Snapshot         snapshot                `json:"snapshot"`
	SourceText       string                  `json:"sourceText"`
	Translations     []archivedTranslation   `json:"translations"`
	Narrative        json.RawMessage         `json:"narrativeWorkspace,omitempty"`
	StoryGraph       json.RawMessage         `json:"storyGraph,omitempty"`
	UniverseEntries  []archivedUniverseEntry `json:"universeEntries"`
	CoverImageBase64 string                  `json:"coverImageBase64"`
	BranchRootID     string                  `json:"branchRootId"`
	BranchOrder      int                     `json:"branchOrder"`
	TrashedAt        int64                   `json:"trashedAt"`
}

// Payload is the decoded inner document.
type Payload struct {
	FormatVersion int             `json:"formatVersion"`
	CreatedAt     int64           `json:"createdAt"`
	Projects      []ProjectBackup `json:"projects"`
}

// Backup is one imported book ready to save.
type Backup struct {
	Project         models.Project
	Payload         models.ProjectPayload
	UniverseEntries []models.UniverseEntry
	SourceText      string
	Translations    []models.TranslationSegment
	Narrative       json.RawMessage
	StoryGraph      json.RawMessage
}

// archivedTranslation keeps both the iOS keys and the Android index/text
// aliases. The desktop cache stores one shape; the archive carries both so
// either client can read a desktop export.

func buildProjectPayload(item ExportProject, now int64) Payload {
	return Payload{
		FormatVersion: PayloadVersion,
		CreatedAt:     now,
		Projects:      []ProjectBackup{buildProjectBackup(item, now)},
	}
}

// ExportProjectJSON writes one book as a readable JSON document.
func ExportProjectJSON(project models.Project, payload models.ProjectPayload, universe []models.UniverseEntry, source string, translations []models.TranslationSegment, narrativeWorkspace, storyGraph json.RawMessage) ([]byte, error) {
	now := models.Now().UnixMilli()
	inner := buildProjectPayload(ExportProject{
		Project: project, Payload: payload, Universe: universe,
		Source: source, Translations: translations, Narrative: narrativeWorkspace, StoryGraph: storyGraph,
	}, now)
	return json.MarshalIndent(inner, "", "  ")
}

// ExportProjectEnvelope writes one book in the gzip+base64 envelope the iOS
// and Android clients exchange.
func ExportProjectEnvelope(project models.Project, payload models.ProjectPayload, universe []models.UniverseEntry, source string, translations []models.TranslationSegment, narrativeWorkspace, storyGraph json.RawMessage) ([]byte, error) {
	now := models.Now().UnixMilli()
	inner := buildProjectPayload(ExportProject{
		Project: project, Payload: payload, Universe: universe,
		Source: source, Translations: translations, Narrative: narrativeWorkspace, StoryGraph: storyGraph,
	}, now)
	return encodeEnvelope(ProjectFormat, inner)
}

// ReadFile parses and validates a JSON backup file.
func ReadFile(path string) ([]Backup, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > MaxBytes {
		return nil, fmt.Errorf("存档超过 300 MiB，拒绝读取")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Parse decodes a JSON backup and maps each project into the desktop data
// model. The project id is regenerated so importing a backup twice does not
// overwrite the first copy.
func Parse(data []byte) ([]Backup, error) {
	if len(data) > MaxBytes {
		return nil, fmt.Errorf("存档超过 300 MiB，拒绝读取")
	}
	plain, envelope, err := decodeArchive(data)
	if err != nil {
		return nil, err
	}
	if envelope != nil && isFullBackupFormat(envelope.Format) {
		return nil, fmt.Errorf("这是全量备份，请使用「导入全量存档」")
	}
	var probe struct {
		Settings json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(plain, &probe); err == nil && len(probe.Settings) > 0 && string(probe.Settings) != "null" {
		return nil, fmt.Errorf("这是全量备份，请使用「导入全量存档」")
	}
	var payload Payload
	if err := json.Unmarshal(plain, &payload); err != nil {
		return nil, fmt.Errorf("存档内容无法解析：%w", err)
	}
	if payload.FormatVersion > PayloadVersion {
		return nil, fmt.Errorf("存档内容版本过新：%d", payload.FormatVersion)
	}
	backups := make([]Backup, 0, len(payload.Projects))
	for _, item := range payload.Projects {
		backups = append(backups, importProject(item))
	}
	if len(backups) == 0 {
		return nil, fmt.Errorf("存档里没有书项目")
	}
	return backups, nil
}

// snapshotFrom maps the desktop payload into the Android snapshot shape.
