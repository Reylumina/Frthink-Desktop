package app

import "testing"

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
