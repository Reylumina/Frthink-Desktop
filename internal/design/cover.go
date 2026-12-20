package design

import (
	"math"
	"slices"

	"github.com/egoist/mygo/ui"
)

// The reader can be given a dark page of its own, whatever the app theme is, because a
// long session at night is a per-book decision rather than a theme. The pair is fixed ink
// on fixed paper and belongs to no palette, so it lives here with its contrast measured.
var (
	ReaderDarkPaper = ui.RGB(17, 17, 19)
	ReaderDarkInk   = ui.RGBA(238, 238, 238, 0.92)
)

// CoverStyle derives a placeholder cover from the active palette. The book id picks a hue
// anywhere on the wheel (FNV-1a, so near ids do not land on neighbouring hues), the hue is
// pulled toward the theme accent so every cover belongs to the theme, and the result is
// washed into the sheet color: soft by day, deep at night. The ink comes from the same hue
// pulled toward the palette ink until it clears 4.5:1 on both stops.
func CoverStyle(p Palette, hueDegrees float64) (top, bottom, ink, edge ui.Color) {
	// Restrained editorial cloth palette: lower chroma pulled closer to the
	// active theme accent so shelf covers read as one coherent book series.
	hue := hslColor(hueDegrees, 0.38, 0.44).Mix(p.Accent, 0.30)
	lo, hi := float32(0.12), float32(0.18)
	if relLuminance(p.Paper) < 0.5 {
		lo, hi = 0.18, 0.25
	}
	top, bottom = p.Sheet.Mix(hue, lo), p.Sheet.Mix(hue, hi)
	ink = p.Ink
	for t := float32(0.45); t <= 1.0; t += 0.05 {
		candidate := hue.Mix(p.Ink, t)
		ink = candidate
		if contrastRatio(candidate, top) >= 4.5 && contrastRatio(candidate, bottom) >= 4.5 {
			break
		}
	}
	return top, bottom, ink, ink.Alpha(0.18)
}

// hslColor converts a hue in degrees, saturation and lightness to an opaque color.
func hslColor(hue, saturation, lightness float64) ui.Color {
	chroma := (1 - math.Abs(2*lightness-1)) * saturation
	x := chroma * (1 - math.Abs(math.Mod(hue/60, 2)-1))
	m := lightness - chroma/2
	var r, g, b float64
	switch {
	case hue < 60:
		r, g, b = chroma, x, 0
	case hue < 120:
		r, g, b = x, chroma, 0
	case hue < 180:
		r, g, b = 0, chroma, x
	case hue < 240:
		r, g, b = 0, x, chroma
	case hue < 300:
		r, g, b = x, 0, chroma
	default:
		r, g, b = chroma, 0, x
	}
	return ui.RGB(uint8(math.Round((r+m)*255)), uint8(math.Round((g+m)*255)), uint8(math.Round((b+m)*255)))
}

func relLuminance(c ui.Color) float64 {
	channel := func(value uint8) float64 {
		normalized := float64(value) / 255
		if normalized <= 0.04045 {
			return normalized / 12.92
		}
		return math.Pow((normalized+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

func contrastRatio(a, b ui.Color) float64 {
	high, low := relLuminance(a), relLuminance(b)
	if low > high {
		high, low = low, high
	}
	return (high + 0.05) / (low + 0.05)
}

// CoverHue gives a book a hue on the wheel. Each id starts at its FNV-1a hash, and books are
// settled in id order: one that lands within 40 degrees of a hue already taken steps on by
// 40 until it is clear. Up to nine books therefore never share a color, and a book only
// moves when a neighbour collides with it, so adding a book rarely recolors the shelf.
func CoverHue(seed string, all []string) float64 {
	ids := append([]string(nil), all...)
	if !slices.Contains(ids, seed) {
		ids = append(ids, seed)
	}
	slices.Sort(ids)
	var taken []float64
	for _, id := range ids {
		hue := settleCoverHue(id, taken)
		if id == seed {
			return hue
		}
		taken = append(taken, hue)
	}
	return 0
}

// CoverHues settles every book hue once for a whole shelf, sorting ids once
// and returning the same hues as calling CoverHue per id.
func CoverHues(ids []string) map[string]float64 {
	unique := slices.Clone(ids)
	slices.Sort(unique)
	unique = slices.Compact(unique)
	out := make(map[string]float64, len(unique))
	taken := make([]float64, 0, len(unique))
	for _, id := range unique {
		hue := settleCoverHue(id, taken)
		taken = append(taken, hue)
		out[id] = hue
	}
	return out
}

func settleCoverHue(id string, taken []float64) float64 {
	hash := uint32(2166136261)
	for index := range len(id) {
		hash ^= uint32(id[index])
		hash *= 16777619
	}
	hue := float64(hash % 360)
	for range 9 {
		free := true
		for _, other := range taken {
			gap := math.Abs(hue - other)
			if gap > 180 {
				gap = 360 - gap
			}
			if gap < 40 {
				free = false
				break
			}
		}
		if free {
			break
		}
		hue = math.Mod(hue+40, 360)
	}
	return hue
}
