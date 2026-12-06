package design

import (
	"encoding/hex"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// compositeOver draws a translucent ink over an opaque background, which is what the
// cover caption actually does.
func compositeOver(ink, background ui.Color) ui.Color {
	alpha := float64(ink.A) / 255
	mix := func(foreground, behind uint8) uint8 {
		return uint8(math.Round(alpha*float64(foreground) + (1-alpha)*float64(behind)))
	}
	return ui.RGB(mix(ink.R, background.R), mix(ink.G, background.G), mix(ink.B, background.B))
}

// A cover is chosen from a book id, so one book keeps its cover and two books usually do
// not share one. Both properties are what the shelf depends on.
func TestCoverGradientIsStableAndVaried(t *testing.T) {
	top, bottom := CoverGradient("book-1")
	againTop, againBottom := CoverGradient("book-1")
	if top != againTop || bottom != againBottom {
		t.Fatal("the same id produced two different covers")
	}
	seen := map[[2]ui.Color]bool{}
	for index := 0; index < 60; index++ {
		seed := "book-" + hex.EncodeToString([]byte{byte(index)})
		first, second := CoverGradient(seed)
		seen[[2]ui.Color{first, second}] = true
	}
	if len(seen) != len(coverTints) {
		t.Fatalf("%d of %d tints are reachable", len(seen), len(coverTints))
	}
}

// The caption sits at the light end of every tint, so it has to stay readable on all of
// them; the alpha is part of the color, not an afterthought.
func TestCoverInkStaysReadableOnEveryTint(t *testing.T) {
	for index, tint := range coverTints {
		for _, background := range tint {
			ink := compositeOver(CoverInk, background)
			muted := compositeOver(CoverInkMuted, background)
			if got := contrast(ink, background); got < 4.5 {
				t.Errorf("tint %d: the title ink is %.2f:1", index, got)
			}
			if got := contrast(muted, background); got < 3.2 {
				t.Errorf("tint %d: the caption ink is %.2f:1", index, got)
			}
		}
	}
}

// The reader's dark page is chosen per book rather than by the theme, so its ink is
// measured against its own paper rather than against the palette.
func TestReaderDarkPageInkStaysReadable(t *testing.T) {
	ink := compositeOver(ReaderDarkInk, ReaderDarkPaper)
	if got := contrast(ink, ReaderDarkPaper); got < 10 {
		t.Fatalf("the reader ink is %.2f:1 on its dark page", got)
	}
}
