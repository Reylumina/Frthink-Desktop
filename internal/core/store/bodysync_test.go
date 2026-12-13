package store

import (
	"errors"
	"testing"

	"frthink/internal/core/models"
)

func TestDraftJournalAndBodyLocksRoundTrip(t *testing.T) {
	st, err := New(t.TempDir(), testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	projectID := "proj-bodysync-1"

	journal := models.IncrementalDraftJournal{
		ProjectID:   projectID,
		BaseVersion: 3,
		BaseHash:    "abc123",
		Deltas: []models.IncrementalDraftDelta{
			{ID: "d1", Seq: 1, Start: 0, End: 0, Text: "第一章 ", Timestamp: 1000},
		},
		UpdatedAt: 1000,
	}
	if err := st.SaveDraftJournal(journal); err != nil {
		t.Fatalf("SaveDraftJournal: %v", err)
	}
	loaded, err := st.LoadDraftJournal(projectID)
	if err != nil {
		t.Fatalf("LoadDraftJournal: %v", err)
	}
	if loaded.BaseVersion != 3 || len(loaded.Deltas) != 1 || loaded.Deltas[0].Text != "第一章 " {
		t.Fatalf("unexpected loaded journal: %+v", loaded)
	}

	locks := []models.BodyLockSnapshot{{ID: "lk1", Start: 10, End: 20}}
	if err := st.SaveBodyLocks(projectID, locks); err != nil {
		t.Fatalf("SaveBodyLocks: %v", err)
	}
	gotLocks, err := st.LoadBodyLocks(projectID)
	if err != nil || len(gotLocks) != 1 || gotLocks[0].ID != "lk1" {
		t.Fatalf("unexpected locks: %+v, err=%v", gotLocks, err)
	}

	if err := st.ClearDraftJournal(projectID); err != nil {
		t.Fatalf("ClearDraftJournal: %v", err)
	}
	cleared, err := st.LoadDraftJournal(projectID)
	if err != nil || len(cleared.Deltas) != 0 {
		t.Fatalf("expected empty cleared journal, got %+v, err=%v", cleared, err)
	}
}

func TestApplyBodySyncOperationLockAndConflict(t *testing.T) {
	locks := []models.BodyLockSnapshot{{ID: "lk1", Start: 2, End: 5}}
	_, _, _, err := ApplyBodySyncOperation("0123456789", 1, locks, models.BodySyncOperation{
		ID: "op1", BaseVersion: 1, Start: 3, End: 4, Replacement: "X",
	})
	if !errors.Is(err, ErrBodyLocked) {
		t.Fatalf("expected ErrBodyLocked, got %v", err)
	}

	// Version conflict preserves both sides in BodyRecoveryPoint without overwriting currentBody,
	// with Remote.Text containing the full remote-applied manuscript.
	body, ver, rec, err := ApplyBodySyncOperation("你好世界", 2, locks, models.BodySyncOperation{
		ID: "op2", BaseVersion: 1, Start: 0, End: 2, Replacement: "再见",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if body != "你好世界" || ver != 2 || rec == nil || rec.Remote == nil || rec.Remote.Text != "再见世界" {
		t.Fatalf("unexpected conflict result: body=%q ver=%d rec=%+v", body, ver, rec)
	}

	// Matching version applies cleanly.
	body, ver, rec, err = ApplyBodySyncOperation("你好世界", 2, locks, models.BodySyncOperation{
		ID: "op3", BaseVersion: 2, Start: 0, End: 2, Replacement: "再见",
	})
	if err != nil || rec != nil || body != "再见世界" || ver != 3 {
		t.Fatalf("unexpected apply result: body=%q ver=%d rec=%+v err=%v", body, ver, rec, err)
	}

	// UTF-16 offsets account for surrogate pairs (emoji = 2 UTF-16 code units).
	body, ver, rec, err = ApplyBodySyncOperation("a😀b", 1, nil, models.BodySyncOperation{
		ID: "op4", BaseVersion: 1, Start: 3, End: 4, Replacement: "c",
	})
	if err != nil || rec != nil || body != "a😀c" || ver != 2 {
		t.Fatalf("unexpected utf16 apply result: body=%q ver=%d rec=%+v err=%v", body, ver, rec, err)
	}
}
