package installer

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

// The setup program shares the application's palette, so it has to follow the appearance
// of the machine while it is open rather than only at launch.
func TestTheSetupProgramFollowsALiveThemeSwitch(t *testing.T) {
	wizard := newWizard(newRecordingHost())
	tt := ui.NewTester(wizard.View, WindowWidth, WindowHeight)

	tt.SetDark(false)
	tt.Frame()
	assertReactiveClean(t, tt)
	light := tt.Image()
	if got := countColor(light, asRGBA(design.Light().Paper)); got < 500 {
		t.Fatalf("the light setup surface covers %d pixels", got)
	}

	tt.SetDark(true)
	tt.Frame()
	assertReactiveClean(t, tt)
	dark := tt.Image()
	if got := countColor(dark, asRGBA(design.Dark().Paper)); got < 500 {
		t.Fatalf("the dark setup surface covers %d pixels after the switch", got)
	}
	// The frame must now be made of the dark surfaces. The exact paper count
	// cannot say that: dark text uses the same near-white as the light paper.
	darkPalette := design.Dark()
	if got := dominantColor(dark); got != asRGBA(darkPalette.Paper) &&
		got != asRGBA(darkPalette.Shell) && got != asRGBA(darkPalette.Rail) &&
		got != asRGBA(darkPalette.Sheet) {
		t.Fatalf("the switched setup is mostly %v, want a dark surface", got)
	}
	assertReactiveClean(t, tt)
}
