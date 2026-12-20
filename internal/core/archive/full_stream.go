package archive

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"

	"frthink/internal/core/models"
)

// FullBackupHeader is the metadata of a full backup without its books.
type FullBackupHeader struct {
	Settings           json.RawMessage
	CorpusLibrary      json.RawMessage
	ActiveProjectID    string
	DeletionTombstones []models.ProjectDeletionTombstone
	SharedSources      []models.LocalSourceDocument
}

type fullProjectProbe struct {
	ProjectID    string `json:"projectId"`
	BranchRootID string `json:"branchRootId"`
}

// FullBackupPlan holds the lightweight index of a full backup file. EachProject
// reopens the file and decodes one book at a time, so importing a large library
// keeps only the current book in memory instead of the whole archive.
type FullBackupPlan struct {
	Header   FullBackupHeader
	path     string
	newIDs   []string
	probes   []fullProjectProbe
	idMap    map[string]string
	envelope *FullBackup
}

// PlanFullImport validates the archive header and indexes its books without
// materializing any manuscript. Envelope archives fall back to the in-memory
// parser because their payload has to be decompressed as one unit.
func PlanFullImport(path string) (*FullBackupPlan, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > MaxBytes {
		return nil, fmt.Errorf("存档超过 300 MiB，拒绝读取")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	reader := bufio.NewReaderSize(file, 64<<10)
	decoder := json.NewDecoder(reader)
	first, err := decoder.Token()
	if err != nil {
		return nil, fmt.Errorf("存档内容无法解析：%w", err)
	}
	delim, ok := first.(json.Delim)
	if !ok || delim != '{' {
		return nil, fmt.Errorf("存档内容无法解析：不是 JSON 对象")
	}
	firstKey, err := decoder.Token()
	if err != nil {
		return nil, fmt.Errorf("存档内容无法解析：%w", err)
	}
	key, ok := firstKey.(string)
	if !ok {
		return nil, fmt.Errorf("存档内容无法解析：缺少字段名")
	}
	if key == "format" || key == "compression" || key == "payload" {
		_ = file.Close()
		full, err := ReadFull(path)
		if err != nil {
			return nil, err
		}
		return planFromEnvelope(full), nil
	}

	var header FullBackupHeader
	var formatVersion int
	var probes []fullProjectProbe
	handleField := func(name string) error {
		switch name {
		case "formatVersion":
			return decoder.Decode(&formatVersion)
		case "createdAt":
			var createdAt int64
			return decoder.Decode(&createdAt)
		case "settings":
			return decoder.Decode(&header.Settings)
		case "activeProjectId":
			return decoder.Decode(&header.ActiveProjectID)
		case "corpusLibrary":
			return decoder.Decode(&header.CorpusLibrary)
		case "projectDeletionTombstones":
			return decoder.Decode(&header.DeletionTombstones)
		case "sharedSources":
			return decoder.Decode(&header.SharedSources)
		case "projects":
			var err error
			probes, err = scanProjectProbes(decoder)
			return err
		default:
			return skipJSONValue(decoder)
		}
	}
	if err := handleField(key); err != nil {
		return nil, fmt.Errorf("存档内容无法解析：%w", err)
	}
	for decoder.More() {
		next, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("存档内容无法解析：%w", err)
		}
		name, ok := next.(string)
		if !ok {
			return nil, fmt.Errorf("存档内容无法解析：缺少字段名")
		}
		if err := handleField(name); err != nil {
			return nil, fmt.Errorf("存档内容无法解析：%w", err)
		}
	}
	if _, err := decoder.Token(); err != nil {
		return nil, fmt.Errorf("存档内容无法解析：%w", err)
	}
	if err := validateFormatVersion(formatVersion); err != nil {
		return nil, err
	}
	if len(header.Settings) == 0 || string(header.Settings) == "null" {
		return nil, fmt.Errorf("这不是全量备份：单本书的存档请用「导入书项目」")
	}
	tombstones := make([]models.ProjectDeletionTombstone, 0, len(header.DeletionTombstones))
	tombstoned := make(map[string]bool, len(header.DeletionTombstones))
	for _, item := range header.DeletionTombstones {
		if item.ProjectID == "" || item.MarkedAt <= 0 {
			continue
		}
		tombstones = append(tombstones, item)
		tombstoned[item.ProjectID] = true
	}
	header.DeletionTombstones = tombstones
	idMap := make(map[string]string, len(probes))
	newIDs := make([]string, len(probes))
	for index, probe := range probes {
		if probe.ProjectID != "" && tombstoned[probe.ProjectID] {
			continue
		}
		id := models.NewID()
		newIDs[index] = id
		if probe.ProjectID != "" {
			idMap[probe.ProjectID] = id
		}
	}
	if mapped, ok := idMap[header.ActiveProjectID]; ok {
		header.ActiveProjectID = mapped
	}
	return &FullBackupPlan{
		Header: header,
		path:   path,
		newIDs: newIDs,
		probes: probes,
		idMap:  idMap,
	}, nil
}

func planFromEnvelope(full FullBackup) *FullBackupPlan {
	return &FullBackupPlan{
		Header: FullBackupHeader{
			Settings:           full.Settings,
			CorpusLibrary:      full.CorpusLibrary,
			ActiveProjectID:    full.ActiveProjectID,
			DeletionTombstones: full.DeletionTombstones,
			SharedSources:      full.SharedSources,
		},
		envelope: &full,
	}
}

// ProjectIDs returns the generated ids of the books this plan will import, so
// the caller can snapshot every target directory before writing.
func (p *FullBackupPlan) ProjectIDs() []string {
	if p == nil {
		return nil
	}
	if p.envelope != nil {
		ids := make([]string, 0, len(p.envelope.Projects))
		for _, backup := range p.envelope.Projects {
			ids = append(ids, backup.Project.ID)
		}
		return ids
	}
	ids := make([]string, 0, len(p.newIDs))
	for _, id := range p.newIDs {
		if id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// KeptProjects reports how many books the plan will import after tombstones.
func (p *FullBackupPlan) KeptProjects() int {
	if p == nil {
		return 0
	}
	if p.envelope != nil {
		return len(p.envelope.Projects)
	}
	kept := 0
	for _, id := range p.newIDs {
		if id != "" {
			kept++
		}
	}
	return kept
}

// EachProject decodes every kept book in archive order and calls fn before
// releasing it. A decoding or callback error stops the import immediately.
func (p *FullBackupPlan) EachProject(fn func(Backup) error) error {
	if p == nil {
		return fmt.Errorf("全量存档未解析")
	}
	if p.envelope != nil {
		for _, backup := range p.envelope.Projects {
			if err := fn(backup); err != nil {
				return err
			}
		}
		return nil
	}
	file, err := os.Open(p.path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	decoder := json.NewDecoder(bufio.NewReaderSize(file, 64<<10))
	if _, err := decoder.Token(); err != nil {
		return fmt.Errorf("存档内容无法解析：%w", err)
	}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return fmt.Errorf("存档内容无法解析：%w", err)
		}
		name, _ := token.(string)
		if name != "projects" {
			if err := skipJSONValue(decoder); err != nil {
				return fmt.Errorf("存档内容无法解析：%w", err)
			}
			continue
		}
		return p.decodeProjects(decoder, fn)
	}
	return nil
}

func (p *FullBackupPlan) decodeProjects(decoder *json.Decoder, fn func(Backup) error) error {
	token, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("存档内容无法解析：%w", err)
	}
	if delim, ok := token.(json.Delim); !ok || delim != '[' {
		return fmt.Errorf("存档内容无法解析：projects 不是数组")
	}
	index := 0
	for decoder.More() {
		if index >= len(p.newIDs) {
			return fmt.Errorf("存档内容在读取期间发生变化")
		}
		newID := p.newIDs[index]
		if newID == "" {
			if err := skipJSONValue(decoder); err != nil {
				return fmt.Errorf("存档内容无法解析：%w", err)
			}
			index++
			continue
		}
		var item ProjectBackup
		if err := decoder.Decode(&item); err != nil {
			return fmt.Errorf("存档内容无法解析：%w", err)
		}
		backup := importProjectWithID(item, newID)
		if root := p.probes[index].BranchRootID; root != "" {
			if mapped, ok := p.idMap[root]; ok {
				backup.Project.BranchRootID = mapped
			}
		}
		if err := fn(backup); err != nil {
			return err
		}
		index++
	}
	if _, err := decoder.Token(); err != nil {
		return fmt.Errorf("存档内容无法解析：%w", err)
	}
	if index != len(p.newIDs) {
		return fmt.Errorf("存档内容在读取期间发生变化")
	}
	return nil
}

func scanProjectProbes(decoder *json.Decoder) ([]fullProjectProbe, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := token.(json.Delim); !ok || delim != '[' {
		return nil, fmt.Errorf("projects 不是数组")
	}
	probes := make([]fullProjectProbe, 0)
	for decoder.More() {
		var probe fullProjectProbe
		if err := decoder.Decode(&probe); err != nil {
			return nil, err
		}
		probes = append(probes, probe)
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	return probes, nil
}

func skipJSONValue(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	if delim != '{' && delim != '[' {
		return nil
	}
	depth := 1
	for depth > 0 {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		if next, ok := token.(json.Delim); ok {
			if next == '{' || next == '[' {
				depth++
			} else {
				depth--
			}
		}
	}
	return nil
}
