package archive

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"frthink/internal/core/models"
)

// FullBackupHeader is the metadata of a full backup without its books.
type FullBackupHeader struct {
	Settings           json.RawMessage
	CorpusLibrary      json.RawMessage
	ActiveProjectID    string
	DeletionTombstones []models.ProjectDeletionTombstone
	SharedSourceCount  int
}

type fullProjectProbe struct {
	ProjectID    string `json:"projectId"`
	BranchRootID string `json:"branchRootId"`
}

type fullHeaderScan struct {
	header              FullBackupHeader
	formatVersion       int
	probes              []fullProjectProbe
	projectsOffset      int64
	sharedSourcesOffset int64
}

// FullBackupPlan holds the lightweight index of a full backup file. EachProject
// seeks to the projects array and decodes one book at a time, so importing a
// large library keeps only the current book in memory.
type FullBackupPlan struct {
	Header              FullBackupHeader
	path                string
	removePath          bool
	projectsOffset      int64
	sharedSourcesOffset int64
	newIDs              []string
	probes              []fullProjectProbe
	idMap               map[string]string
}

// PlanFullImport validates the archive header and indexes its books without
// materializing any manuscript. Envelope archives are streamed to a temporary
// plain JSON file first; Close removes that file.
func PlanFullImport(path string) (*FullBackupPlan, error) {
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
	plan, err := planFullJSONFile(resolved)
	if err != nil {
		if temporary {
			_ = os.Remove(resolved)
		}
		return nil, err
	}
	plan.path = resolved
	plan.removePath = temporary
	return plan, nil
}

func planFullJSONFile(path string) (*FullBackupPlan, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	decoder := json.NewDecoder(bufio.NewReaderSize(file, 64<<10))
	scan, err := scanFullHeader(decoder)
	if err != nil {
		return nil, err
	}
	return buildFullBackupPlan(scan)
}

func scanFullHeader(decoder *json.Decoder) (fullHeaderScan, error) {
	scan := fullHeaderScan{projectsOffset: -1, sharedSourcesOffset: -1}
	if err := readJSONObjectStart(decoder); err != nil {
		return scan, err
	}
	key, err := readJSONObjectKey(decoder)
	if err != nil {
		return scan, err
	}
	if err := scan.scanField(decoder, key); err != nil {
		return scan, fmt.Errorf("存档内容无法解析：%w", err)
	}
	for decoder.More() {
		name, err := readJSONObjectKey(decoder)
		if err != nil {
			return scan, err
		}
		if err := scan.scanField(decoder, name); err != nil {
			return scan, fmt.Errorf("存档内容无法解析：%w", err)
		}
	}
	if _, err := decoder.Token(); err != nil {
		return scan, fmt.Errorf("存档内容无法解析：%w", err)
	}
	return scan, nil
}

func readJSONObjectStart(decoder *json.Decoder) error {
	first, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("存档内容无法解析：%w", err)
	}
	delim, ok := first.(json.Delim)
	if !ok || delim != '{' {
		return fmt.Errorf("存档内容无法解析：不是 JSON 对象")
	}
	return nil
}

func readJSONObjectKey(decoder *json.Decoder) (string, error) {
	next, err := decoder.Token()
	if err != nil {
		return "", fmt.Errorf("存档内容无法解析：%w", err)
	}
	key, ok := next.(string)
	if !ok {
		return "", fmt.Errorf("存档内容无法解析：缺少字段名")
	}
	return key, nil
}

func (s *fullHeaderScan) scanField(decoder *json.Decoder, name string) error {
	switch name {
	case "formatVersion":
		return decoder.Decode(&s.formatVersion)
	case "createdAt":
		var createdAt int64
		return decoder.Decode(&createdAt)
	case "settings":
		return decoder.Decode(&s.header.Settings)
	case "activeProjectId":
		return decoder.Decode(&s.header.ActiveProjectID)
	case "corpusLibrary":
		return decoder.Decode(&s.header.CorpusLibrary)
	case "projectDeletionTombstones":
		return decoder.Decode(&s.header.DeletionTombstones)
	case "sharedSources":
		count, offset, err := scanSharedSources(decoder)
		if err != nil {
			return err
		}
		s.header.SharedSourceCount = count
		s.sharedSourcesOffset = offset
		return nil
	case "projects":
		scanned, offset, err := scanProjectProbes(decoder)
		if err != nil {
			return err
		}
		s.probes = scanned
		s.projectsOffset = offset
		return nil
	default:
		return skipJSONValue(decoder)
	}
}

func buildFullBackupPlan(scan fullHeaderScan) (*FullBackupPlan, error) {
	if err := validateFormatVersion(scan.formatVersion); err != nil {
		return nil, err
	}
	header := scan.header
	if len(header.Settings) == 0 || string(header.Settings) == "null" {
		return nil, fmt.Errorf("这不是全量备份：单本书的存档请用「导入书项目」")
	}
	tombstones, tombstoned := cleanDeletionTombstones(header.DeletionTombstones)
	header.DeletionTombstones = tombstones
	idMap, newIDs := makeProjectIdentities(scan.probes, tombstoned)
	if mapped, ok := idMap[header.ActiveProjectID]; ok {
		header.ActiveProjectID = mapped
	}
	return &FullBackupPlan{
		Header:              header,
		projectsOffset:      scan.projectsOffset,
		sharedSourcesOffset: scan.sharedSourcesOffset,
		newIDs:              newIDs,
		probes:              scan.probes,
		idMap:               idMap,
	}, nil
}

func cleanDeletionTombstones(items []models.ProjectDeletionTombstone) ([]models.ProjectDeletionTombstone, map[string]bool) {
	tombstones := make([]models.ProjectDeletionTombstone, 0, len(items))
	tombstoned := make(map[string]bool, len(items))
	for _, item := range items {
		if item.ProjectID == "" || item.MarkedAt <= 0 {
			continue
		}
		tombstones = append(tombstones, item)
		tombstoned[item.ProjectID] = true
	}
	return tombstones, tombstoned
}

func makeProjectIdentities(probes []fullProjectProbe, tombstoned map[string]bool) (map[string]string, []string) {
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
	return idMap, newIDs
}

// ProjectIDs returns the generated ids of the books this plan will import, so
// the caller can snapshot every target directory before writing.
func (p *FullBackupPlan) ProjectIDs() []string {
	if p == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(p.newIDs), func(id string) bool { return id == "" })
}

// KeptProjects reports how many books the plan will import after tombstones.
func (p *FullBackupPlan) KeptProjects() int {
	if p == nil {
		return 0
	}
	kept := 0
	for _, id := range p.newIDs {
		if id != "" {
			kept++
		}
	}
	return kept
}

// Close removes the temporary unwrapped file created for an envelope archive.
// It is safe to call more than once and does nothing for plain JSON files.
func (p *FullBackupPlan) Close() error {
	if p == nil || !p.removePath {
		return nil
	}
	p.removePath = false
	err := os.Remove(p.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// EachProject seeks straight to the indexed projects array, decodes every kept
// book in archive order and calls fn before releasing it. A decoding or
// callback error stops the import immediately.
func (p *FullBackupPlan) EachProject(fn func(Backup) error) error {
	if p == nil {
		return fmt.Errorf("全量存档未解析")
	}
	if p.projectsOffset < 0 {
		return nil
	}
	file, err := os.Open(p.path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	if _, err := file.Seek(p.projectsOffset, io.SeekStart); err != nil {
		return err
	}
	decoder := json.NewDecoder(bufio.NewReaderSize(file, 64<<10))
	return p.decodeProjects(decoder, fn)
}

// EachSharedSource streams shared-source documents from the indexed array one
// at a time so callers do not have to keep every document's content in memory.
func (p *FullBackupPlan) EachSharedSource(fn func(models.LocalSourceDocument) error) error {
	if p == nil {
		return fmt.Errorf("全量存档未解析")
	}
	if p.sharedSourcesOffset < 0 {
		return nil
	}
	file, err := os.Open(p.path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	if _, err := file.Seek(p.sharedSourcesOffset, io.SeekStart); err != nil {
		return err
	}
	decoder := json.NewDecoder(bufio.NewReaderSize(file, 64<<10))
	if err := startJSONArray(decoder, "sharedSources"); err != nil {
		return err
	}
	for decoder.More() {
		var doc models.LocalSourceDocument
		if err := decoder.Decode(&doc); err != nil {
			return fmt.Errorf("存档内容无法解析：%w", err)
		}
		if err := fn(doc); err != nil {
			return err
		}
	}
	if _, err := decoder.Token(); err != nil {
		return fmt.Errorf("存档内容无法解析：%w", err)
	}
	return nil
}

func (p *FullBackupPlan) decodeProjects(decoder *json.Decoder, fn func(Backup) error) error {
	if err := startJSONArray(decoder, "projects"); err != nil {
		return err
	}
	index := 0
	for decoder.More() {
		if index >= len(p.newIDs) {
			return fmt.Errorf("存档内容在读取期间发生变化")
		}
		if err := p.decodeProjectAt(decoder, index, fn); err != nil {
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

func (p *FullBackupPlan) decodeProjectAt(decoder *json.Decoder, index int, fn func(Backup) error) error {
	newID := p.newIDs[index]
	if newID == "" {
		if err := skipJSONValue(decoder); err != nil {
			return fmt.Errorf("存档内容无法解析：%w", err)
		}
		return nil
	}
	var item ProjectBackup
	if err := decoder.Decode(&item); err != nil {
		return fmt.Errorf("存档内容无法解析：%w", err)
	}
	if err := validateSnapshotSchemaVersion(item.Snapshot.SchemaVersion); err != nil {
		return err
	}
	backup := importProjectWithID(item, newID)
	if root := p.probes[index].BranchRootID; root != "" {
		if mapped, ok := p.idMap[root]; ok {
			backup.Project.BranchRootID = mapped
		}
	}
	return fn(backup)
}

func startJSONArray(decoder *json.Decoder, name string) error {
	token, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("存档内容无法解析：%w", err)
	}
	if delim, ok := token.(json.Delim); !ok || delim != '[' {
		return fmt.Errorf("存档内容无法解析：%s 不是数组", name)
	}
	return nil
}

func scanProjectProbes(decoder *json.Decoder) ([]fullProjectProbe, int64, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, 0, err
	}
	if delim, ok := token.(json.Delim); !ok || delim != '[' {
		return nil, 0, fmt.Errorf("projects 不是数组")
	}
	offset := decoder.InputOffset() - 1
	probes := make([]fullProjectProbe, 0)
	for decoder.More() {
		var probe fullProjectProbe
		if err := decoder.Decode(&probe); err != nil {
			return nil, 0, err
		}
		probes = append(probes, probe)
	}
	if _, err := decoder.Token(); err != nil {
		return nil, 0, err
	}
	return probes, offset, nil
}

func scanSharedSources(decoder *json.Decoder) (int, int64, error) {
	token, err := decoder.Token()
	if err != nil {
		return 0, 0, err
	}
	if token == nil {
		return 0, -1, nil
	}
	if delim, ok := token.(json.Delim); !ok || delim != '[' {
		return 0, 0, fmt.Errorf("sharedSources 不是数组")
	}
	offset := decoder.InputOffset() - 1
	count := 0
	for decoder.More() {
		if err := skipJSONValue(decoder); err != nil {
			return 0, 0, err
		}
		count++
	}
	if _, err := decoder.Token(); err != nil {
		return 0, 0, err
	}
	return count, offset, nil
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
