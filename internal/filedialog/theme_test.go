package filedialog

import (
	"image"
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// countColor reports how many pixels carry an exact color.
func countColor(img *image.RGBA, want color.RGBA) int {
	bounds := img.Bounds()
	count := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if img.RGBAAt(x, y) == want {
				count++
			}
		}
	}
	return count
}

// dominantColor reports the color most pixels carry. The dark theme's text is
// the same near-white as the light paper, so a zero-exact-count check can no
// longer prove that the surface moved; which color covers the frame can.
func dominantColor(img *image.RGBA) color.RGBA {
	counts := map[color.RGBA]int{}
	var best color.RGBA
	bestCount := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.RGBAAt(x, y)
			counts[c]++
			if counts[c] > bestCount {
				best, bestCount = c, counts[c]
			}
		}
	}
	return best
}

func asRGBA(c s.Color) color.RGBA {
	return color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}

// The picker is opened from a running window, so an appearance switch while it is open has
// to reach it without closing and reopening: it derives its palette from the context on
// every frame. This switches the appearance under one tester and watches the surface move
// from the light paper to the dark one.
func TestThePickerFollowsALiveThemeSwitch(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "chapter.txt", "正文")
	dialog := Dialog{Mode: ModeOpen, Title: "导入正文", Exts: []string{"txt"}}
	dialog.Begin(dir, "")

	tt := ui.NewTester(func() {
		dialog.View(nil, nil)
	}, 1000, 600)
	tt.SetDark(false)
	tt.Frame()
	assertReactiveClean(t, tt)
	light := tt.Image()
	// Inputs paint p.Field, so the test checks the dominant surface rather
	// than an exact Paper pixel count.
	if got := countColor(light, asRGBA(design.Dark().Paper)); got != 0 {
		t.Fatalf("a light picker drew %d pixels of the dark surface", got)
	}
	lightPalette := design.Light()
	if got := dominantColor(light); got != asRGBA(lightPalette.Paper) &&
		got != asRGBA(lightPalette.Shell) && got != asRGBA(lightPalette.Rail) {
		t.Fatalf("the light picker is mostly %v, want a light surface", got)
	}

	tt.SetDark(true)
	tt.Frame()
	assertReactiveClean(t, tt)
	dark := tt.Image()
	// The frame must now be made of the dark surfaces. The exact paper count
	// cannot say that: inputs paint Field and dark text uses the same near-white
	// as the light paper.
	darkPalette := design.Dark()
	if got := dominantColor(dark); got != asRGBA(darkPalette.Paper) &&
		got != asRGBA(darkPalette.Shell) && got != asRGBA(darkPalette.Rail) {
		t.Fatalf("the switched picker is mostly %v, want a dark surface", got)
	}
}
