package design

import "github.com/egoist/mygo/ui"

// Cover art keeps its own ink. A shelf of covers is dark in both themes, so the tints and
// the text they carry do not follow the palette; they are tokens here because a page
// should not spell out colors, and because their contrast is measured by a test.
var (
	CoverInk      = ui.RGBA(255, 248, 243, 0.92)
	CoverInkMuted = ui.RGBA(255, 248, 243, 0.66)
	CoverEdge     = ui.RGBA(255, 255, 255, 0.12)
	CoverSpine    = ui.RGBA(0, 0, 0, 0.16)
	CoverCrease   = ui.RGBA(255, 255, 255, 0.10)
)

// The reader can be given a dark page of its own, whatever the app theme is, because a
// long session at night is a per-book decision rather than a theme. The pair is fixed ink
// on fixed paper and belongs to no palette, so it lives here with its contrast measured.
var (
	ReaderDarkPaper = ui.RGB(17, 17, 19)
	ReaderDarkInk   = ui.RGBA(238, 238, 238, 0.92)
)

// coverTints are the six two-stop gradients a cover can take, from an oxide red through
// green, indigo, plum, ochre and stone. The lighter stop of each is dark enough for the
// title ink to clear 4.5:1, which two earlier stops did not.
var coverTints = [][2]ui.Color{
	{ui.Hex("#7F3B2E"), ui.Hex("#9E5140")},
	{ui.Hex("#3B5147"), ui.Hex("#566B5D")},
	{ui.Hex("#33445A"), ui.Hex("#52657A")},
	{ui.Hex("#563A43"), ui.Hex("#76545D")},
	{ui.Hex("#6A5431"), ui.Hex("#7C6640")},
	{ui.Hex("#3F3A33"), ui.Hex("#5C554B")},
}

// CoverMarks is how many shelf marks a placeholder cover can carry. The caller supplies
// that many shapes; the iOS shelf avoids the title's first character for the same reason,
// because one glyph says nothing about the book and repeats across a shelf.
const CoverMarks = 4

// CoverGradient picks the two ends of a cover tint from a seed, which is the book id: a
// book keeps its cover across restarts while a shelf of books stays varied.
func CoverGradient(seed string) (top, bottom ui.Color) {
	pair := coverTints[coverHash(seed)%len(coverTints)]
	return pair[0], pair[1]
}

// CoverMark picks the shelf mark for the same seed. It salts the hash so the mark and the
// tint do not move together: without it two nearby ids would share both, and a pair of
// branch projects would become hard to tell apart.
func CoverMark(seed string) int {
	return coverHash(seed+"#mark") % CoverMarks
}

func coverHash(seed string) int {
	sum := 0
	for _, r := range seed {
		sum += int(r)
	}
	return sum
}
