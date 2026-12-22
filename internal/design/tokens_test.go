package design

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// luminance is the WCAG relative luminance of an opaque color.
func luminance(c s.Color) float64 {
	channel := func(value uint8) float64 {
		normalized := float64(value) / 255
		if normalized <= 0.04045 {
			return normalized / 12.92
		}
		return math.Pow((normalized+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

// contrast is the WCAG contrast ratio between two opaque colors.
func contrast(a, b s.Color) float64 {
	high, low := luminance(a), luminance(b)
	if low > high {
		high, low = low, high
	}
	return (high + 0.05) / (low + 0.05)
}

// The palette comments claim specific contrast ratios, so this test measures them. The
// minimums sit just under the measured values rather than on the WCAG floor, because a
// retuned color is exactly the change that reads fine on one display and turns
// unreadable on another: measured at 16.6:1 for ink on paper in the light theme and 14.2:1
// in the dark one. Muted ink carries hints and labels at 12 to 13 pt, so its floor is the
// 4.5:1 the text requirement asks for, not the 6:1 it held while the muted tone was darker.
func TestPaletteContrastPairs(t *testing.T) {
	type pair struct {
		name       string
		foreground s.Color
		background s.Color
		minimum    float64
	}
	for _, theme := range []struct {
		name    string
		palette Palette
	}{
		{"light", Light()},
		{"dark", Dark()},
	} {
		p := theme.palette
		pairs := []pair{
			{"ink on paper", p.Ink, p.Paper, 14},
			{"ink muted on paper", p.InkMuted, p.Paper, 4.5},
			{"ink tertiary on paper", p.InkTertiary, p.Paper, 3.2},
			{"ink on sheet", p.Ink, p.Sheet, 13},
			{"ink on field", p.Ink, p.Field, 14},
			{"on accent", p.OnAccent, p.Accent, 5},
			{"on inverse", p.OnInverse, p.Inverse, 14},
			{"danger on paper", p.Danger, p.Paper, 5},
			{"accent on paper", p.Accent, p.Paper, 5},
			{"ink on selected", p.Ink, p.Selected, 11},
		}
		for _, item := range pairs {
			if got := contrast(item.foreground, item.background); got < item.minimum {
				t.Errorf("%s: %s is %.2f:1, below %.1f:1", theme.name, item.name, got, item.minimum)
			}
		}
	}
}

// Surfaces have to stay distinguishable: paper, sheet and field are meant to read as
// three steps, and a retune that collapses two of them loses the hierarchy.
func TestSurfaceStepsStayDistinguishable(t *testing.T) {
	for _, theme := range []struct {
		name    string
		palette Palette
	}{
		{"light", Light()},
		{"dark", Dark()},
	} {
		p := theme.palette
		if contrast(p.Paper, p.Sheet) < 1.01 {
			t.Errorf("%s: sheet and paper are the same surface", theme.name)
		}
		if contrast(p.Paper, p.Field) < 1.01 {
			t.Errorf("%s: field and paper are the same surface", theme.name)
		}
		if contrast(p.Shell, p.Paper) < 1.01 {
			t.Errorf("%s: shell and paper are the same surface", theme.name)
		}
		if contrast(p.Hover, p.Paper) < 1.005 {
			t.Errorf("%s: the hover fill is invisible on paper", theme.name)
		}
	}
}

// TestAllThemeFamiliesContrastAndSteps verifies every one of the six editorial
// theme families in both light and dark modes for readable ink contrast and
// distinct Shell -> Paper -> Sheet -> Field tonal steps.
func TestAllThemeFamiliesContrastAndSteps(t *testing.T) {
	for _, name := range ThemeNames() {
		for _, dark := range []bool{false, true} {
			mode := "light"
			if dark {
				mode = "dark"
			}
			label := string(name) + "/" + mode
			p := PaletteFor(name, dark)
			if got := contrast(p.Ink, p.Paper); got < 11.5 {
				t.Errorf("%s: ink on paper = %.2f:1, below 11.5:1", label, got)
			}
			if got := contrast(p.InkMuted, p.Paper); got < 4.5 {
				t.Errorf("%s: ink muted on paper = %.2f:1, below 4.5:1", label, got)
			}
			if got := contrast(p.OnAccent, p.Accent); got < 4.5 {
				t.Errorf("%s: on accent = %.2f:1, below 4.5:1", label, got)
			}
			if got := contrast(p.Accent, p.Paper); got < 4.0 {
				t.Errorf("%s: accent on paper = %.2f:1, below 4.0:1", label, got)
			}
			if contrast(p.Shell, p.Paper) < 1.04 {
				t.Errorf("%s: shell and paper are too close (%.3f)", label, contrast(p.Shell, p.Paper))
			}
			if contrast(p.Paper, p.Sheet) < 1.02 {
				t.Errorf("%s: paper and sheet are too close (%.3f)", label, contrast(p.Paper, p.Sheet))
			}
			if contrast(p.Paper, p.Field) < 1.02 {
				t.Errorf("%s: paper and field are too close (%.3f)", label, contrast(p.Paper, p.Field))
			}
		}
	}
}

// The elevation ladder has to grow with the level, or a popover would sit flatter than a
// resting card.
func TestElevationLadderGrows(t *testing.T) {
	p := Light()
	_, restingBlur, _ := Elevation(p, 0)
	_, raisedBlur, _ := Elevation(p, 1)
	_, overlayBlur, _ := Elevation(p, 2)
	if !(restingBlur < raisedBlur && raisedBlur < overlayBlur) {
		t.Fatalf("blur ladder = %v, %v, %v", restingBlur, raisedBlur, overlayBlur)
	}
	dy0, _, _ := Elevation(p, 0)
	dy1, _, _ := Elevation(p, 1)
	dy2, _, _ := Elevation(p, 2)
	if !(dy0 <= dy1 && dy1 <= dy2) {
		t.Fatalf("offset ladder = %v, %v, %v", dy0, dy1, dy2)
	}
}

// The spacing ladder is the 4 DIP grid the layout tests assume, and the radius ladder
// has to stay ordered from the mark to the pill.
func TestSpacingAndRadiusLadders(t *testing.T) {
	ladder := []float32{Space1, Space2, Space3, Space4, Space5, Space6, Space8, Space10, Space12}
	for index, value := range ladder {
		if value < 4 || math.Mod(float64(value), 4) != 0 {
			t.Fatalf("ladder entry %d is %v, off the 4 DIP grid", index, value)
		}
		if index > 0 && value <= ladder[index-1] {
			t.Fatalf("ladder entry %d is %v, not above %v", index, value, ladder[index-1])
		}
	}
	radii := []float32{RadiusMark, RadiusTight, RadiusControl, RadiusSheet, RadiusWindow, RadiusPill}
	for index := 1; index < len(radii); index++ {
		if radii[index] <= radii[index-1] {
			t.Fatalf("radius %d is %v, not above %v", index, radii[index], radii[index-1])
		}
	}
	for _, size := range []float32{TypeCaptionSize, TypeSmallSize, TypeBodySize, TypeTitleSize} {
		if size < 12 {
			t.Fatalf("type size %v is below the 12 DIP floor", size)
		}
	}
}

// For follows the theme, and ApplyTheme copies the palette into the stock controls so a
// drawn surface and a stock one cannot disagree.
func TestForAndApplyTheme(t *testing.T) {
	light := &ui.Theme{}
	dark := &ui.Theme{Dark: true}
	if For(light) != Light() {
		t.Fatal("a light theme did not resolve to the light palette")
	}
	if For(dark) != Dark() {
		t.Fatal("a dark theme did not resolve to the dark palette")
	}
	if For(nil) != Light() {
		t.Fatal("an absent theme did not resolve to the light palette")
	}
	target := &ui.Theme{}
	ApplyTheme(target, Dark())
	if target.Background != Dark().Shell || target.Text != Dark().Ink || target.Accent != Dark().Accent {
		t.Fatalf("ApplyTheme wrote %+v", target)
	}
}
