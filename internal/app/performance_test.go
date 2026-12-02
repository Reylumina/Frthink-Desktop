package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func benchmarkFrame(b *testing.B, route func(string) string) {
	b.Helper()
	st, err := store.New(b.TempDir(), nil)
	if err != nil {
		b.Fatal(err)
	}
	app := New(st)
	tester := ui.NewTester(app.View, 1280, 820)
	switcher, ok := tester.AccessByRole(ui.RoleMenuButton, bookSwitcherName)
	if !ok {
		b.Fatal("the rail has no book switcher")
	}
	tester.ClickAt(switcher.Bounds.X+switcher.Bounds.W/2, switcher.Bounds.Y+switcher.Bounds.H/2)
	tester.Frame()
	if err := tester.ChooseMenuItem("新建书项目"); err != nil {
		b.Fatal(err)
	}
	tester.Frame()
	if route != nil {
		app.router.Push(route(app.session.Project.ID))
		tester.Frame()
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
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
	app := New(st)
	rootID := models.NewID()
	app.projects = make([]models.Project, 0, 300)
	for i := 0; i < 300; i++ {
		project := models.NewProject(fmt.Sprintf("Book %d", i))
		if i%7 == 0 {
			project.BranchRootID = rootID
			project.BranchOrder = i
		}
		app.projects = append(app.projects, project)
	}
	app.rebuildBranchCounts()
	tester := ui.NewTester(app.View, 1280, 820)
	tester.Frame()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func BenchmarkWriterFrame(b *testing.B) {
	benchmarkFrame(b, func(id string) string { return "/write/" + id })
}

func BenchmarkNarrativeFrame(b *testing.B) {
	benchmarkFrame(b, func(id string) string { return "/narrative/" + id })
}
