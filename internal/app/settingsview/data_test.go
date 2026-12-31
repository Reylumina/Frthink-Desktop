package settingsview

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAboutSectionCrashReport(t *testing.T) {
	ttEmpty := ui.NewTester(func() {
		AboutSection(AboutProps{})
	}, 900, 700)
	t.Cleanup(ttEmpty.Close)
	ttEmpty.Frame()
	if !ttEmpty.HasText("崩溃日志") || !ttEmpty.HasText("暂无崩溃记录") {
		t.Fatalf("empty crash card missing expected text: %q", ttEmpty.Texts())
	}

	var copied, cleared bool
	tt := ui.NewTester(func() {
		AboutSection(AboutProps{
			CrashReport:        "panic: sample crash\nstack: main.go:1",
			OnCopyCrashReport:  func() { copied = true },
			OnClearCrashReport: func() { cleared = true },
		})
	}, 900, 700)
	t.Cleanup(tt.Close)
	tt.Frame()
	for _, want := range []string{"崩溃日志", "panic: sample crash", "复制日志", "清除日志"} {
		if !tt.HasText(want) {
			t.Fatalf("crash card missing %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("复制日志"); err != nil {
		t.Fatalf("click copy: %v", err)
	}
	if err := tt.Click("清除日志"); err != nil {
		t.Fatalf("click clear: %v", err)
	}
	if !copied || !cleared {
		t.Fatalf("copied=%v cleared=%v, want true/true", copied, cleared)
	}
}
