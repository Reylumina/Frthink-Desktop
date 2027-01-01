package readerview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

type baselineDarkThemeCase struct {
	name   string
	source func() *ui.Theme
}

func TestBaselineDarkThemeConversion(t *testing.T) {
	cases := []baselineDarkThemeCase{
		{name: "nil", source: func() *ui.Theme { return nil }},
		{name: "light", source: ui.LightTheme},
		{name: "dark", source: ui.DarkTheme},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testBaselineDarkThemeCase(t, tc)
		})
	}
}

func testBaselineDarkThemeCase(t *testing.T, tc baselineDarkThemeCase) {
	t.Helper()
	source := tc.source()
	if source == nil {
		assertBaselineNilDarkTheme(t)
		return
	}
	assertBaselineDarkThemeConversion(t, source)
}

func assertBaselineNilDarkTheme(t *testing.T) {
	t.Helper()
	if got := DarkTheme(nil); got != nil {
		t.Fatalf("DarkTheme(nil) = %#v, want nil", got)
	}
}

func assertBaselineDarkThemeConversion(t *testing.T, source *ui.Theme) {
	t.Helper()
	originalDark := source.Dark
	originalBackground := source.Background
	originalText := source.Text
	got := DarkTheme(source)
	if got == nil {
		t.Fatal("DarkTheme returned nil")
	}
	if source.Dark != originalDark ||
		source.Background != originalBackground ||
		source.Text != originalText {
		t.Fatal("DarkTheme mutated its input theme")
	}
	assertBaselineDarkThemePalette(t, got)
}

func assertBaselineDarkThemePalette(t *testing.T, got *ui.Theme) {
	t.Helper()
	palette := design.For(got)
	if !got.Dark {
		t.Fatal("dark theme has Dark=false")
	}
	if got.Background != design.ReaderDarkPaper {
		t.Fatalf("background = %v, want %v", got.Background, design.ReaderDarkPaper)
	}
	if got.Text != design.ReaderDarkInk {
		t.Fatalf("text = %v, want %v", got.Text, design.ReaderDarkInk)
	}
	if got.Surface != palette.Paper ||
		got.Border != palette.Rule ||
		got.Accent != palette.Accent ||
		got.TextMuted != palette.InkMuted {
		t.Fatalf("dark theme palette was not applied: %+v", got)
	}
}

func TestBaselineReaderWidths(t *testing.T) {
	cases := []struct {
		name      string
		pageWidth float32
		narrow    bool
		fontSize  float64
		wantText  float32
		wantBand  float32
	}{
		{name: "narrow fluid", pageWidth: 400, narrow: true, fontSize: 17, wantText: 344, wantBand: 392},
		{name: "narrow minimum", pageWidth: 200, narrow: true, fontSize: 17, wantText: 260, wantBand: 308},
		{name: "wide measure", pageWidth: 1000, narrow: false, fontSize: 17, wantText: 782, wantBand: 830},
		{name: "default font", pageWidth: 1000, narrow: false, fontSize: 0, wantText: 782, wantBand: 830},
		{name: "small font", pageWidth: 1000, narrow: false, fontSize: 10, wantText: 460, wantBand: 508},
		{name: "narrow large font", pageWidth: 800, narrow: true, fontSize: 30, wantText: 744, wantBand: 792},
		{name: "wide cap", pageWidth: 1600, narrow: false, fontSize: 30, wantText: 1380, wantBand: 1428},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := TextWidth(tc.pageWidth, tc.narrow, tc.fontSize); got != tc.wantText {
				t.Fatalf("TextWidth(%v, %v, %v) = %v, want %v",
					tc.pageWidth, tc.narrow, tc.fontSize, got, tc.wantText)
			}
			if got := BandWidth(tc.pageWidth, tc.narrow, tc.fontSize); got != tc.wantBand {
				t.Fatalf("BandWidth(%v, %v, %v) = %v, want %v",
					tc.pageWidth, tc.narrow, tc.fontSize, got, tc.wantBand)
			}
		})
	}
}
