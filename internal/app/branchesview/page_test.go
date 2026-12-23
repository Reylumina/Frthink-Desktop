package branchesview

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestRenderBranchesPage(t *testing.T) {
	updated := time.Date(2026, 12, 23, 9, 30, 0, 0, time.UTC)
	count := 1200
	project := models.Project{ID: "book-a", Title: "雾港", BranchOrder: 0, UpdatedAt: models.Date{Time: updated}}
	branch := models.Project{
		ID: "book-b", Title: "雾港·支线", BranchOrder: 2,
		BodyCharacterCount: &count, UpdatedAt: models.Date{Time: updated},
	}
	var opened models.Project
	backs, creates := 0, 0
	tt := ui.NewTester(func() {
		Render(Props{
			Found:    true,
			Project:  project,
			Branches: []models.Project{project, branch},
			OnBack:   func() { backs++ },
			OnCreate: func() { creates++ },
			OnOpen:   func(p models.Project) { opened = p },
		})
	}, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"分支", "雾港 · 2 条分支", "返回", "新建分支", "主线", "当前", "分支 2 · 1200 字", "打开"} {
		if !tt.HasText(want) {
			t.Fatalf("branches page is missing %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("新建分支"); err != nil {
		t.Fatal(err)
	}
	if backs != 1 || creates != 1 {
		t.Fatalf("back=%d create=%d, want 1/1", backs, creates)
	}
	if opened.ID != "" {
		t.Fatalf("opening did not wait for a row click: %+v", opened)
	}

	if err := tt.Click("雾港·支线"); err != nil {
		t.Fatalf("click branch row: %v", err)
	}
	if opened.ID != branch.ID {
		t.Fatalf("opened branch = %q, want %q", opened.ID, branch.ID)
	}
}

func TestRenderMissingProject(t *testing.T) {
	tt := ui.NewTester(func() {
		Render(Props{Found: false})
	}, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()
	if !tt.HasText("书项目不存在") {
		t.Fatalf("missing project message = %q", tt.Texts())
	}
	if tt.HasText("返回") || tt.HasText("新建分支") {
		t.Fatalf("missing project rendered actions: %q", tt.Texts())
	}
}
