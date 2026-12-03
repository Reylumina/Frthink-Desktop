package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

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

func (s *Store) draftJournalPath(projectID string) string {
	return filepath.Join(s.projectDir(projectID), "draft-journal.json")
}

func (s *Store) bodyLocksPath(projectID string) string {
	return filepath.Join(s.projectDir(projectID), "body-locks.json")
}

// LoadDraftJournal reads the encrypted incremental draft journal for a project.
// Missing files return an empty journal with nil error.
func (s *Store) LoadDraftJournal(projectID string) (models.IncrementalDraftJournal, error) {
	if err := ValidProjectID(projectID); err != nil {
		return models.IncrementalDraftJournal{}, err
	}
	s.draftMu.Lock()
	defer s.draftMu.Unlock()
	raw, exists, err := s.readEncryptedFile(s.draftJournalPath(projectID))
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
	if err := ValidProjectID(journal.ProjectID); err != nil {
		return err
	}
	s.draftMu.Lock()
	defer s.draftMu.Unlock()
	if s.draftClearedAt != nil && journal.UpdatedAt > 0 && journal.UpdatedAt <= s.draftClearedAt[journal.ProjectID] {
		return nil
	}
	if err := os.MkdirAll(s.projectDir(journal.ProjectID), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(journal)
	if err != nil {
		return err
	}
	return s.writeEncryptedFile(s.draftJournalPath(journal.ProjectID), raw)
}

// ClearDraftJournal removes the draft journal once changes are merged into payload.json.
func (s *Store) ClearDraftJournal(projectID string) error {
	if err := ValidProjectID(projectID); err != nil {
		return err
	}
	s.draftMu.Lock()
	defer s.draftMu.Unlock()
	if s.draftClearedAt == nil {
		s.draftClearedAt = make(map[string]int64)
	}
	s.draftClearedAt[projectID] = time.Now().UnixMilli()
	err := os.Remove(s.draftJournalPath(projectID))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// LoadBodyLocks reads the active body range locks for a project.
func (s *Store) LoadBodyLocks(projectID string) ([]models.BodyLockSnapshot, error) {
	if err := ValidProjectID(projectID); err != nil {
		return nil, err
	}
	raw, exists, err := s.readEncryptedFile(s.bodyLocksPath(projectID))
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
	if err := ValidProjectID(projectID); err != nil {
		return err
	}
	if err := os.MkdirAll(s.projectDir(projectID), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(locks)
	if err != nil {
		return err
	}
	return s.writeEncryptedFile(s.bodyLocksPath(projectID), raw)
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

	if op.BaseVersion != currentVersion {
		return currentBody, currentVersion, &models.BodyRecoveryPoint{
			BaseVersion: currentVersion,
			BaseText:    currentBody,
			LocalText:   currentBody,
			Remote: &models.BodyConflictBranch{
				Version: op.BaseVersion,
				Text:    op.Replacement,
			},
		}, nil
	}

	runes := []rune(currentBody)
	start := op.Start
	end := op.End
	if start < 0 {
		start = 0
	}
	if end < start {
		end = start
	}
	if start > len(runes) {
		start = len(runes)
	}
	if end > len(runes) {
		end = len(runes)
	}
	candidate := string(runes[:start]) + op.Replacement + string(runes[end:])
	_ = utf8.RuneCountInString(candidate)
	return candidate, currentVersion + 1, nil, nil
}
