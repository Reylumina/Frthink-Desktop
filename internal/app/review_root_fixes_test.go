package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func TestLoadEarlierPageClearsUndoHistory(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	text := strings.Repeat("甲", store.BodyPageSize*2) + "尾部"
	s.Editor.Set(text)
	s.SaveNow(a)
	project := s.Project
	a.CloseProject()
	a.loadProject(project)
	s = a.session
	if s.BodyWindow == nil || s.BodyWindow.StartPage <= 0 {
		t.Fatalf("expected a paged window, got %+v", s.BodyWindow)
	}
	s.LoadEarlierPage(a)
	if s.BodyWindow.StartPage != 0 {
		t.Fatalf("start page = %d, want 0", s.BodyWindow.StartPage)
	}
	if s.Editor.CanUndo() {
		t.Fatal("loading an earlier page left the undo stack populated")
	}
	if s.Editor.Undo() {
		t.Fatal("undo shrank the editor after loading an earlier page")
	}
	full, err := s.FullManuscript(a)
	if err != nil || full != text {
		t.Fatalf("full manuscript len=%d err=%v", len(full), err)
	}
}

func TestLoadEarlierPageRejectsTruncatedPage(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	s.Editor.Set(strings.Repeat("甲", store.BodyPageSize*3))
	s.SaveNow(a)
	project := s.Project
	a.CloseProject()

	pagePath := filepath.Join(a.store.ProjectDir(project.ID), "body.pages", "0000.bin")
	if err := os.WriteFile(pagePath, []byte("短页"), 0o644); err != nil {
		t.Fatal(err)
	}

	a.loadProject(project)
	s = a.session
	if s.BodyWindow == nil {
		t.Fatal("large book did not open as a window")
	}
	before := s.BodyWindow.StartPage
	s.LoadEarlierPage(a)
	if s.BodyWindow.StartPage != before {
		t.Fatalf("start page moved from %d to %d after a truncated page", before, s.BodyWindow.StartPage)
	}
}

func TestImportTranslationSourceClearsLoadFailure(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	s.SourceLoadFailed = true

	source := filepath.Join(t.TempDir(), "source.txt")
	if err := os.WriteFile(source, []byte("第一段。\n\n第二段。"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.applyTranslationSource(s, source)

	deadline := time.Now().Add(2 * time.Second)
	for len(s.TranslationPlan) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	for s.SourceEditor.Modified() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if s.SourceLoadFailed {
		t.Fatal("SourceLoadFailed was not cleared after a successful import")
	}
	if len(s.TranslationPlan) == 0 {
		t.Fatal("translation plan was not rebuilt")
	}
	if s.SourceEditor.Modified() {
		t.Fatal("imported source was not saved")
	}
	saved, err := a.store.LoadSource(s.Project.ID)
	if err != nil || saved != "第一段。\n\n第二段。" {
		t.Fatalf("saved source = %q err=%v", saved, err)
	}
}

func TestSharedSourceLoadFailureBlocksOverwrite(t *testing.T) {
	root := t.TempDir()
	cipherA, err := store.NewCipher(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	sealedA, err := store.New(root, cipherA)
	if err != nil {
		t.Fatal(err)
	}
	doc := models.LocalSourceDocument{ID: "doc-1", Name: "资料", Content: "原文"}
	if err := sealedA.SaveSharedSources([]models.LocalSourceDocument{doc}); err != nil {
		t.Fatal(err)
	}

	cipherB, err := store.NewCipher(bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatal(err)
	}
	wrongKey, err := store.New(root, cipherB)
	if err != nil {
		t.Fatal(err)
	}
	a := New(wrongKey)
	if a.sharedSourcesErr == "" {
		t.Fatal("expected the unreadable shared library to be recorded")
	}
	if a.saveSharedSources() {
		t.Fatal("saving over an unreadable shared library must be refused")
	}
	loaded, err := sealedA.LoadSharedSources()
	if err != nil || len(loaded.Documents) != 1 || loaded.Documents[0].ID != "doc-1" {
		t.Fatalf("original shared library was overwritten: %+v err=%v", loaded, err)
	}
}
