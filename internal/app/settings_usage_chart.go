package app

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

const (
	// The cache ring follows Trama's breakdown: a thick ring with an inner
	// radius of 0.64 of the outer one and the hit rate in the opening.
	cacheRingSize  float32 = 112
	cacheRingInset float32 = 4
	cacheRingInner float32 = 0.64
	// The turn chart keeps three scale lines (ceiling, midpoint, zero) legible
	// without making the card taller than one screen.
	turnChartHeight float32 = 136
	turnPlotInset   float32 = Space2
)

// cacheHitColor is the one token the cache bars, ring and legend use for hits.
// It uses ChartContext (emerald/teal) to match Trama's Chart.cached semantics.
func cacheHitColor(p palette) style.Color { return p.ChartContext }

// drawCacheRing paints the hit and miss shares as a donut with a 0.64 inner
// radius. The round caps and the seam keep the two slices visibly apart.
func drawCacheRing(painter *ui.Painter, r ui.Rect, p palette, hitShare float32) {
	outer := min(r.W, r.H)/2 - cacheRingInset
	if outer <= 0 {
		return
	}
	inner := outer * cacheRingInner
	width := outer - inner
	radius := (outer + inner) / 2
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	hitShare = min(max(hitShare, 0), 1)

	var ring ui.Path
	ringPath(&ring, cx, cy, radius)
	switch {
	case hitShare >= 1:
		painter.StrokePath(&ring, width, cacheHitColor(p))
		return
	case hitShare <= 0:
		painter.StrokePath(&ring, width, p.ChartInput)
		return
	}
	// A seam of about three degrees leaves the rounded caps apart.
	const seam float32 = 0.008
	var slice ui.Path
	ringPath(&slice, cx, cy, radius)
	start, end := seam/2, hitShare-seam/2
	if end <= start {
		start, end = 0, hitShare
	}
	slice.Trim(start, end)
	painter.StrokePath(&slice, width, cacheHitColor(p))

	slice = ui.Path{}
	ringPath(&slice, cx, cy, radius)
	start, end = hitShare+seam/2, 1-seam/2
	if end <= start {
		start, end = hitShare, 1
	}
	slice.Trim(start, end)
	painter.StrokePath(&slice, width, p.ChartInput)
}

// ringPath adds a full circle from twelve o'clock clockwise, so a trimmed
// share reads from the top like a clock face.
func ringPath(path *ui.Path, cx, cy, r float32) {
	const kappa = 0.5522847498
	k := r * kappa
	path.MoveTo(cx, cy-r).
		CubeTo(cx+k, cy-r, cx+r, cy-k, cx+r, cy).
		CubeTo(cx+r, cy+k, cx+k, cy+r, cx, cy+r).
		CubeTo(cx-k, cy+r, cx-r, cy+k, cx-r, cy).
		CubeTo(cx-r, cy-k, cx-k, cy-r, cx, cy-r).
		Close()
}

// turnBar is one reply on the chart: the prose it wrote and the thinking it did.
type turnBar struct {
	body      int
	reasoning int
}

// sessionTurnUsage estimates what each reply in the open conversation asked
// for. The archive keeps no token counts per turn, so the figures come from the
// same estimator the transcript footer uses; the card says 估算 rather than
// presenting them as billed numbers. The card shows at most 16 bars, so the
// scan walks backwards and stops at 16 instead of estimating the whole
// conversation on every frame.
func sessionTurnUsage(s *Session) []turnBar {
	const most = 16
	start := min(max(s.usageFloor, 0), len(s.Payload.Messages))
	bars := make([]turnBar, 0, most)
	for i := len(s.Payload.Messages) - 1; i >= start && len(bars) < most; i-- {
		message := &s.Payload.Messages[i]
		if message.Role != models.RoleAssistant {
			continue
		}
		streaming := s.Streaming && s.StreamingMessageID == message.ID
		entry := bufferedMessageTokens(s, message, streaming)
		bar := turnBar{body: entry.bodyTokens, reasoning: entry.reasoningTokens}
		if bar.body+bar.reasoning <= 0 {
			continue
		}
		bars = append(bars, bar)
	}
	slices.Reverse(bars)
	return bars
}

func turnUsageTotal(bars []turnBar) int { return turnUsageSum(bars, false) + turnUsageSum(bars, true) }

func turnUsageSum(bars []turnBar, reasoning bool) int {
	total := 0
	for _, bar := range bars {
		if reasoning {
			total += bar.reasoning
			continue
		}
		total += bar.body
	}
	return total
}

// turnUsageCeiling rounds the tallest turn up to a readable scale with an even
// midpoint, so the three horizontal rules carry clean values.
func turnUsageCeiling(bars []turnBar) int {
	most := 0
	for _, bar := range bars {
		if v := bar.body + bar.reasoning; v > most {
			most = v
		}
	}
	if most <= 0 {
		return 2
	}
	scale := 1
	for scale*10 <= most {
		scale *= 10
	}
	ceiling := scale * 10
	for _, step := range []int{1, 2, 4, 5, 10} {
		if candidate := step * scale; candidate >= most {
			ceiling = candidate
			break
		}
	}
	if ceiling%2 != 0 {
		ceiling++
	}
	return ceiling
}

func turnAxisCount(count int) string {
	switch {
	case count <= 0:
		return "0"
	case count >= 10000:
		return formatCount(count)
	case count >= 1000:
		if count%1000 == 0 {
			return fmt.Sprintf("%dk", count/1000)
		}
		return fmt.Sprintf("%.1fk", float64(count)/1000)
	default:
		return fmt.Sprintf("%d", count)
	}
}

func turnAxisTicks(count int) []string {
	switch {
	case count <= 0:
		return nil
	case count == 1:
		return []string{"1"}
	case count == 2:
		return []string{"1", "2"}
	default:
		return []string{"1", fmt.Sprintf("%d", 1+(count-1)/2), fmt.Sprintf("%d", count)}
	}
}

func turnBarLayout(width float32, count int) (gap, barWidth float32) {
	if count <= 0 || width <= 0 {
		return 0, 0
	}
	gap = Space1
	barWidth = (width - gap*float32(count-1)) / float32(count)
	if barWidth < 2 {
		gap = 1
		barWidth = (width - gap*float32(count-1)) / float32(count)
	}
	if barWidth < 1 {
		barWidth = 1
	}
	return gap, barWidth
}

func turnBarAt(x, width float32, count int) int {
	if count <= 0 || width <= 0 || x < 0 || x > width {
		return -1
	}
	gap, barWidth := turnBarLayout(width, count)
	step := barWidth + gap
	if step <= 0 {
		return -1
	}
	return min(max(int((x+gap/2)/step), 0), count-1)
}

func paintTurnUsagePlot(painter *ui.Painter, r ui.Rect, bars []turnBar, ceiling, hovered int, p palette) {
	if len(bars) == 0 || ceiling <= 0 || r.W <= 0 {
		return
	}
	top := r.Y + turnPlotInset
	bottom := r.Y + r.H - turnPlotInset
	height := bottom - top
	if height <= 0 {
		return
	}
	grid := p.RuleFaint
	painter.Line(r.X, top, r.X+r.W, top, 1, grid)
	painter.Line(r.X, top+height/2, r.X+r.W, top+height/2, 1, grid)
	painter.Line(r.X, bottom, r.X+r.W, bottom, 1, p.Rule)

	gap, width := turnBarLayout(r.W, len(bars))
	capRadius := min(RadiusMark, width/2)
	radii := [4]float32{capRadius, capRadius, 0, 0}
	for i, bar := range bars {
		if bar.body+bar.reasoning <= 0 {
			continue
		}
		x := r.X + float32(i)*(width+gap)
		bodyColor, reasonColor := p.ChartOutput, p.ChartInput
		if hovered >= 0 && hovered != i {
			bodyColor, reasonColor = bodyColor.Alpha(0.32), reasonColor.Alpha(0.32)
		}
		bodyH := height * float32(bar.body) / float32(ceiling)
		reasonH := height * float32(bar.reasoning) / float32(ceiling)
		stackGap := float32(0)
		if bodyH > 2 && reasonH > 2 {
			stackGap = 2
		}
		bodyTop := bottom - bodyH
		if bodyH > 0 {
			painter.FillRadii(ui.Rect{X: x, Y: bodyTop, W: width, H: bodyH}, radii, bodyColor)
		}
		if reasonH > 0 {
			painter.FillRadii(ui.Rect{X: x, Y: bodyTop - stackGap - reasonH, W: width, H: reasonH}, radii, reasonColor)
		}
	}
}
