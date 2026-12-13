// Package archive reads and writes Frthink backups as readable JSON, the same
// document the phone clients write. There is one archive form only.
//
// The snapshot keys follow the Android backup shape that iOS already reads,
// so a desktop export opens on both clients. The importer also accepts the
// iOS-native keys written by older builds.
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

const (
	// MaxBytes is the same 300 MiB ceiling as the original clients.
	MaxBytes = 314_572_800
	// PayloadVersion is the payload envelope version this build reads and writes.
	PayloadVersion = 1
	// EnvelopeVersion is the outer .frthink envelope version.
	EnvelopeVersion = 1
	// CompressionName is the compression scheme used in .frthink envelopes.
	CompressionName = "gzip+base64"
	// ProjectFormat is the .frthink format identifier for workspace backups.
	ProjectFormat = "writing-workspace-backup"
	// ProjectsFormat is the .frthink format identifier for project backups in Android v0.8.236.
	ProjectsFormat = "writing-projects-backup"
	// FullFormat is the .frthink format identifier for full backups.
	FullFormat = "frthink-full-backup"
)

// Envelope is the outer JSON of a .frthink file (FrthinkArchiveEnvelope in Android v0.8.236).
type Envelope struct {
	Format      string `json:"format"`
	Version     int    `json:"version"`
	Compression string `json:"compression"`
	CreatedAt   int64  `json:"createdAt"`
	Payload     string `json:"payload"`
}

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

// Parse decodes a JSON or .frthink envelope backup and maps each project into
// the desktop data model. The project id is regenerated so importing a backup
// twice does not overwrite the first copy.
func Parse(data []byte) ([]Backup, error) {
	if len(data) > MaxBytes {
		return nil, fmt.Errorf("存档超过 300 MiB，拒绝读取")
	}
	plain, err := unwrapEnvelope(data)
	if err != nil {
		return nil, err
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
	if err := validateFormatVersion(payload.FormatVersion); err != nil {
		return nil, err
	}
	backups := make([]Backup, 0, len(payload.Projects))
	for _, item := range payload.Projects {
		backups = append(backups, importProject(item))
	}
	if len(backups) == 0 {
		return nil, fmt.Errorf("存档里没有书项目")
	}
	remapProjectRelations(payload.Projects, backups)
	return backups, nil
}

func unwrapEnvelope(data []byte) ([]byte, error) {
	var probe struct {
		Format      string `json:"format"`
		Compression string `json:"compression"`
		Payload     string `json:"payload"`
	}
	if err := json.Unmarshal(data, &probe); err != nil || (probe.Format == "" && probe.Compression == "" && probe.Payload == "") {
		return data, nil
	}
	var env Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("存档信封无法解析：%w", err)
	}
	if env.Version != EnvelopeVersion {
		return nil, fmt.Errorf("不支持的存档版本：%d", env.Version)
	}
	if env.Compression != CompressionName {
		return nil, fmt.Errorf("不支持的压缩方式：%s", env.Compression)
	}
	if env.Format != ProjectFormat && env.Format != ProjectsFormat && env.Format != FullFormat && !strings.HasSuffix(env.Format, "-backup") {
		return nil, fmt.Errorf("不支持的存档类型：%s", env.Format)
	}
	compressed, err := base64.StdEncoding.DecodeString(env.Payload)
	if err != nil {
		return nil, fmt.Errorf("存档载荷不是有效的 base64：%w", err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("存档载荷不是有效的 gzip：%w", err)
	}
	defer func() { _ = reader.Close() }()
	plain, err := io.ReadAll(io.LimitReader(reader, MaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("存档载荷解压失败：%w", err)
	}
	if len(plain) > MaxBytes {
		return nil, fmt.Errorf("存档超过 300 MiB，拒绝读取")
	}
	return plain, nil
}

func validateFormatVersion(version int) error {
	if version < 0 {
		return fmt.Errorf("存档内容版本无效：%d", version)
	}
	if version > PayloadVersion {
		return fmt.Errorf("存档内容版本过新：%d", version)
	}
	return nil
}

func remapProjectRelations(items []ProjectBackup, backups []Backup) map[string]string {
	idMap := make(map[string]string, len(items))
	for i, item := range items {
		if i < len(backups) && item.ProjectID != "" {
			idMap[item.ProjectID] = backups[i].Project.ID
		}
	}
	for i, item := range items {
		if i >= len(backups) || item.BranchRootID == "" {
			continue
		}
		if mapped, ok := idMap[item.BranchRootID]; ok {
			backups[i].Project.BranchRootID = mapped
		}
	}
	return idMap
}

// snapshotFrom maps the desktop payload into the Android snapshot shape.
