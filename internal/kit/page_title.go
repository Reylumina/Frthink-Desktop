package kit

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

const (
	pageTitleCompactWidth float32 = 1200
	pageTitleWideWidth    float32 = 1440
)

func fluidSize(width, minWidth, maxWidth, minSize, maxSize float32) float32 {
	if width <= minWidth {
		return minSize
	}
	if width >= maxWidth {
		return maxSize
	}
	t := (width - minWidth) / (maxWidth - minWidth)
	size := minSize + (maxSize-minSize)*t
	return float32(math.Round(float64(size)*2)) / 2
}

// PageTitleSizeStyle returns the shared responsive page-title size.
func PageTitleSizeStyle(c *ui.Context) s.Attr {
	return SizeStyle(c, func(size ui.Size) s.Attr {
		return s.FontSize(fluidSize(
			size.Width,
			pageTitleCompactWidth,
			pageTitleWideWidth,
			24,
			design.TypeTitleSize,
		))
	})
}
