package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"

	"frthink/internal/core/models"
)

// ErrBodyLocked is returned when a sync operation overlaps an active BodyLockSnapshot.
var ErrBodyLocked = errors.New("目标正文区间已被锁定")

// ValidProjectID checks that projectID is non-empty and contains no path separators.
func ValidProjectID(projectID string) error {
	if projectID == "" || projectID == "." || projectID == ".." || strings.ContainsAny(projectID, "/\\") {
		return errors.New("invalid project id")
	}
	return nil
}

func (s *Store) draftJournalPath(projectID string) (string, error) {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "draft-journal.json"), nil
}

func (s *Store) bodyLocksPath(projectID string) (string, error) {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "body-locks.json"), nil
}

// LoadDraftJournal reads the encrypted incremental draft journal for a project.
// Missing files return an empty journal with nil error.
func (s *Store) LoadDraftJournal(projectID string) (models.IncrementalDraftJournal, error) {
	journalPath, err := s.draftJournalPath(projectID)
	if err != nil {
		return models.IncrementalDraftJournal{}, err
	}
	s.draftMu.Lock()
	defer s.draftMu.Unlock()
	raw, exists, err := s.readEncryptedFile(journalPath)
	if err != nil {
		return models.IncrementalDraftJournal{}, err
	}
	if !exists {
		return models.IncrementalDraftJournal{ProjectID: projectID}, nil
	}
	var journal models.IncrementalDraftJournal
	if err := json.Unmarshal(raw, &journal); err != nil {
		return models.IncrementalDraftJournal{}, ErrCorrupted
	}
	if journal.ProjectID == "" {
		journal.ProjectID = projectID
	}
	return journal, nil
}

// SaveDraftJournal atomically writes the encrypted incremental draft journal.
// Writes older than the most recent ClearDraftJournal timestamp are skipped so
// a delayed autosave goroutine cannot resurrect a cleared journal.
func (s *Store) SaveDraftJournal(journal models.IncrementalDraftJournal) error {
	dir, err := s.projectDir(journal.ProjectID)
	if err != nil {
		return err
	}
	journalPath, err := s.draftJournalPath(journal.ProjectID)
	if err != nil {
		return err
	}
	s.draftMu.Lock()
	defer s.draftMu.Unlock()
	if s.draftClearedAt != nil && journal.UpdatedAt > 0 && journal.UpdatedAt <= s.draftClearedAt[journal.ProjectID] {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(journal)
	if err != nil {
		return err
	}
	return s.writeEncryptedFile(journalPath, raw)
}

// ClearDraftJournal removes the draft journal once changes are merged into payload.json.
func (s *Store) ClearDraftJournal(projectID string) error {
	journalPath, err := s.draftJournalPath(projectID)
	if err != nil {
		return err
	}
	s.draftMu.Lock()
	defer s.draftMu.Unlock()
	if s.draftClearedAt == nil {
		s.draftClearedAt = make(map[string]int64)
	}
	s.draftClearedAt[projectID] = time.Now().UnixMilli()
	err = os.Remove(journalPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// LoadBodyLocks reads the active body range locks for a project.
func (s *Store) LoadBodyLocks(projectID string) ([]models.BodyLockSnapshot, error) {
	locksPath, err := s.bodyLocksPath(projectID)
	if err != nil {
		return nil, err
	}
	raw, exists, err := s.readEncryptedFile(locksPath)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	var locks []models.BodyLockSnapshot
	if err := json.Unmarshal(raw, &locks); err != nil {
		return nil, ErrCorrupted
	}
	return locks, nil
}

// SaveBodyLocks atomically persists the active body range locks for a project.
func (s *Store) SaveBodyLocks(projectID string, locks []models.BodyLockSnapshot) error {
	dir, err := s.projectDir(projectID)
	if err != nil {
		return err
	}
	locksPath, err := s.bodyLocksPath(projectID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(locks)
	if err != nil {
		return err
	}
	return s.writeEncryptedFile(locksPath, raw)
}

func utf16OffsetToByteIndex(text string, utf16Offset int) int {
	if utf16Offset <= 0 {
		return 0
	}
	units := 0
	for byteIdx, r := range text {
		if units >= utf16Offset {
			return byteIdx
		}
		w := utf16.RuneLen(r)
		if w < 0 {
			w = 1
		}
		if units+w > utf16Offset {
			return byteIdx
		}
		units += w
	}
	return len(text)
}

func applyBodyReplacement(text string, start, end int, replacement string) string {
	if start < 0 {
		start = 0
	}
	if end < start {
		end = start
	}
	byteStart := utf16OffsetToByteIndex(text, start)
	byteEnd := max(utf16OffsetToByteIndex(text, end), byteStart)
	return text[:byteStart] + replacement + text[byteEnd:]
}

// ApplyBodySyncOperation validates locks and baseVersion before applying a
// BodySyncOperation to currentBody. On version mismatch, it preserves both
// sides in BodyRecoveryPoint without overwriting currentBody.
func ApplyBodySyncOperation(
	currentBody string,
	currentVersion int,
	locks []models.BodyLockSnapshot,
	op models.BodySyncOperation,
) (newBody string, newVersion int, recovery *models.BodyRecoveryPoint, err error) {
	for _, lk := range locks {
		if op.End > lk.Start && op.Start < lk.End {
			return currentBody, currentVersion, nil, ErrBodyLocked
		}
	}

	remoteText := applyBodyReplacement(currentBody, op.Start, op.End, op.Replacement)
	if op.BaseVersion != currentVersion {
		return currentBody, currentVersion, &models.BodyRecoveryPoint{
			BaseVersion: currentVersion,
			BaseText:    currentBody,
			LocalText:   currentBody,
			Remote: &models.BodyConflictBranch{
				Version: op.BaseVersion,
				Text:    remoteText,
			},
		}, nil
	}

	return remoteText, currentVersion + 1, nil, nil
}
