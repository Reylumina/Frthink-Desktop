// Package archive reads and writes Frthink backups as readable JSON, the same
// document the Android client writes. There is one archive form only.
//
// The snapshot keys follow the Android v0.8.405 backup shape, so a desktop
// export opens on Android. The importer also accepts the desktop-local keys
// written by older builds.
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
	"frthink/internal/core/roleplay"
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
	// ProjectsFormat is the .frthink format identifier for project backups (retained for compatibility with Android v0.8.236–v0.8.405).
	ProjectsFormat = "writing-projects-backup"
	// FullFormat is the .frthink format identifier for full backups.
	FullFormat = "frthink-full-backup"
)

// Envelope is the outer JSON of a .frthink file (FrthinkArchiveEnvelope in Android v0.8.405).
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
	RoleplayArchive  json.RawMessage         `json:"roleplayArchive,omitempty"`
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
	RoleplayArchive json.RawMessage
}

// archivedTranslation keeps both the desktop segment/payload keys and the
// Android index/text aliases. The desktop cache stores one shape; the archive
// carries both so the desktop and Android clients can read a desktop export.
func buildProjectPayload(item ExportProject, now int64) Payload {
	return Payload{
		FormatVersion: PayloadVersion,
		CreatedAt:     now,
		Projects:      []ProjectBackup{buildProjectBackup(item, now)},
	}
}

// ExportProjectJSON writes one book as an Android-compatible gzip+base64 JSON
// backup document.
func ExportProjectJSON(project models.Project, payload models.ProjectPayload, universe []models.UniverseEntry, source string, translations []models.TranslationSegment, narrativeWorkspace, storyGraph json.RawMessage) ([]byte, error) {
	return ExportProjectWithRoleplayJSON(project, payload, universe, source, translations, narrativeWorkspace, storyGraph, nil)
}

// ExportProjectWithRoleplayJSON writes one book as an Android-compatible
// gzip+base64 JSON backup document, preserving raw roleplayArchive JSON.
func ExportProjectWithRoleplayJSON(project models.Project, payload models.ProjectPayload, universe []models.UniverseEntry, source string, translations []models.TranslationSegment, narrativeWorkspace, storyGraph, roleplayArchive json.RawMessage) ([]byte, error) {
	now := models.Now().UnixMilli()
	roleplayArchive, err := roleplayArchiveForExport(roleplayArchive)
	if err != nil {
		return nil, err
	}
	inner := buildProjectPayload(ExportProject{
		Project: project, Payload: payload, Universe: universe,
		Source: source, Translations: translations, Narrative: narrativeWorkspace,
		StoryGraph: storyGraph, RoleplayArchive: roleplayArchive,
	}, now)
	var out bytes.Buffer
	if err := writeCompressedJSON(&out, ProjectFormat, now, func(w io.Writer) error {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(inner)
	}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func roleplayArchiveForExport(raw json.RawMessage) (json.RawMessage, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return raw, nil
	}
	var probe struct {
		Sessions      json.RawMessage `json:"sessions"`
		World         json.RawMessage `json:"world"`
		FormatVersion json.RawMessage `json:"formatVersion"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, err
	}
	if len(probe.Sessions) == 0 && len(probe.World) == 0 && len(probe.FormatVersion) == 0 {
		return raw, nil
	}
	arch, err := roleplay.DecodeArchive(raw)
	if err != nil {
		return nil, err
	}
	return roleplay.EncodeArchiveAndroidV1(arch)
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
	resolved, temporary, err := resolveArchiveFile(path)
	if err != nil {
		return nil, err
	}
	if temporary {
		defer func() { _ = os.Remove(resolved) }()
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		return nil, err
	}
	return parseProjectPlain(data)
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
	return parseProjectPlain(plain)
}

func parseProjectPlain(plain []byte) ([]Backup, error) {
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
		if err := validateSnapshotSchemaVersion(item.Snapshot.SchemaVersion); err != nil {
			return nil, err
		}
		backups = append(backups, importProject(item))
	}
	if len(backups) == 0 {
		return nil, fmt.Errorf("存档里没有书项目")
	}
	remapProjectRelations(payload.Projects, backups)
	return backups, nil
}

func unwrapEnvelope(data []byte) ([]byte, error) {
	var env Envelope
	if err := json.Unmarshal(data, &env); err != nil ||
		(env.Format == "" && env.Version == 0 && env.Compression == "" && env.Payload == "") {
		return data, nil
	}
	if err := validateEnvelope(env); err != nil {
		return nil, err
	}
	compressed := base64.NewDecoder(base64.StdEncoding, strings.NewReader(env.Payload))
	reader, err := gzip.NewReader(compressed)
	if err != nil {
		return nil, envelopeReadError(err)
	}
	defer func() { _ = reader.Close() }()
	plain, err := io.ReadAll(io.LimitReader(reader, MaxBytes+1))
	if err != nil {
		return nil, envelopeReadError(err)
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
