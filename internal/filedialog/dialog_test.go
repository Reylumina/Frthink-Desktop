package filedialog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func writeFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSaveDialogNormalizesLeadingExtensionDot(t *testing.T) {
	dir := t.TempDir()
	dialog := Dialog{Mode: ModeSave, Exts: []string{".json"}}
	dialog.Begin(dir, "backup")
	path, ok := dialog.Confirm()
	if !ok || path != filepath.Join(dir, "backup.json") {
		t.Fatalf("Confirm() = %q, %v; want %q", path, ok, filepath.Join(dir, "backup.json"))
	}
}

func assertReactiveClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
	if s := tt.StaticEffects(); len(s) > 0 {
		t.Fatalf("static effects: %v", s)
	}
}

func TestBeginListsFoldersAndExts(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "chapter.txt", "正文")
	writeFile(t, dir, "notes.md", "# 笔记")
	if err := os.MkdirAll(filepath.Join(dir, "chapters"), 0o755); err != nil {
		t.Fatal(err)
	}

	d := Dialog{Mode: ModeOpen, Title: "导入正文", Exts: []string{"txt"}}
	d.Begin(dir, "")
	if d.Err != "" {
		t.Fatalf("err = %q", d.Err)
	}
	if len(d.entries) != 2 {
		t.Fatalf("entries = %+v, want the folder and chapter.txt", d.entries)
	}
	if !d.entries[0].dir {
		t.Fatalf("first entry is not the folder: %+v", d.entries)
	}
	if d.entries[1].name != "chapter.txt" {
		t.Fatalf("second entry = %q", d.entries[1].name)
	}
}

func TestConfirmRefusesAFileUntilItIsChosen(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "chapter.txt", "正文")
	d := Dialog{Mode: ModeOpen, Exts: []string{"txt"}}
	d.Begin(dir, "")
	if path, ok := d.Confirm(); ok || path != "" {
		t.Fatalf("confirmed without a choice: %q", path)
	}
	if d.Err == "" {
		t.Fatal("no message for an empty choice")
	}
	d.Select(d.entries[0])
	path, ok := d.Confirm()
	if !ok {
		t.Fatalf("refused a listed file: %q", d.Err)
	}
	if path != filepath.Join(dir, "chapter.txt") {
		t.Fatalf("path = %q", path)
	}
}

func TestNavigateClearsName(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "chapters")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, sub, "one.txt", "一")
	d := Dialog{Mode: ModeOpen, Name: "typed.txt"}
	d.Begin(dir, "typed.txt")
	d.Navigate(sub)
	if d.Dir != sub {
		t.Fatalf("dir = %q", d.Dir)
	}
	if d.Name != "" {
		t.Fatalf("name survived navigation: %q", d.Name)
	}
	if len(d.entries) != 1 || d.entries[0].name != "one.txt" {
		t.Fatalf("entries = %+v", d.entries)
	}

	d.Navigate(filepath.Join(dir, "missing"))
	if !strings.Contains(d.Err, "文件夹不存在") {
		t.Fatalf("err = %q", d.Err)
	}
	if d.Dir != sub {
		t.Fatalf("a failed navigation changed the directory to %q", d.Dir)
	}
}

func TestSaveExtAndOverwriteConfirm(t *testing.T) {
	dir := t.TempDir()
	target := writeFile(t, dir, "book.json", "old")
	d := Dialog{Mode: ModeSave, Exts: []string{"json"}}
	d.Begin(dir, "book")
	if path, ok := d.Confirm(); ok {
		t.Fatalf("overwrote without asking: %q", path)
	}
	if !strings.Contains(d.Err, "再次点保存") {
		t.Fatalf("err = %q", d.Err)
	}
	path, ok := d.Confirm()
	if !ok || path != target {
		t.Fatalf("second confirm = %q, %v", path, ok)
	}

	fresh := Dialog{Mode: ModeSave, Exts: []string{"json"}}
	fresh.Begin(dir, "other")
	path, ok = fresh.Confirm()
	if !ok || path != filepath.Join(dir, "other.json") {
		t.Fatalf("extension not added: %q, %v", path, ok)
	}
}

func TestDirModeReturnsTheOpenFolder(t *testing.T) {
	dir := t.TempDir()
	d := Dialog{Mode: ModeDir, Title: "安装位置"}
	d.Begin(dir, "")
	path, ok := d.Confirm()
	if !ok || path != dir {
		t.Fatalf("dir mode = %q, %v", path, ok)
	}
}

func TestPreviewReadsTextButNotBinary(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "chapter.txt", "第一行\n第二行\n第三行\n")
	d := Dialog{Mode: ModeOpen}
	d.Begin(dir, "")
	d.Select(d.entries[0])
	if len(d.preview.lines) != 4 || d.preview.lines[0] != "第一行" {
		t.Fatalf("preview = %+v", d.preview)
	}

	writeFile(t, dir, "blob.bin", "PK\x00\x03")
	d.Reload()
	for _, item := range d.entries {
		if item.name == "blob.bin" {
			d.Select(item)
		}
	}
	if d.preview.err != "二进制文件，无法预览" {
		t.Fatalf("binary preview err = %q", d.preview.err)
	}
}

func TestViewReportsAnAcceptedChoice(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "chapter.txt", "正文")
	d := Dialog{Mode: ModeOpen, Title: "导入正文", Exts: []string{"txt"}}
	d.Begin(dir, "")
	tt := ui.NewTester(func() {
		d.View(func(path string) {
			d.Name = path
		}, nil)
	}, 1000, 600)
	tt.Frame()
	assertReactiveClean(t, tt)
	if !tt.HasText("chapter.txt") || !tt.HasText("选择一个文件查看内容") {
		t.Fatalf("view = %q", tt.Texts())
	}
	if err := tt.Click("chapter.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("正文") {
		t.Fatalf("preview did not show the file: %q", tt.Texts())
	}
	if err := tt.Click("打开"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.Name != filepath.Join(dir, "chapter.txt") {
		t.Fatalf("accepted = %q", d.Name)
	}
	assertReactiveClean(t, tt)
}

func TestDoubleClickAcceptsAFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "chapter.txt", "正文")
	d := Dialog{Mode: ModeOpen, Title: "导入正文", Exts: []string{"txt"}}
	d.Begin(dir, "")
	var got string
	tt := ui.NewTester(func() {
		d.View(func(path string) {
			got = path
		}, nil)
	}, 1000, 600)
	tt.Frame()
	assertReactiveClean(t, tt)
	rect, ok := tt.Find("chapter.txt")
	if !ok {
		t.Fatalf("chapter.txt missing: %q", tt.Texts())
	}
	tt.PressButton(rect.Center(), 0, 2)
	tt.ReleaseButton(rect.Center(), 0)
	tt.Frame()
	if got != filepath.Join(dir, "chapter.txt") {
		t.Fatalf("double click = %q", got)
	}
	assertReactiveClean(t, tt)
}

func TestCreateFolderAndRenameEntry(t *testing.T) {
	dir := t.TempDir()
	d := Dialog{Mode: ModeDir, Title: "选择目录"}
	d.Begin(dir, "")

	if err := d.CreateFolder("小说项目"); err != nil {
		t.Fatalf("CreateFolder failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "小说项目")); err != nil {
		t.Fatalf("created folder missing: %v", err)
	}
	if err := d.RenameEntry("小说项目", "FrthinkWork"); err != nil {
		t.Fatalf("RenameEntry failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "FrthinkWork")); err != nil {
		t.Fatalf("renamed folder missing: %v", err)
	}
	if d.Name != "FrthinkWork" {
		t.Fatalf("expected Name=FrthinkWork, got %q", d.Name)
	}
}
