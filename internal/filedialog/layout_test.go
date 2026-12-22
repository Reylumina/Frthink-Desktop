package filedialog

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The name field, 取消 and 打开 belong at the window's foot, not wherever the panes end.
// The pane height itself is not asserted here: the access tree reports one scroll box for
// the whole body, so a unit test cannot tell a capped list from a filling one. The
// previews in tmp/ show that part.
func TestThePickerKeepsItsActionsAtTheWindowFoot(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "chapter.txt", "正文")
	d := Dialog{Mode: ModeOpen, Title: "导入正文", Exts: []string{"txt"}}
	d.Begin(dir, "")
	const height = 530
	tt := ui.NewTester(func() {
		d.View(nil, nil)
	}, 960, height)
	tt.Frame()
	assertReactiveClean(t, tt)

	confirm, ok := boundsOf(tt, "打开")
	if !ok {
		t.Fatalf("no 打开 action: %v", tt.Texts())
	}
	if gap := float32(height) - (confirm.Y + confirm.H); gap > 24 {
		t.Fatalf("the 打开 action ends %.1f DIP above the window foot", gap)
	}
}

// boundsOf returns the box of the first element with this accessible name.
func boundsOf(tt *ui.Tester, name string) (ui.Rect, bool) {
	for _, info := range tt.AccessAll() {
		if info.Name == name && info.Bounds.W > 0 {
			return info.Bounds, true
		}
	}
	return ui.Rect{}, false
}
