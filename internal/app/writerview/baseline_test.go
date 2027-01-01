package writerview

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/golden"

	"frthink/internal/design"
)

type baselineSheetRuleCase struct {
	name    string
	dark    bool
	palette design.Palette
}

func TestBaselineSheetRuleUsesSemanticPalette(t *testing.T) {
	cases := []baselineSheetRuleCase{
		{name: "light", dark: false, palette: design.Light()},
		{name: "dark", dark: true, palette: design.Dark()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testBaselineSheetRuleCase(t, tc)
		})
	}
}

func testBaselineSheetRuleCase(t *testing.T, tc baselineSheetRuleCase) {
	t.Helper()
	if err := golden.ResetTextFonts(); err != nil {
		t.Fatalf("reset text fonts: %v", err)
	}
	tt := ui.NewTesterWith(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Padding(8),
			style.Background(tc.palette.Paper),
		).Children(func() {
			SheetRule()
		})
	}, 96, 24, ui.TesterOptions{Dark: tc.dark})
	t.Cleanup(tt.Close)
	t.Cleanup(func() { assertBaselineNoUntrackedReads(t, tt) })
	tt.Frame()
	assertBaselineSheetRulePixels(t, tt, tc.palette)
}

func assertBaselineSheetRulePixels(t *testing.T, tt *ui.Tester, palette design.Palette) {
	t.Helper()
	img := tt.Image()
	background := baselineRGBA(palette.Paper)
	rule := baselineRGBA(palette.Rule)
	for x := 8; x < 88; x++ {
		if got := img.RGBAAt(x, 8); got != rule {
			t.Fatalf("rule pixel at (%d, 8) = %v, want %v", x, got, rule)
		}
	}
	if got := img.RGBAAt(4, 8); got != background {
		t.Fatalf("padding pixel = %v, want background %v", got, background)
	}
	if got := img.RGBAAt(48, 7); got != background {
		t.Fatalf("pixel above rule = %v, want background %v", got, background)
	}
	if got := img.RGBAAt(48, 9); got != background {
		t.Fatalf("pixel below rule = %v, want background %v", got, background)
	}
}

func baselineRGBA(c style.Color) color.RGBA {
	return color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}

func assertBaselineNoUntrackedReads(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Errorf("view body read signals outside bindings: %v", reads)
	}
}
