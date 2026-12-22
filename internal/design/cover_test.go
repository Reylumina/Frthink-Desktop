package design

import (
	"encoding/hex"
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
)

// compositeOver draws a translucent ink over an opaque background, which is what the
// cover caption actually does.
func compositeOver(ink, background s.Color) s.Color {
	alpha := float64(ink.A) / 255
	mix := func(foreground, behind uint8) uint8 {
		return uint8(math.Round(alpha*float64(foreground) + (1-alpha)*float64(behind)))
	}
	return s.RGB(mix(ink.R, background.R), mix(ink.G, background.G), mix(ink.B, background.B))
}

// The reader's dark page is chosen per book rather than by the theme, so its ink is
// measured against its own paper rather than against the palette.
func TestReaderDarkPageInkStaysReadable(t *testing.T) {
	ink := compositeOver(ReaderDarkInk, ReaderDarkPaper)
	if got := contrast(ink, ReaderDarkPaper); got < 10 {
		t.Fatalf("the reader ink is %.2f:1 on its dark page", got)
	}
}

// The reader's toolbar and footer use the active family's dark palette while
// the night paper is open. Every family's muted inks must clear the 4.5:1
// text floor on that fixed paper.
func TestReaderDarkPageChromeTokensStayReadable(t *testing.T) {
	for _, name := range ThemeNames() {
		p := PaletteFor(name, true)
		for label, color := range map[string]s.Color{
			"InkMuted":    p.InkMuted,
			"InkTertiary": p.InkTertiary,
		} {
			got := contrast(compositeOver(color, ReaderDarkPaper), ReaderDarkPaper)
			if got < 4.5 {
				t.Errorf("%s %s on reader dark paper is %.2f:1", name, label, got)
			}
		}
	}
}

// Every theme, light and dark, has to keep a cover title readable on both stops of every
// hue a book can draw.
func TestCoverStyleInkIsReadableInEveryTheme(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, name := range ThemeNames() {
			p := PaletteFor(name, dark)
			for index := range 8 {
				seed := "book-" + hex.EncodeToString([]byte{byte(index)})
				top, bottom, ink, _ := CoverStyle(p, CoverHue(seed, nil))
				for _, stop := range []s.Color{top, bottom} {
					if got := contrast(ink, stop); got < 4.5 {
						t.Errorf("%s dark=%v seed %d: title ink is %.2f:1", name, dark, index, got)
					}
				}
			}
		}
	}
}

// Books on one shelf must not share a color, and the usual three or four books must be
// easy to tell apart.
func TestCoverHueKeepsShelfBooksApart(t *testing.T) {
	ids := []string{"e4f85ef4-1782-40ad-aa2d-ae66ff613b61", "0a1b2c3d-1111-2222-3333-444455556666", "ffeeddcc-9999-8888-7777-666655554444", "12345678-aaaa-bbbb-cccc-ddddeeeeffff"}
	hues := make([]float64, len(ids))
	for index, id := range ids {
		hues[index] = CoverHue(id, ids)
		if again := CoverHue(id, ids); again != hues[index] {
			t.Fatalf("%s changed hue between calls", id)
		}
	}
	for first := range hues {
		for second := first + 1; second < len(hues); second++ {
			gap := math.Abs(hues[first] - hues[second])
			if gap > 180 {
				gap = 360 - gap
			}
			if gap < 40 {
				t.Errorf("books %d and %d are %.0f degrees apart", first, second, gap)
			}
		}
	}
}

func TestCoverHuesMatchesSingleHelper(t *testing.T) {
	ids := []string{
		"e4f85ef4-1782-40ad-aa2d-ae66ff613b61",
		"0a1b2c3d-1111-2222-3333-444455556666",
		"ffeeddcc-9999-8888-7777-666655554444",
		"12345678-aaaa-bbbb-cccc-ddddeeeeffff",
		"duplicate-id",
		"duplicate-id",
	}
	hues := CoverHues(ids)
	if len(hues) != 5 {
		t.Fatalf("CoverHues returned %d entries, want 5", len(hues))
	}
	for _, id := range ids {
		want := CoverHue(id, []string{
			"e4f85ef4-1782-40ad-aa2d-ae66ff613b61",
			"0a1b2c3d-1111-2222-3333-444455556666",
			"ffeeddcc-9999-8888-7777-666655554444",
			"12345678-aaaa-bbbb-cccc-ddddeeeeffff",
			"duplicate-id",
		})
		if got := hues[id]; got != want {
			t.Fatalf("CoverHues[%q] = %v, want %v", id, got, want)
		}
	}
}
