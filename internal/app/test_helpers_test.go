package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/store"
	"frthink/internal/engine/workspace"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	root := t.TempDir()
	st, err := store.New(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := New(workspace.New(st))
	// A pending autosave would write into the temporary directory while the test ends,
	// which makes TempDir cleanup report "directory is not empty".
	t.Cleanup(func() {
		a.stopReaderCacheTimer()
		if a.updater != nil {
			a.updater.stopTimer()
		}
		if a.session != nil {
			a.session.stopSaveTimer()
			// An in-flight autosave can land after the test ends and make the
			// temporary directory fail to remove; let it finish first.
			deadline := time.Now().Add(2 * time.Second)
			for a.session.saving && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
		}
		a.stopSave()
		if a.diagnostics != nil {
			a.diagnostics.Close()
		}
	})
	return a
}

func newAppTester(t *testing.T, a *App, width, height float32) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(a.View, width, height)
	t.Cleanup(tt.Close)
	return tt
}

func newBookTester(t *testing.T, width, height float32) (*App, *ui.Tester) {
	t.Helper()
	a := newTestApp(t)
	tt := newAppTester(t, a, width, height)
	newBook(t, tt)
	tt.Frame()
	return a, tt
}

// waitFor polls until cond holds, so a test can observe an asynchronous save
// without sleeping for a fixed period.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("%s did not happen within 3s", what)
}

// settlePage lets a routed page finish its panel transition before the test reads a
// frame. The transition is a spring of about a third of a second; a single Frame after
// Replace captures the first frame, where the page is still invisible.
func settlePage(tt *ui.Tester) {
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
}

// byRole returns the accessibility entries with one role and name, so a test
// can tell the card's heading from the text field it names.
func byRole(tt *ui.Tester, role ui.AccessRole, name string) []ui.AccessInfo {
	return slices.DeleteFunc(slices.Clone(tt.AccessAll()), func(info ui.AccessInfo) bool {
		return info.Role != role || info.Name != name
	})
}

func focusCreate(t *testing.T, tt *ui.Tester, action string) {
	t.Helper()
	info, ok := tt.AccessNamed(action)
	if !ok {
		t.Fatalf("missing create button %q: %q", action, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: info.Bounds.X - 40, Y: info.Bounds.Y + info.Bounds.H/2})
	tt.Frame()
}
