package app

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/settingsview"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/engine/workspace"
)

type baselineMemorySecrets struct {
	values map[string][]byte
}

func (s *baselineMemorySecrets) Get(account string) ([]byte, error) {
	return slices.Clone(s.values[account]), nil
}

func (s *baselineMemorySecrets) Set(account string, secret []byte) error {
	if s.values == nil {
		s.values = map[string][]byte{}
	}
	s.values[account] = slices.Clone(secret)
	return nil
}

func (s *baselineMemorySecrets) Delete(account string) error {
	delete(s.values, account)
	return nil
}

func newBaselineStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	return st
}

func newBaselineApp(t *testing.T, st *store.Store) *App {
	t.Helper()
	app := newApp(workspace.New(st), &baselineMemorySecrets{})
	t.Cleanup(func() {
		app.closed.Store(true)
		if app.lifeCancel != nil {
			app.lifeCancel()
		}
		if app.diagnostics != nil {
			app.diagnostics.Close()
		}
	})
	return app
}

func renderBaselinePage(t *testing.T, app *App, view func()) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func() {
		if app.uiCtx == nil {
			app.uiCtx = ui.Current()
		}
		view()
	}, 960, 800)
	t.Cleanup(tt.Close)
	t.Cleanup(func() { assertBaselineNoUntrackedReads(t, tt) })
	return tt
}

func assertBaselineNoUntrackedReads(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Errorf("view body read signals outside bindings: %v", reads)
	}
}

func waitForBaselineText(t *testing.T, tt *ui.Tester, text string, want bool) {
	t.Helper()
	waitForBaselineView(t, tt, func() bool { return tt.HasText(text) == want },
		"HasText(%q)=%v", text, want)
}

func waitForBaselineExactText(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	waitForBaselineView(t, tt, func() bool { return tt.HasExactText(text) },
		"HasExactText(%q)", text)
}

func waitForBaselineView(t *testing.T, tt *ui.Tester, check func() bool, format string, args ...any) {
	t.Helper()
	for range 128 {
		tt.Frame()
		if check() {
			return
		}
		synctest.Wait()
	}
	t.Fatalf("timed out waiting for "+format+"; texts=%v", append(args, tt.Texts())...)
}

func baselineDirBytes(t *testing.T, root string) int64 {
	t.Helper()
	var total int64
	err := filepath.WalkDir(root, func(_ string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	if err != nil {
		t.Fatalf("walk baseline storage root: %v", err)
	}
	return total
}

func TestBaselineStorageScanAndRecalc(t *testing.T) {
	synctest.Test(t, testBaselineStorageScanAndRecalc)
}

func testBaselineStorageScanAndRecalc(t *testing.T) {
	st := newBaselineStore(t)
	root := st.Root
	first := filepath.Join(root, "first.bin")
	if err := os.WriteFile(first, bytes.Repeat([]byte{1}, 1024), 0o600); err != nil {
		t.Fatalf("write first file: %v", err)
	}
	app := newBaselineApp(t, st)
	firstWant := settingsview.FormatBytes(baselineDirBytes(t, root))
	tt := renderBaselinePage(t, app, app.archive.settingsStorageBody)
	waitForBaselineExactText(t, tt, firstWant)

	second := filepath.Join(root, "second.bin")
	if err := os.WriteFile(second, bytes.Repeat([]byte{2}, 1024), 0o600); err != nil {
		t.Fatalf("write second file: %v", err)
	}
	secondWant := settingsview.FormatBytes(baselineDirBytes(t, root))
	if secondWant == firstWant {
		t.Fatalf("test files did not change formatted size: %q", firstWant)
	}
	if err := tt.Click("重新计算"); err != nil {
		t.Fatalf("click recalc: %v", err)
	}
	waitForBaselineExactText(t, tt, secondWant)
}

func TestBaselineRulesPageEmptyAndStoredWorld(t *testing.T) {
	t.Run("no projects", func(t *testing.T) {
		synctest.Test(t, testBaselineRulesNoProjects)
	})
	t.Run("stored summary", func(t *testing.T) {
		synctest.Test(t, testBaselineRulesStoredSummary)
	})
	t.Run("empty summary", func(t *testing.T) {
		synctest.Test(t, testBaselineRulesEmptySummary)
	})
}

func testBaselineRulesNoProjects(t *testing.T) {
	app := newBaselineApp(t, newBaselineStore(t))
	tt := renderBaselinePage(t, app, app.rules.settingsPage)
	waitForBaselineText(t, tt, "书架里还没有书项目", true)
}

func testBaselineRulesStoredSummary(t *testing.T) {
	st := newBaselineStore(t)
	project := baselineProjectWithRules(t, st, "书一", "规则摘要A")
	app := newBaselineApp(t, st)
	tt := renderBaselinePage(t, app, app.rules.settingsPage)
	waitForBaselineText(t, tt, "规则摘要A", true)
	waitForBaselineText(t, tt, "正在读取长期规则…", false)

	if !app.rules.applyText(project.ID, "规则摘要B") {
		t.Fatal("applyText reported no change")
	}
	app.rules.invalidate()
	waitForBaselineText(t, tt, "规则摘要B", true)
	waitForBaselineText(t, tt, "规则摘要A", false)
}

func testBaselineRulesEmptySummary(t *testing.T) {
	st := newBaselineStore(t)
	baselineProjectWithRules(t, st, "书二", "")
	app := newBaselineApp(t, st)
	tt := renderBaselinePage(t, app, app.rules.settingsPage)
	waitForBaselineText(t, tt, "还没有长期规则", true)
}

func TestRulesAsyncResetFallsBackToFirstProject(t *testing.T) {
	st := newBaselineStore(t)
	first := baselineProjectWithRules(t, st, "书三", "规则摘要C")
	second := baselineProjectWithRules(t, st, "书四", "规则摘要D")
	app := newBaselineApp(t, st)
	app.shelf.projects = []models.Project{second, first}
	app.rules.projectID = first.ID
	app.rules.reset()
	captured := []models.Project{first, second}
	if got := app.rules.worldKey(captured).projectID; got != first.ID {
		t.Fatalf("async key after reset = %q, want captured first project %q", got, first.ID)
	}
}

func baselineProjectWithRules(t *testing.T, st *store.Store, title, rules string) models.Project {
	t.Helper()
	project, err := st.CreateProject(title)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	payload, err := st.LoadPayload(project.ID)
	if err != nil {
		t.Fatalf("LoadPayload: %v", err)
	}
	payload.World.LongTermRules = rules
	if err := st.SavePayload(project.ID, payload); err != nil {
		t.Fatalf("SavePayload: %v", err)
	}
	return project
}
