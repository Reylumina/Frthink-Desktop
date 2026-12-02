package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func TestComposerShortcutStripInsertsDraft(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	app := New(st)
	app.settings.ChatShortcuts = []models.ChatShortcut{
		{ID: "s1", Name: "润色", Text: "请润色以下内容", Enabled: true},
		{ID: "s2", Name: "停用项", Text: "不应出现", Enabled: false},
	}

	tt := ui.NewTester(app.View, 1280, 820)
	tt.Frame()
	if err := tt.Click("新建书项目"); err != nil {
		t.Fatalf("create book: %v", err)
	}
	tt.Frame()
	if app.session == nil {
		t.Fatal("expected session after creating book")
	}

	app.router.Push("/write/" + app.session.Project.ID)
	tt.Frame()

	if err := tt.Click("润色"); err != nil {
		t.Fatalf("click enabled shortcut: %v", err)
	}
	tt.Frame()
	if app.session.Draft != "请润色以下内容" {
		t.Fatalf("expected Draft to contain shortcut text, got %q", app.session.Draft)
	}
	if err := tt.Click("停用项"); err == nil {
		t.Fatal("disabled shortcut should not be rendered")
	}
}

func TestWorldSourceSendWholeSourceToggle(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	app := New(st)
	tt := ui.NewTester(app.View, 1280, 820)
	tt.Frame()
	if err := tt.Click("新建书项目"); err != nil {
		t.Fatalf("create book: %v", err)
	}
	tt.Frame()
	if app.session == nil {
		t.Fatal("expected session after creating book")
	}

	doc := models.LocalSourceDocument{
		ID:              "doc1",
		Name:            "参考资料.txt",
		Content:         "正文内容第一段。",
		SendWholeSource: true,
	}
	app.session.Payload.LocalSourceDocuments = []models.LocalSourceDocument{doc}

	app.router.Push("/world/" + app.session.Project.ID)
	tt.Frame()

	if err := tt.Click("整篇"); err != nil {
		t.Fatalf("click 整篇 checkbox: %v", err)
	}
	tt.Frame()

	got := app.session.Payload.LocalSourceDocuments[0].SendWholeSource
	if got {
		t.Fatal("expected SendWholeSource to toggle to false after clicking 整篇")
	}
}
