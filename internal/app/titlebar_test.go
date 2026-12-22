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
