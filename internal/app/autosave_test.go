package app

import (
	"strings"
	"testing"
	"time"

	"frthink/internal/core/models"
)

// payloadText reads what the shelf would open for a project.
func payloadText(t *testing.T, a *App, projectID string) string {
	t.Helper()
	payload, err := a.store.LoadPayload(projectID)
	if err != nil {
		t.Fatal(err)
	}
	if payload.Manuscript != "" {
		return payload.Manuscript
	}
	body, exists, err := a.store.LoadBody(projectID)
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		return ""
	}
	return body
}

// stopAutosave disarms the timer and waits for a running write, so a test that arms one
// cannot have it fire while the temporary directory is being removed.
func stopAutosave(t *testing.T, a *App) {
	t.Helper()
	t.Cleanup(func() {
		s := a.session
		if s == nil {
			return
		}
		if s.saveTimer != nil {
			s.saveTimer.Stop()
		}
		waitFor(t, "in-flight saves to settle", func() bool { return !s.saving })
	})
}

// An edit inside the debounce window must not reach the disk, and the write that follows
// must carry the last edit rather than the one that started the timer.
func TestAutosaveDebounce(t *testing.T) {
	previous := autosaveDelay
	autosaveDelay = time.Hour
	t.Cleanup(func() { autosaveDelay = previous })

	a := newTestApp(t)
	stopAutosave(t, a)
	a.NewProject("自动保存")
	s := a.session
	s.Editor.Set("第一版")
	s.scheduleSave(a)
	if got := payloadText(t, a, s.Project.ID); got == "第一版" {
		t.Fatalf("an edit reached the disk before its delay")
	}

	// The timer the first edit armed is replaced by the next ones, so only the last
	// edit decides what is written.
	autosaveDelay = 30 * time.Millisecond
	s.Editor.Set("第二版")
	s.scheduleSave(a)
	s.Editor.Set("第三版")
	s.scheduleSave(a)
	waitFor(t, "the autosave to write the latest text", func() bool {
		return payloadText(t, a, s.Project.ID) == "第三版"
	})
	if got := payloadText(t, a, s.Project.ID); !strings.Contains(got, "第三版") {
		t.Fatalf("autosave wrote %q", got)
	}
}

// The default has to stay at the two seconds iOS uses, because the debounce is part of
// the behavior and not an implementation detail.
func TestAutosaveDebounceWindow(t *testing.T) {
	if autosaveDelay != 2*time.Second {
		t.Fatalf("autosaveDelay is %v, want 2s", autosaveDelay)
	}
}

// A save that is asked for while one is running has to be folded into a follow-up that
// carries the newer text, so a slow disk cannot leave the file one edit behind.
func TestAutosaveCoalescesWrite(t *testing.T) {
	previous := autosaveDelay
	autosaveDelay = time.Hour
	t.Cleanup(func() { autosaveDelay = previous })

	a := newTestApp(t)
	stopAutosave(t, a)
	a.NewProject("追加保存")
	s := a.session
	s.Editor.Set("先写的一段")
	s.SaveAsync(a)
	s.Editor.Set("后补的一段")
	s.SaveAsync(a)
	waitFor(t, "both writes to settle", func() bool {
		return !s.saving && !s.savePending && payloadText(t, a, s.Project.ID) == "后补的一段"
	})
}

func draftJournalForTest(text string) models.IncrementalDraftJournal {
	now := time.Now().UnixMilli()
	return models.IncrementalDraftJournal{
		ProjectID:   "test",
		BaseVersion: 1,
		Deltas: []models.IncrementalDraftDelta{{
			ID:        models.NewID(),
			Seq:       now,
			Text:      text,
			Timestamp: now,
		}},
		UpdatedAt: now,
	}
}

func TestDraftJournalQueuesOnlyLatestSnapshot(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("草稿合并")
	s := a.session
	first := draftJournalForTest("第一版")
	first.ProjectID = s.Project.ID
	second := draftJournalForTest("第二版")
	second.ProjectID = s.Project.ID
	third := draftJournalForTest("第三版")
	third.ProjectID = s.Project.ID

	s.writeMu.Lock()
	firstSeq := s.draftJournalSeq.Add(1)
	s.queueDraftJournal(a.store, firstSeq, first)
	secondSeq := s.draftJournalSeq.Add(1)
	s.queueDraftJournal(a.store, secondSeq, second)
	thirdSeq := s.draftJournalSeq.Add(1)
	s.queueDraftJournal(a.store, thirdSeq, third)
	s.draftJournalMu.Lock()
	if s.draftJournalPending == nil || s.draftJournalPending.seq != thirdSeq {
		s.draftJournalMu.Unlock()
		s.writeMu.Unlock()
		t.Fatalf("queued snapshot was not coalesced to the latest")
	}
	s.draftJournalMu.Unlock()
	s.writeMu.Unlock()

	waitFor(t, "the coalesced draft journal to write", func() bool {
		s.draftJournalMu.Lock()
		defer s.draftJournalMu.Unlock()
		return !s.draftJournalWriting && s.draftJournalPending == nil
	})
	journal, err := a.store.LoadDraftJournal(s.Project.ID)
	if err != nil || len(journal.Deltas) == 0 || journal.Deltas[0].Text != "第三版" {
		t.Fatalf("stored journal = %+v, err=%v", journal, err)
	}
}

func TestClearPendingDraftJournalSkipsStaleWrite(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("草稿清理")
	s := a.session
	journal := draftJournalForTest("不应写入")
	journal.ProjectID = s.Project.ID

	s.writeMu.Lock()
	seq := s.draftJournalSeq.Add(1)
	s.queueDraftJournal(a.store, seq, journal)
	s.clearPendingDraftJournal()
	s.writeMu.Unlock()
	waitFor(t, "the stale draft worker to exit", func() bool {
		s.draftJournalMu.Lock()
		defer s.draftJournalMu.Unlock()
		return !s.draftJournalWriting
	})
	if stored, err := a.store.LoadDraftJournal(s.Project.ID); err == nil && len(stored.Deltas) > 0 {
		t.Fatalf("cleared draft journal still wrote: %+v", stored)
	}
}
