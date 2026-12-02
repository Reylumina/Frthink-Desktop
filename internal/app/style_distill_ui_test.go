package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 提炼文风 sits under the 文风与规则 tab, next to the template it writes, and a
// book without a guide cannot ask for a fusion of one.
func TestTheStyleTabOffersDistillation(t *testing.T) {
	server, _, _ := styleTestServer(t, "节奏与对白基线\n短句为主。")
	a := styleTestApp(t, server)
	a.router.Replace("/world/" + a.session.Project.ID)
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	if err := tt.Click("文风与规则"); err != nil {
		t.Fatalf("the style tab is not reachable: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("提炼文风"); !ok {
		t.Fatalf("the style tab offers no distillation: %q", tt.Texts())
	}

	// The template is empty here, so there is nothing to fuse yet.
	before := a.session.Payload.World.StyleTemplate
	if err := tt.Click("重新提炼"); err == nil && a.session.Payload.World.StyleTemplate != before {
		t.Fatalf("a disabled action changed the template")
	}

	if err := tt.Click("提炼文风"); err != nil {
		t.Fatalf("the action does not respond: %v", err)
	}
	waitFor(t, "style distillation", func() bool { return !a.styleDistillBusy.Load() })
	if a.session.Payload.World.StyleTemplate == "" {
		t.Fatalf("the action ran but wrote no template")
	}
	tt.Frame()
	if _, ok := tt.Find("重新提炼"); !ok {
		t.Fatalf("the style tab lost its actions after a run: %q", tt.Texts())
	}
}
