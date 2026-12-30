package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/core/workflow"
	"frthink/internal/engine/workspace"
)

func benchmarkFrame(b *testing.B, route func(string) string) {
	b.Helper()
	st, err := store.New(b.TempDir(), nil)
	if err != nil {
		b.Fatal(err)
	}
	app := New(workspace.New(st))
	tester := ui.NewTester(app.View, 1280, 820)
	tester.Frame()
	if app.session == nil {
		if err := tester.Click("新建书项目"); err != nil {
			b.Fatalf("create book from shelf: %v", err)
		}
		tester.Frame()
	}
	if route != nil && app.session != nil {
		app.router.Push(route(app.session.Project.ID))
		tester.Frame()
	}
	b.ResetTimer()
	for b.Loop() {
		tester.Frame()
	}
}

func BenchmarkShelfFrame(b *testing.B) {
	benchmarkFrame(b, func(string) string { return "/library" })
}

func BenchmarkShelfFrameManyBooks(b *testing.B) {
	st, err := store.New(b.TempDir(), nil)
	if err != nil {
		b.Fatal(err)
	}
	app := New(workspace.New(st))
	rootID := models.NewID()
	app.shelf.projects = make([]models.Project, 0, 300)
	for i := range 300 {
		project := models.NewProject(fmt.Sprintf("Book %d", i))
		if i%7 == 0 {
			project.BranchRootID = rootID
			project.BranchOrder = i
		}
		app.shelf.projects = append(app.shelf.projects, project)
	}
	app.shelf.rebuildBranchCounts()
	tester := ui.NewTester(app.View, 1280, 820)
	tester.Frame()
	b.ResetTimer()
	for b.Loop() {
		tester.Frame()
	}
}

func BenchmarkWriterFrame(b *testing.B) {
	benchmarkFrame(b, func(id string) string { return "/write/" + id })
}

// A twelve-megabyte manuscript is planned as byte ranges; chunk text is sliced
// lazily instead of copying every chunk up front.
func BenchmarkWorldRefreshChunksLargeBook(b *testing.B) {
	text := strings.Repeat("雨落在某城的铁皮屋顶上。\n", 500_000)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		chunks := workflow.PlanChunks(text, 0, 100_000, 1250)
		if len(chunks) == 0 || len(chunks[0].TextFrom(text)) == 0 {
			b.Fatal("empty chunk plan")
		}
	}
}
