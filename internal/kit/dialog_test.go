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

// TestDialogFadesIn holds the entrance on the backdrop. MyGo builds a new
// overlay subtree in one frame, so an Enter inside the panel never runs and
// the dialog would pop in instead.
func TestDialogFadesIn(t *testing.T) {
	open := false
	tt := ui.NewTester(func(c *ui.Context) {
		kit.Dialog(c, &open, func() {
			ui.Text(c, "对话框")
		})
	}, 800, 600)
	tt.Frame()

	open = true
	tt.Frame()
	first := tt.Image()

	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	mid := tt.Image()

	if diff := changedPixels(first, mid); diff < 800*600/10 {
		t.Fatalf("the dialog appeared without its fade: %d pixels changed", diff)
	}
}
