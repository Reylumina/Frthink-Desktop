package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Moving the caret must not subscribe the writer page to the document
// selection: that re-made the whole page and its editor on every key.
func TestWidePreviewCaretMoveDoesNotRemakePage(t *testing.T) {
	a, tt := newBookTester(t, 1600, 900)
	a.session.Body.Set(strings.Repeat("正文内容。", 200))
	tt.Frame()
	tt.Frame()
	box := writerEditorBounds(t, tt)
	tt.ClickAt(ui.Point{X: box.X + box.W*0.5, Y: box.Y + 40})
	tt.Frame()
	tt.Frame()

	from := len(tt.Remakes())
	for range 10 {
		tt.Key(0, ui.KeyLeft)
	}
	assertNoRemakesSince(t, tt, from, "moving the caret in the split preview")
}

func TestManuscriptCaretMoveDoesNotRemakePage(t *testing.T) {
	a, tt := newBookTester(t, 1600, 900)
	a.session.Body.Set(strings.Repeat("正文内容。", 200))
	a.pushPage(routeManuscript(a.session.Project.ID))
	tt.Frame()
	tt.Frame()
	box := writerEditorBounds(t, tt)
	tt.ClickAt(ui.Point{X: box.X + box.W*0.5, Y: box.Y + 40})
	tt.Frame()
	tt.Frame()

	from := len(tt.Remakes())
	for range 10 {
		tt.Key(0, ui.KeyLeft)
	}
	assertNoRemakesSince(t, tt, from, "moving the caret in the manuscript page")
}

// On a wide window the manuscript sits beside the conversation, because reading
// what came before while writing what comes next is the task. On a narrow one
// there is no room, and the column would squeeze the prose it is meant to serve.
func TestWidePreviewBesideChat(t *testing.T) {
	a := newTestApp(t)
	wide := ui.NewTester(a.View, 1600, 900)
	newBook(t, wide)
	a.session.Body.Set("三阳交泰产群生，仙石胞含日月精。\n借卵化猴完大道，假他名姓配丹成。")
	wide.Frame()

	if !wide.HasText("收起") {
		t.Fatalf("a 1600 pt window has no manuscript column: %q", wide.Texts())
	}
	if wide.HasText("打开") {
		t.Fatal("preview column should not show the removed 打开 action")
	}

	b := newTestApp(t)
	narrow := ui.NewTester(b.View, 900, 760)
	newBook(t, narrow)
	narrow.Frame()
	if narrow.HasText("收起") {
		t.Fatal("a 900 pt window kept the manuscript column")
	}
}

func TestWidePreviewPaneHeaderCollapsesAndReopens(t *testing.T) {
	a := newTestApp(t)
	wide := ui.NewTester(a.View, 1600, 900)
	newBook(t, wide)
	a.session.Body.Set("正文内容")
	a.session.SaveNow(a)
	wide.Frame()

	collapse := accessWithRoleAndName(wide, ui.RoleButton, "收起")
	if len(collapse) != 1 {
		t.Fatalf("collapse buttons = %d, want 1", len(collapse))
	}
	b := collapse[0].Bounds
	if b.X < 900 {
		t.Fatalf("collapse button is not in the preview pane: %+v", b)
	}
	wide.ClickAt(b.Center())
	wide.Frame()
	if wide.HasText("收起") {
		t.Fatal("preview column stayed open after collapse")
	}

	open := accessWithRoleAndName(wide, ui.RoleButton, "正文")
	if len(open) != 1 {
		t.Fatalf("top-bar 正文 buttons = %d, want 1", len(open))
	}
	wide.ClickAt(open[0].Bounds.Center())
	wide.Frame()
	if len(accessWithRoleAndName(wide, ui.RoleButton, "收起")) != 1 {
		t.Fatal("top-bar 正文 button did not reopen the preview column")
	}
}
