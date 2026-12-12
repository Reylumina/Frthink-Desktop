package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAppearanceTabShowsManuscriptPreview(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/settings")
	tt.Frame()
	if err := tt.Click("外观与交互"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.router.Path() != "/settings" || a.settingsTabState != settingsTabAppearance {
		t.Fatalf("appearance tab = %q tab %d", a.router.Path(), a.settingsTabState)
	}
	for _, want := range []string{"外观与交互", "正文预览", "段落间距"} {
		if !tt.HasText(want) {
			t.Fatalf("appearance texts missing %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("单轮输出上限") {
		t.Fatalf("token budgets belong to the provider tab, not the appearance page: %q", tt.Texts())
	}
	if err := tt.Click("连接与模型"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.router.Path() != "/settings" {
		t.Fatalf("model tab path = %q", a.router.Path())
	}
	for _, want := range []string{"上下文预算", "输入预算", "单轮输出上限"} {
		if !tt.HasText(want) {
			t.Fatalf("provider texts missing %q: %q", want, tt.Texts())
		}
	}
}
