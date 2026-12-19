// Package store persists projects and settings on disk. The layout follows
// the iOS FileStore:
//
//	<root>/settings.json
//	<root>/projects/<id>/project.json
//	<root>/projects/<id>/payload.json   (AES-256-GCM)
//
// The desktop port keeps the manuscript inside payload.json for now; body
// paging is a follow-up so a 500k-character book does not have to load as a
// whole before the first frame.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"frthink/internal/core/models"
)

// ErrCorrupted is returned when a project file exists but cannot be read.
var ErrCorrupted = errors.New("project data is corrupted or cannot be decrypted")

// ErrPayloadMissing is returned when a project directory no longer has
// payload.json. A missing payload must never look like an empty new book.
var ErrPayloadMissing = errors.New("payload.json 不存在")

// Store is one Frthink data root.
type Store struct {
	Root           string
	Cipher         *Cipher
	draftMu        sync.Mutex
	draftClearedAt map[string]int64
	tombstoneMu    sync.Mutex
}

// New creates the directory layout and returns a store. cipher may be nil
// for tests or for a plaintext store.
func New(root string, cipher *Cipher) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(root, "projects"), 0o755); err != nil {
		return nil, err
	}
	return &Store{Root: root, Cipher: cipher}, nil
}

// DefaultRoot is the per-user config directory for the app.
func DefaultRoot() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Frthink"), nil
}

func (s *Store) projectDir(id string) (string, error) {
	if err := ValidProjectID(id); err != nil {
		return "", err
	}
	return filepath.Join(s.Root, "projects", id), nil
}

// ProjectDir is the public form of projectDir.
func (s *Store) ProjectDir(id string) string {
	dir, err := s.projectDir(id)
	if err != nil {
		return ""
	}
	return dir
}

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	for attempt := 0; err != nil && attempt < 4; attempt++ {
		// Windows can refuse a create while a scanner or another writer holds
		// the directory for a moment; the next attempt usually succeeds.
		time.Sleep(time.Duration(20*(attempt+1)) * time.Millisecond)
		tmp, err = os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	}
	if err != nil {
		return fmt.Errorf("写入 %s 的临时文件：%w", filepath.Base(path), err)
	}
	name := tmp.Name()
	defer func() { _ = os.Remove(name) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	for attempt := 0; ; attempt++ {
		err = os.Rename(name, path)
		if err == nil || attempt == 4 {
			return err
		}
		time.Sleep(time.Duration(20*(attempt+1)) * time.Millisecond)
	}
}

// readFileRetry reads path with short backoff on transient Windows sharing
// violations when an atomic rename or OS scanner momentarily holds the target.
func readFileRetry(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	for attempt := 0; err != nil && !errors.Is(err, os.ErrNotExist) && attempt < 4; attempt++ {
		time.Sleep(time.Duration(15*(attempt+1)) * time.Millisecond)
		data, err = os.ReadFile(path)
	}
	return data, err
}

// LoadSettings reads settings.json, or returns factory settings.
func (s *Store) LoadSettings() (models.AppSettings, error) {
	path := filepath.Join(s.Root, "settings.json")
	data, err := readFileRetry(path)
	if errors.Is(err, os.ErrNotExist) {
		return models.NewSettings(), nil
	}
	if err != nil {
		return models.AppSettings{}, err
	}
	var settings models.AppSettings
	if err := json.Unmarshal(data, &settings); err != nil {
		return models.AppSettings{}, fmt.Errorf("settings.json: %w", err)
	}
	settings.Normalize()
	return settings, nil
}

// SaveSettings writes settings.json atomically.
func (s *Store) SaveSettings(settings models.AppSettings) error {
	settings.Normalize()
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return s.SaveSettingsJSON(data)
}

// SaveSettingsJSON writes an already encoded settings document. It exists so the
// caller can encode on the UI thread, where the settings value lives, and leave
// only the encryption-free disk write to a goroutine.
func (s *Store) SaveSettingsJSON(data []byte) error {
	return writeAtomic(filepath.Join(s.Root, "settings.json"), data)
}

// SharedSources is the app-wide shared reference library. Documents are stored
// once and referenced by project id lists, so a long source is not copied into
// every book that cites it.
type SharedSources struct {
	Version   int                          `json:"version"`
	Documents []models.LocalSourceDocument `json:"documents"`
}

func (s *Store) sharedSourcesPath() string {
	return filepath.Join(s.Root, "shared-sources.json")
}

// LoadSharedSources reads the shared reference library. A missing file is an
// empty library; a damaged one is an error so the caller does not overwrite it.
func (s *Store) LoadSharedSources() (SharedSources, error) {
	data, err := readFileRetry(s.sharedSourcesPath())
	if errors.Is(err, os.ErrNotExist) {
		return SharedSources{Version: 1, Documents: []models.LocalSourceDocument{}}, nil
	}
	if err != nil {
		return SharedSources{}, err
	}
	if IsEncrypted(data) {
		if s.Cipher == nil {
			return SharedSources{}, ErrCorrupted
		}
		data, err = s.Cipher.Open(data)
		if err != nil {
			return SharedSources{}, ErrCorrupted
		}
	}
	var file SharedSources
	if err := json.Unmarshal(data, &file); err != nil {
		return SharedSources{}, fmt.Errorf("shared-sources.json: %w", err)
	}
	if file.Documents == nil {
		file.Documents = []models.LocalSourceDocument{}
	}
	return file, nil
}

// SaveSharedSources encrypts and writes the shared reference library.
func (s *Store) SaveSharedSources(documents []models.LocalSourceDocument) error {
	if documents == nil {
		documents = []models.LocalSourceDocument{}
	}
	data, err := json.Marshal(SharedSources{Version: 1, Documents: documents})
	if err != nil {
		return err
	}
	if s.Cipher != nil {
		data, err = s.Cipher.Seal(data)
		if err != nil {
			return err
		}
	}
	return writeAtomic(s.sharedSourcesPath(), data)
}

// LoadProjects reads every project directory and sorts by update time.
func (s *Store) LoadProjects() ([]models.Project, error) {
	dir := filepath.Join(s.Root, "projects")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []models.Project{}, nil
	}
	if err != nil {
		return nil, err
	}
	projects := make([]models.Project, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		data, err := readFileRetry(filepath.Join(dir, entry.Name(), "project.json"))
		if err != nil {
			continue
		}
		var project models.Project
		if err := json.Unmarshal(data, &project); err != nil {
			continue
		}
		if project.ID == "" {
			project.ID = entry.Name()
		}
		projects = append(projects, project)
	}
	slices.SortFunc(projects, func(a, b models.Project) int {
		return b.UpdatedAt.Compare(a.UpdatedAt.Time)
	})
	return projects, nil
}

// SaveProject writes one project's metadata.
func (s *Store) SaveProject(project models.Project) error {
	dir, err := s.projectDir(project.ID)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(project, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, "project.json"), data)
}

// DeleteProject removes a project directory.
func (s *Store) DeleteProject(id string) error {
	dir, err := s.projectDir(id)
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

// CreateProject creates a project and its empty payload.
func (s *Store) CreateProject(title string) (models.Project, error) {
	project := models.NewProject(title)
	payload := models.NewProjectPayload()
	if err := s.SaveProject(project); err != nil {
		return models.Project{}, err
	}
	if err := s.SavePayload(project.ID, payload); err != nil {
		_ = s.DeleteProject(project.ID)
		return models.Project{}, err
	}
	return project, nil
}

// LoadPayload reads and decrypts payload.json. A missing file yields
// ErrPayloadMissing; an unreadable file yields ErrCorrupted so no caller can
// overwrite a book with a blank one.
func (s *Store) LoadPayload(projectID string) (models.ProjectPayload, error) {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return models.ProjectPayload{}, err
	}
	path := filepath.Join(dir, "payload.json")
	data, err := readFileRetry(path)
	if errors.Is(err, os.ErrNotExist) {
		return models.ProjectPayload{}, ErrPayloadMissing
	}
	if err != nil {
		return models.ProjectPayload{}, err
	}
	plain := data
	if IsEncrypted(data) {
		if s.Cipher == nil {
			return models.ProjectPayload{}, ErrCorrupted
		}
		plain, err = s.Cipher.Open(data)
		if err != nil {
			return models.ProjectPayload{}, ErrCorrupted
		}
	}
	var payload models.ProjectPayload
	if err := json.Unmarshal(plain, &payload); err != nil {
		return models.ProjectPayload{}, ErrCorrupted
	}
	payload.Normalize()
	return payload, nil
}

// HasPayload reports whether a project has a payload.json. A project is created
// together with its payload, so a directory without one is a fault the open path
// must report rather than present as a blank book.
func (s *Store) HasPayload(projectID string) (bool, error) {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return false, err
	}
	info, err := os.Stat(filepath.Join(dir, "payload.json"))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return info.Size() > 0, nil
}

// SavePayload encrypts and writes payload.json atomically.
func (s *Store) SavePayload(projectID string, payload models.ProjectPayload) error {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return err
	}
	payload.Normalize()
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if s.Cipher != nil {
		data, err = s.Cipher.Seal(data)
		if err != nil {
			return err
		}
	}
	return writeAtomic(filepath.Join(dir, "payload.json"), data)
}

// TouchProject updates a project's timestamp and revision, then saves it.
func (s *Store) TouchProject(project models.Project) (models.Project, error) {
	project.UpdatedAt = models.Now()
	project.Revision++
	if err := s.SaveProject(project); err != nil {
		return project, err
	}
	return project, nil
}

func (s *Store) tombstonesPath() string {
	return filepath.Join(s.Root, "deletion_tombstones.json")
}

func (s *Store) loadDeletionTombstones() ([]models.ProjectDeletionTombstone, error) {
	data, err := readFileRetry(s.tombstonesPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []models.ProjectDeletionTombstone
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// LoadDeletionTombstones reads recorded project deletion tombstones.
func (s *Store) LoadDeletionTombstones() ([]models.ProjectDeletionTombstone, error) {
	s.tombstoneMu.Lock()
	defer s.tombstoneMu.Unlock()
	return s.loadDeletionTombstones()
}

// RecordDeletionTombstone appends or updates a tombstone for a permanently deleted project.
func (s *Store) RecordDeletionTombstone(projectID string) error {
	if projectID == "" {
		return nil
	}
	s.tombstoneMu.Lock()
	defer s.tombstoneMu.Unlock()
	items, err := s.loadDeletionTombstones()
	if err != nil {
		return err
	}
	now := Now().UnixMilli()
	updated := false
	for i := range items {
		if items[i].ProjectID == projectID {
			items[i].MarkedAt = now
			updated = true
			break
		}
	}
	if !updated {
		items = append(items, models.ProjectDeletionTombstone{
			ProjectID: projectID,
			MarkedAt:  now,
		})
	}
	data, err := json.Marshal(items)
	if err != nil {
		return err
	}
	return writeAtomic(s.tombstonesPath(), data)
}

// MergeDeletionTombstones upserts tombstones from a backup or a paired
// device. The newer markedAt wins so a restore cannot resurrect a book that
// was deleted later, while an explicitly recreated book can still clear its
// tombstone through ClearDeletionTombstone.
func (s *Store) MergeDeletionTombstones(incoming []models.ProjectDeletionTombstone) ([]models.ProjectDeletionTombstone, error) {
	s.tombstoneMu.Lock()
	defer s.tombstoneMu.Unlock()
	items, err := s.loadDeletionTombstones()
	if err != nil {
		return nil, err
	}
	indexByID := make(map[string]int, len(items))
	for i := range items {
		indexByID[items[i].ProjectID] = i
	}
	changed := false
	for _, item := range incoming {
		if item.ProjectID == "" || item.MarkedAt <= 0 {
			continue
		}
		if i, ok := indexByID[item.ProjectID]; ok {
			if item.MarkedAt > items[i].MarkedAt {
				items[i].MarkedAt = item.MarkedAt
				changed = true
			}
			continue
		}
		items = append(items, models.ProjectDeletionTombstone{
			ProjectID: item.ProjectID,
			MarkedAt:  item.MarkedAt,
		})
		indexByID[item.ProjectID] = len(items) - 1
		changed = true
	}
	if !changed {
		return items, nil
	}
	data, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}
	if err := writeAtomic(s.tombstonesPath(), data); err != nil {
		return nil, err
	}
	return items, nil
}

// ClearDeletionTombstone removes a tombstone when a project ID is restored or recreated.
func (s *Store) ClearDeletionTombstone(projectID string) error {
	if projectID == "" {
		return nil
	}
	s.tombstoneMu.Lock()
	defer s.tombstoneMu.Unlock()
	items, err := s.loadDeletionTombstones()
	if err != nil || len(items) == 0 {
		return err
	}
	filtered := items[:0]
	for _, item := range items {
		if item.ProjectID != projectID {
			filtered = append(filtered, item)
		}
	}
	if len(filtered) == len(items) {
		return nil
	}
	data, err := json.Marshal(filtered)
	if err != nil {
		return err
	}
	return writeAtomic(s.tombstonesPath(), data)
}

// Now is exposed for tests that need stable timestamps.
var Now = time.Now
