package app

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// The type scale is 12, 13, 14, 16, 20 and 28. Six steps cover the product,
// and no UI text sits below the 12 pt caption floor. A literal size outside it
// is how a page drifts away from the scale one line at a time, so this walks
// the package source and fails on any literal that is not on the ladder; named
// sizes and computed ones are what the pages are meant to use.
func TestFontSizesStayOnTheTypeScale(t *testing.T) {
	allowed := map[string]bool{"12": true, "13": true, "14": true, "16": true, "20": true, "28": true}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	offenders := make([]string, 0)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		source, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, call := range fontSizeLiterals(string(source)) {
			if !allowed[call] {
				offenders = append(offenders, name+" FontSize("+call+")")
			}
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("font sizes off the type scale: %s", strings.Join(offenders, ", "))
	}
}

// fontSizeLiterals returns the literal arguments of FontSize calls. A chained call split
// across lines is joined first, the same way the spacing check does it.
func fontSizeLiterals(source string) []string {
	text := joinChainedCalls(source)
	values := make([]string, 0)
	for call := range strings.SplitSeq(text, ".FontSize(") {
		before, _, ok := strings.Cut(call, ")")
		if !ok {
			continue
		}
		argument := strings.TrimSpace(before)
		if _, err := strconv.Atoi(argument); err == nil {
			values = append(values, argument)
		}
	}
	return values
}

// TestFluidTitleSizesCarryNoSeam covers the widths Windows actually produces:
// 1920x1080 at 100, 125 and 150 percent, the 1440 design width and a wide
// desktop window. The title must grow monotonically and never step by more
// than half a point, so resizing across the former 1280 breakpoint is quiet.
func TestFluidTitleSizesCarryNoSeam(t *testing.T) {
	cases := []struct {
		width float32
		want  float32
	}{
		{960, 24},
		{1200, 24},
		{1260, 25},
		{1280, 25.5},
		{1360, 26.5},
		{1440, 28},
		{1680, 28},
		{1920, 28},
	}
	for _, tc := range cases {
		if got := fluidSize(tc.width, titleCompactWidth, titleWideWidth, 24, 28); got != tc.want {
			t.Fatalf("page title at %.0f DIP = %.2f, want %.2f", tc.width, got, tc.want)
		}
	}

	for _, band := range []struct {
		min, max float32
	}{
		{24, 28},
		{20, 22},
	} {
		prev := fluidSize(640, titleCompactWidth, titleWideWidth, band.min, band.max)
		for width := float32(641); width <= 2560; width++ {
			got := fluidSize(width, titleCompactWidth, titleWideWidth, band.min, band.max)
			if got < prev {
				t.Fatalf("size shrank from %.2f to %.2f at %.0f DIP", prev, got, width)
			}
			if got-prev > 0.5 {
				t.Fatalf("size jumped %.2f points at %.0f DIP", got-prev, width)
			}
			prev = got
		}
	}
}

func TestChapterTitleScale(t *testing.T) {
	if ChapterTitleSize != 20 {
		t.Fatalf("ChapterTitleSize = %.1f, want 20", ChapterTitleSize)
	}
	if TypeSubtitleSize != 20 {
		t.Fatalf("TypeSubtitleSize = %.1f, want 20", TypeSubtitleSize)
	}
	if ChapterTitleLine != 1.25 {
		t.Fatalf("ChapterTitleLine = %.2f, want 1.25", ChapterTitleLine)
	}
	if TypeSubtitleLine != 1.25 {
		t.Fatalf("TypeSubtitleLine = %.2f, want 1.25", TypeSubtitleLine)
	}
}

// The layout rhythm is a 4 DIP grid: every padding and gap of 4 or more is a
// multiple of 4, which is why the spacing ladder runs 4, 8, 12, 16, 20, 24, 32, 40,
// 48. Values of 1 to 3 stay allowed because they are hairlines and optical nudges
// between two text baselines, not rhythm. The check walks the package source so a
// literal that slips back in fails here rather than at review time.
func TestSpacingLiteralsStayOnTheGrid(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	offenders := make([]string, 0)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		source, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, call := range spacingCalls(source) {
			for _, value := range call.values {
				if value >= 4 && value%4 != 0 {
					offenders = append(offenders, name+" "+call.method+"("+strconv.Itoa(value)+")")
				}
			}
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("spacing off the 4 DIP grid: %s", strings.Join(offenders, ", "))
	}
}

type spacingCall struct {
	method string
	values []int
}

// joinChainedCalls removes the whitespace between a trailing dot and the call that
// continues the chain on the next line.
func joinChainedCalls(source string) string {
	var builder strings.Builder
	builder.Grow(len(source))
	for i := 0; i < len(source); i++ {
		if source[i] != '.' {
			builder.WriteByte(source[i])
			continue
		}
		builder.WriteByte('.')
		for i+1 < len(source) && (source[i+1] == ' ' || source[i+1] == '\t' || source[i+1] == '\n' || source[i+1] == '\r') {
			i++
		}
	}
	return builder.String()
}

// spacingCalls reads the literal arguments of Padding, Spacer and Gap without being
// confused by tokens or by numbers elsewhere on the line. A chained call split across
// lines, where the previous line ends with the dot, is joined first: without that the
// scanner would miss every literal written as `\t\tGap(10)` on its own line.
func spacingCalls(source []byte) []spacingCall {
	text := joinChainedCalls(string(source))
	calls := make([]spacingCall, 0)
	for _, method := range []string{"Padding", "Spacer", "Gap"} {
		needle := "." + method + "("
		offset := 0
		for {
			index := strings.Index(text[offset:], needle)
			if index < 0 {
				break
			}
			index += offset
			offset = index + len(needle)
			rest := text[offset:]
			before, _, ok := strings.Cut(rest, ")")
			if !ok {
				break
			}
			args := before
			if strings.TrimSpace(args) == "" {
				continue
			}
			values := make([]int, 0, 4)
			for part := range strings.SplitSeq(args, ",") {
				value, err := strconv.Atoi(strings.TrimSpace(part))
				if err != nil {
					continue
				}
				values = append(values, value)
			}
			if len(values) > 0 {
				calls = append(calls, spacingCall{method: method, values: values})
			}
		}
	}
	return calls
}

// Every line height comes from the type scale, so a page cannot quietly pick its own
// leading and drift away from the body band the reader uses.
func TestLineHeightsComeFromTheScale(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	offenders := make([]string, 0)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		source, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, call := range lineHeightLiterals(string(source)) {
			offenders = append(offenders, name+" LineHeight("+call+")")
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("literal line heights, use the type scale instead: %s", strings.Join(offenders, ", "))
	}
}

// lineHeightLiterals returns the literal arguments of LineHeight calls, with chained calls
// joined first so a call written on its own line is seen.
func lineHeightLiterals(source string) []string {
	text := joinChainedCalls(source)
	values := make([]string, 0)
	for call := range strings.SplitSeq(text, ".LineHeight(") {
		before, _, ok := strings.Cut(call, ")")
		if !ok {
			continue
		}
		argument := strings.TrimSpace(before)
		if _, err := strconv.ParseFloat(argument, 64); err == nil {
			values = append(values, argument)
		}
	}
	return values
}

func TestBodyTypographySharedAcrossProseSurfaces(t *testing.T) {
	a := newTestApp(t)
	a.settings.ReaderDisplayFontSize = 16
	a.settings.ReaderDisplayLineHeight = 1.8
	a.settings.ReaderDisplayParagraphGap = 10
	a.settings.ReaderFont = models.ReaderFontSerif

	typography := a.bodyTypography()
	if typography.Font != models.ReaderFontSerif ||
		typography.FontFamily != a.readerFontFamily() ||
		typography.FontSize != 16 ||
		typography.LineHeight != 1.8 ||
		typography.ParagraphGap != 10 {
		t.Fatalf("shared typography = %+v", typography)
	}

	look := bodyEditorLookFor(typography, nil)
	if look.font != typography.FontFamily || look.size != 16 ||
		look.lineHeight != 1.8 || look.paragraphGap != 10 {
		t.Fatalf("manuscript look = %+v", look)
	}

	theme := a.writer.chatMarkdownTheme(ui.LightTheme())
	if theme.Font != typography.FontFamily || theme.FontSize != 16 ||
		math.Abs(float64(theme.LineHeight-1.8)) > 0.001 ||
		math.Abs(float64(theme.BlockSpacing-10.0/16.0)) > 0.001 {
		t.Fatalf("markdown theme = font %q / size %.1f / line %.2f / block %.4f",
			theme.Font, theme.FontSize, theme.LineHeight, theme.BlockSpacing)
	}
}
