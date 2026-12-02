package app

import (
	"strings"
	"testing"
	"time"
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
func TestAutosaveWaitsForTheDebounceAndWritesTheLatestText(t *testing.T) {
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
func TestAutosaveDebounceMatchesIOS(t *testing.T) {
	if autosaveDelay != 2*time.Second {
		t.Fatalf("autosaveDelay is %v, want 2s", autosaveDelay)
	}
}

// A save that is asked for while one is running has to be folded into a follow-up that
// carries the newer text, so a slow disk cannot leave the file one edit behind.
func TestASecondSaveWhileWritingCarriesTheNewerText(t *testing.T) {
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
