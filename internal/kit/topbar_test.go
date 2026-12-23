package kit_test

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

func TestWorkbenchHeadingDynamicUpdatesMetaReactively(t *testing.T) {
	meta := ui.NewSignal("3 条")
	builds := 0
	tt := ui.NewTester(func() {
		builds++
		kit.WorkbenchHeadingDynamic(design.FontFamily, "世界", func() string { return meta.Get() })
	}, 320, 64)
	t.Cleanup(tt.Close)
	tt.Frame()
	if !tt.HasExactText("3 条") {
		t.Fatalf("initial heading texts = %q", tt.Texts())
	}

	remakes := len(tt.Remakes())
	meta.Set("4 条")
	tt.Frame()
	if !tt.HasExactText("4 条") || tt.HasExactText("3 条") {
		t.Fatalf("updated heading texts = %q", tt.Texts())
	}
	if builds != 1 || len(tt.Remakes()) != remakes {
		t.Fatalf("meta change rebuilt %d times, remade %d trees", builds, len(tt.Remakes())-remakes)
	}

	meta.Set("")
	tt.Frame()
	if tt.HasExactText("4 条") {
		t.Fatalf("empty meta stayed in %q", tt.Texts())
	}
	meta.Set("5 条")
	tt.Frame()
	if !tt.HasExactText("5 条") {
		t.Fatalf("restored meta texts = %q", tt.Texts())
	}
	if builds != 1 {
		t.Fatalf("meta changes rebuilt the view %d times", builds)
	}
	assertReactiveClean(t, tt)
}
