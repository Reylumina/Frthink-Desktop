// Package workspace owns zero-UI workspace persistence, settings IO, cover IO,
// atomic file export, archive/backup import-export, and storage measurement.
package workspace

import (
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// StorageStats summarizes the disk usage of the workspace root directory.
type StorageStats struct {
	Bytes int64
}

// Service wraps store access for workspace-level file, settings, cover,
// archive, and backup operations without depending on UI packages.
type Service struct {
	store *store.Store
}

// New returns a workspace Service backed by st.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// Store returns the underlying store handle for narrow bridges that need raw
// store access, such as PC Core server construction and tests. Other workspace
// operations belong behind Service methods.
func (s *Service) Store() *store.Store {
	if s == nil {
		return nil
	}
	return s.store
}

// Root returns the workspace storage root directory, or empty if uninitialized.
func (s *Service) Root() string {
	if s == nil || s.store == nil {
		return ""
	}
	return s.store.Root
}

// WriteFileAtomic writes to path via a temp file and atomic rename.
func (s *Service) WriteFileAtomic(path string, write func(io.Writer) error) error {
	return store.WriteFileAtomic(path, write)
}

// WriteBytesAtomic writes data to path atomically.
func (s *Service) WriteBytesAtomic(path string, data []byte) error {
	return store.WriteFileAtomic(path, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// MeasureStorage walks the workspace root and sums file sizes, skipping
// unreadable entries so one bad entry does not discard the total.
func (s *Service) MeasureStorage() (StorageStats, error) {
	root := s.Root()
	if root == "" {
		return StorageStats{}, nil
	}
	var total int64
	err := filepath.WalkDir(root, func(_ string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil //nolint:nilerr // one unreadable entry must not discard the total
		}
		if entry.IsDir() {
			return nil
		}
		if info, infoErr := entry.Info(); infoErr == nil {
			total += info.Size()
		}
		return nil
	})
	return StorageStats{Bytes: total}, err
}

// AppendBodyConflict appends a normalized remote fragment to current with one
// paragraph break in front of the conflict marker.
func AppendBodyConflict(current, remoteText string, version int) string {
	remoteText = models.NormalizeBody(remoteText).Text
	if strings.TrimSpace(current) == "" {
		return remoteText
	}
	separator := "\n"
	if strings.HasSuffix(current, "\n") {
		separator = ""
	}
	return fmt.Sprintf("%s%s--- 远端同步冲突片段 (v%d) ---\n%s", current, separator, version, remoteText)
}

// MergeStoredBodyConflict appends a remote body conflict fragment directly to
// the persisted manuscript for projectID and returns the updated chapters.
func (s *Service) MergeStoredBodyConflict(projectID, remoteText string, version int) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("workspace store is not initialized")
	}
	st := s.store
	payload, err := st.LoadPayload(projectID)
	if err != nil {
		return err
	}
	paged := st.HasBodyPages(projectID)
	current := payload.Manuscript
	if paged {
		body, exists, err := st.LoadBody(projectID)
		if err != nil {
			return err
		}
		if exists {
			current = body
		}
	}
	merged := models.NormalizeBody(AppendBodyConflict(current, remoteText, version)).Text
	chapters := models.ScanChapters(merged)
	if err := st.SaveBody(projectID, merged, chapters); err != nil {
		return err
	}
	payload.Manuscript = ""
	if !paged {
		payload.Manuscript = merged
	}
	payload.Chapters = chapters
	return st.SavePayload(projectID, payload)
}

// TouchProject updates a project's modified timestamp in the store.
func (s *Service) TouchProject(project models.Project) (models.Project, error) {
	if s == nil || s.store == nil {
		return project, fmt.Errorf("workspace store is not initialized")
	}
	return s.store.TouchProject(project)
}
