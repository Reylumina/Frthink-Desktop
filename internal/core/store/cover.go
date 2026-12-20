package store

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"frthink/internal/core/models"
)

func (s *Store) projectCoverPath(projectID string) (string, error) {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "cover.b64"), nil
}

// migrateInlineProjectCover moves a legacy project.json cover into an
// encrypted sibling file and clears it from the metadata document. A project
// directory opened by an older build still works; the next SaveProject writes
// the same compact metadata without an inline image.
func (s *Store) migrateInlineProjectCover(dir string, project *models.Project) {
	coverPath := filepath.Join(dir, "cover.b64")
	if project.CoverImagePayload == nil {
		if info, err := os.Stat(coverPath); err == nil && !info.IsDir() {
			project.CoverImageExternal = true
		}
		return
	}
	payload := strings.TrimSpace(*project.CoverImagePayload)
	if payload == "" {
		project.CoverImagePayload = nil
		project.CoverImageExternal = false
		return
	}
	if err := s.writeEncryptedFile(coverPath, []byte(*project.CoverImagePayload)); err != nil {
		// Keep the inline copy when the external write is not possible; the
		// cover still displays and the next successful save migrates it.
		return
	}
	project.CoverImagePayload = nil
	project.CoverImageExternal = true
	if data, err := json.MarshalIndent(project, "", "  "); err == nil {
		_ = WriteFileAtomic(filepath.Join(dir, "project.json"), func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		})
	}
}

// LoadProjectCover returns the base64 cover payload for projectID from its
// external file, falling back to a legacy inline project.json cover.
func (s *Store) LoadProjectCover(projectID string) (string, error) {
	path, err := s.projectCoverPath(projectID)
	if err != nil {
		return "", err
	}
	data, exists, err := s.readEncryptedFile(path)
	if err != nil {
		return "", err
	}
	if exists {
		return string(data), nil
	}
	dir, err := s.projectDir(projectID)
	if err != nil {
		return "", err
	}
	raw, err := readFileRetry(filepath.Join(dir, "project.json"))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var project models.Project
	if err := json.Unmarshal(raw, &project); err != nil {
		return "", nil
	}
	if project.CoverImagePayload == nil {
		return "", nil
	}
	return *project.CoverImagePayload, nil
}

// HasProjectCover reports whether projectID has an external or legacy inline cover.
func (s *Store) HasProjectCover(projectID string) bool {
	path, err := s.projectCoverPath(projectID)
	if err != nil {
		return false
	}
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		return true
	}
	payload, err := s.LoadProjectCover(projectID)
	return err == nil && strings.TrimSpace(payload) != ""
}

// SaveProjectCover writes the encrypted cover file for a project.
func (s *Store) SaveProjectCover(projectID, payload string) error {
	path, err := s.projectCoverPath(projectID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(payload) == "" {
		return s.DeleteProjectCover(projectID)
	}
	return s.writeEncryptedFile(path, []byte(payload))
}

// DeleteProjectCover removes an external cover file. A missing file is fine.
func (s *Store) DeleteProjectCover(projectID string) error {
	path, err := s.projectCoverPath(projectID)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
