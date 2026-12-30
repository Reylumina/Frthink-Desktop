package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The shelf card's menu carries a submenu with the two ways of taking a book away.
// This walks it by path, as the keyboard and the pointer both reach it, and checks
// that a book that is not open exports what is on disk rather than the buffer of the
// book the window shows.
func TestTheShelfMenuExportsABookItDoesNotOpen(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("另一本")
	closedID := a.session.Project.ID
	a.session.Body.Set("这一行属于没被打开的那本书。")
	a.SaveAll()

	a.NewProject("留在书架")
	openID := a.session.Project.ID
	a.session.Body.Set("这是当前打开的书的正文。")
	a.SaveAll()
	a.router.Replace("/library")
	dir := t.TempDir()
	a.fileDialog.lastDir = dir

	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	rightClickShelfCard(t, tt, "另一本")
	if !tt.HasText("导出") {
		t.Fatalf("the card menu has no export submenu: %q", tt.Texts())
	}
	if err := tt.Hover("导出"); err != nil {
		t.Fatalf("hover 导出: %v", err)
	}
	if err := tt.Click("正文 Markdown"); err != nil {
		t.Fatalf("the submenu item is not reachable: %v", err)
	}
	waitFor(t, "the save dialog", func() bool {
		tt.Frame()
		return a.fileDialog.open.Peek()
	})
	tt.Frame()
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("the save dialog has no confirm action: %v", err)
	}
	waitFor(t, "the exported text", func() bool {
		tt.Frame()
		return tt.HasText("已导出正文")
	})

	if a.session.Project.ID != openID || openID == closedID {
		t.Fatalf("the export opened another book: %q", a.session.Project.ID)
	}
	matches, err := filepath.Glob(filepath.Join(dir, "Frthink-另一本-*.txt"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("exported files = %v, want one Frthink-另一本-<stamp>.txt", matches)
	}
	written, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("no text was written: %v", err)
	}
	if !strings.Contains(string(written), "没被打开的那本书") {
		t.Fatalf("the file holds %q", written)
	}
	if strings.Contains(string(written), "当前打开的书的正文") {
		t.Fatalf("the export wrote the open book's text into the closed one")
	}
}

// A submenu whose item is chosen closes the whole menu; a second open shows the
// menu again from its first item, so the shortcut of a path stays usable.
func TestTheShelfSubmenuIsReachableTwice(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("雨夜手记")
	a.router.Replace("/library")
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	rightClickShelfCard(t, tt, "雨夜手记")
	if err := tt.Hover("导出"); err != nil {
		t.Fatalf("hover 导出: %v", err)
	}
	if err := tt.Click("书项目 JSON"); err != nil {
		t.Fatalf("the archive item is not reachable: %v", err)
	}
	tt.Frame()
	if a.fileDialog.open.Peek() {
		a.fileDialog.open.Set(false)
		a.Invalidate()
	}
	tt.Frame()
	rightClickShelfCard(t, tt, "雨夜手记")
	if err := tt.Hover("导出"); err != nil {
		t.Fatalf("hover 导出: %v", err)
	}
	if err := tt.Click("书项目 JSON"); err != nil {
		t.Fatalf("the submenu is not reachable the second time: %v", err)
	}
}
