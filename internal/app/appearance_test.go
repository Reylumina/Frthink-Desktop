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
	if a.router.Path() != "/settings" || a.settingsTabSignal().Peek() != settingsTabAppearance {
		t.Fatalf("appearance tab = %q tab %d", a.router.Path(), a.settingsTabSignal().Peek())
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

func TestReaderTextWidthUsesReaderFontSize(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("字号宽度测试")

	var smallW, largeW float32
	measure := ui.NewTester(func() {
		a.settings.BodyFontSize = 16
		a.settings.ReaderDisplayFontSize = 14
		smallW = a.readerTextWidth(false)
		a.settings.ReaderDisplayFontSize = 24
		largeW = a.readerTextWidth(false)
	}, 1400, 900)
	measure.Frame()
	if largeW <= smallW {
		t.Fatalf("readerTextWidth did not follow ReaderDisplayFontSize: small=%.1f large=%.1f", smallW, largeW)
	}
}
