package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestInWindowConfirmDelete(t *testing.T) {
	a := newTestApp(t)
	accepted := false
	a.askConfirm("确认删除", "删除「示例书稿」？", true, func() { accepted = true })
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	if !tt.HasText("确认删除") || !tt.HasText("删除「示例书稿」？") {
		t.Fatalf("dialog = %q", tt.Texts())
	}
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !accepted {
		t.Fatal("the accepted action did not run")
	}
	if a.confirmOpen {
		t.Fatal("dialog stayed open after deleting")
	}
}
