package kit_test

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

func changedPixels(a, b *image.RGBA) int {
	bounds := a.Bounds()
	count := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				count++
			}
		}
	}
	return count
}

func assertReactiveClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
	if s := tt.StaticEffects(); len(s) > 0 {
		t.Fatalf("static effects: %v", s)
	}
}

// TestDialogFadesIn holds the entrance on the backdrop. MyGo builds a new
// overlay subtree in one frame, so an Enter inside the panel never runs and
// the dialog would pop in instead.
func TestDialogFadesIn(t *testing.T) {
	open := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		kit.Dialog(open, func() {
			ui.Text("对话框")
		})
	}, 800, 600)
	tt.Frame()

	open.Set(true)
	tt.Frame()
	first := tt.Image()

	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	mid := tt.Image()

	if diff := changedPixels(first, mid); diff < 800*600/10 {
		t.Fatalf("the dialog appeared without its fade: %d pixels changed", diff)
	}
	assertReactiveClean(t, tt)
}

// TestDialogFollowsThemeWithoutRebuildingTheView pins the reactive style
// bindings: a live appearance switch must repaint the dialog through its
// styles without running the view body again or remaking its subtree.
func TestDialogFollowsThemeWithoutRebuildingTheView(t *testing.T) {
	open := ui.NewSignal(true)
	builds := 0
	tt := ui.NewTester(func() {
		builds++
		kit.Dialog(open, func() {
			ui.Text("对话框")
		})
	}, 800, 600)
	tt.SetDark(false)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	light := tt.Image()

	tt.SetDark(true)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	dark := tt.Image()

	if builds != 1 {
		t.Fatalf("theme switch rebuilt the view %d times", builds)
	}
	if remakes := tt.Remakes(); len(remakes) != 0 {
		t.Fatalf("theme switch remade %d subtrees", len(remakes))
	}
	if diff := changedPixels(light, dark); diff == 0 {
		t.Fatal("the dialog styles did not follow the theme switch")
	}
	assertReactiveClean(t, tt)
}
