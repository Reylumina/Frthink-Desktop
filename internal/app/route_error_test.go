package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRouteErrorBoundaryRecoversViaReset(t *testing.T) {
	shouldPanic := true
	view := func() {
		ui.Errored(renderRouteError, func() {
			if shouldPanic {
				panic("模拟页面渲染崩溃")
			}
			ui.Text("恢复正常")
		})
	}
	tt := ui.NewTester(view, 800, 600)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("页面渲染异常") {
		t.Fatalf("expected error fallback heading, got %q", tt.Texts())
	}
	if !tt.HasText("模拟页面渲染崩溃") {
		t.Fatalf("expected panic message in fallback, got %q", tt.Texts())
	}
	if !tt.HasText("重试") {
		t.Fatalf("expected retry button in fallback, got %q", tt.Texts())
	}

	shouldPanic = false
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if !tt.HasText("恢复正常") {
		t.Fatalf("expected recovered content after reset, got %q", tt.Texts())
	}
	if tt.HasText("页面渲染异常") {
		t.Fatalf("fallback remained visible after reset: %q", tt.Texts())
	}
}
