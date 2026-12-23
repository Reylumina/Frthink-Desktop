package store

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"frthink/internal/core/models"
)

// readEncryptedFile reads one optional encrypted file. A missing file is
// reported with exists=false, not as an error, so a new book opens cleanly.
func (s *Store) readEncryptedFile(path string) (data []byte, exists bool, err error) {
	raw, err := readFileRetry(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	if !IsEncrypted(raw) {
		// Legacy plaintext from an older build: keep reading it and let the
		// next save migrate the file to the encrypted form.
		return raw, true, nil
	}
	if s.Cipher == nil {
		return nil, true, ErrCorrupted
	}
	plain, err := s.Cipher.OpenInPlace(raw)
	if err != nil {
		return nil, true, ErrCorrupted
	}
	return plain, true, nil
}

func (s *Store) writeEncryptedFile(path string, plain []byte) error {
	write := func(w io.Writer, data []byte) error {
		_, err := w.Write(data)
		return err
	}
	if s.Cipher == nil {
		return WriteFileAtomic(path, func(w io.Writer) error {
			return write(w, plain)
		})
	}
	return s.Cipher.withSealed(plain, func(sealed []byte) error {
		return WriteFileAtomic(path, func(w io.Writer) error {
			return write(w, sealed)
		})
	})
}

// LoadSource reads the translation source text. A missing file is an empty
// source, not corruption.
func (s *Store) LoadSource(projectID string) (string, error) {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return "", err
	}
	data, _, err := s.readEncryptedFile(filepath.Join(dir, "source.txt"))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// SaveSource writes the translation source text encrypted.
func (s *Store) SaveSource(projectID, source string) error {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return err
	}
	return s.writeEncryptedFile(filepath.Join(dir, "source.txt"), []byte(source))
}

// LoadTranslations reads the segment cache. A missing file is an empty cache.
func (s *Store) LoadTranslations(projectID string) ([]models.TranslationSegment, error) {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return nil, err
	}
	data, exists, err := s.readEncryptedFile(filepath.Join(dir, "translations.json"))
	if err != nil {
		return nil, err
	}
	if !exists || len(data) == 0 {
		return []models.TranslationSegment{}, nil
	}
	var segments []models.TranslationSegment
	if err := json.Unmarshal(data, &segments); err != nil {
		return nil, ErrCorrupted
	}
	return segments, nil
}

// SaveTranslations writes the segment cache encrypted. The JSON array keeps
// the desktop translations.json shape with segment and payload rows.
func (s *Store) SaveTranslations(projectID string, segments []models.TranslationSegment) error {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return err
	}
	if segments == nil {
		segments = []models.TranslationSegment{}
	}
	data, err := json.Marshal(segments)
	if err != nil {
		return err
	}
	return s.writeEncryptedFile(filepath.Join(dir, "translations.json"), data)
}
