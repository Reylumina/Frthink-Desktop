package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

func TestAppTitleBarUsesCenteredCustomControls(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	for _, label := range []string{"最小化", "最大化", "关闭"} {
		info, ok := tt.AccessNamed(label)
		if !ok {
			t.Fatalf("%s control missing from the app title bar", label)
		}
		if center := info.Bounds.Y + info.Bounds.H/2; center != kit.WindowTitleBarHeight/2 {
			t.Fatalf("%s center y = %.1f, want %.1f", label, center, kit.WindowTitleBarHeight/2)
		}
	}
}

// The title bar subtitle follows the route through its subtitle function, so
// navigating updates the crumb without rebuilding the view.
func TestTitleBarSubtitleFollowsTheRoute(t *testing.T) {
	a := newTestApp(t)
	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	titleBarHas := func(text string) bool {
		for _, info := range tt.AccessAll() {
			if info.Name == text && info.Bounds.Y < kit.WindowTitleBarHeight {
				return true
			}
		}
		return false
	}
	if !titleBarHas("书架") {
		t.Fatalf("initial title bar subtitle missing: %q", tt.Texts())
	}

	a.router.Replace("/settings")
	settlePage(tt)
	if !titleBarHas("设置") {
		t.Fatalf("title bar subtitle did not follow the route: %q", tt.Texts())
	}
	if builds != 1 {
		t.Fatalf("route change rebuilt the view %d times", builds)
	}
	assertReactiveClean(t, tt)
}
