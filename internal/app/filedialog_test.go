package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestInWindowFileDialogFiltersAndOpens(t *testing.T) {
	a := newTestApp(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "chapter.txt"), []byte("正文"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "book.json"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.fileDialog.lastDir = dir
	var opened string
	a.fileDialog.showOpenFile("导入正文", []string{"txt"}, func(path string) { opened = path })
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	if !tt.HasText("chapter.txt") || !tt.HasText("取消") {
		t.Fatalf("dialog = %q", tt.Texts())
	}
	if tt.HasText("book.json") {
		t.Fatalf("the extension filter kept book.json: %q", tt.Texts())
	}
	if err := tt.Click("chapter.txt"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("打开"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if opened != filepath.Join(dir, "chapter.txt") {
		t.Fatalf("opened = %q", opened)
	}
	if a.fileDialog.open.Peek() {
		t.Fatal("dialog stayed open after opening a file")
	}
}

func TestInWindowFileDialogConfirmsOverwriteTwice(t *testing.T) {
	a := newTestApp(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "backup.json")
	if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.fileDialog.lastDir = dir
	var saved string
	a.fileDialog.showSaveFile("导出全部书项目", "backup.json", []string{"json"}, func(path string) { saved = path })
	a.fileDialog.state.dialog.Name = "backup"
	if path, ok := a.fileDialog.state.dialog.Confirm(); ok {
		t.Fatalf("confirmed %q before the overwrite was accepted", path)
	}
	if a.fileDialog.state.dialog.Err == "" {
		t.Fatal("no overwrite warning")
	}
	path, ok := a.fileDialog.state.dialog.Confirm()
	if !ok || path != target {
		t.Fatalf("second confirm = %q, %v; want %q", path, ok, target)
	}
	if saved != "" {
		t.Fatalf("the picker called the caller itself: %q", saved)
	}
}
