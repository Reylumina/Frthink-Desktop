// Package usagechart renders the usage page's visualizations: the KV cache
// donut, the per-turn stacked bar chart, the context meter and their empty
// state. It depends only on MyGo, the shared design tokens and the kit layer,
// so the application package supplies data without being imported here.
package usagechart

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

const (
	// CacheRingSize follows Trama's breakdown: a thick ring with an inner
	// radius of 0.64 of the outer one and the hit rate in the opening.
	CacheRingSize float32 = 112
	// CacheRingInset keeps the stroke inside the ring's square box.
	CacheRingInset float32 = 4
	// CacheRingInner is the inner radius as a share of the outer one.
	CacheRingInner float32 = 0.64
	// TurnChartHeight keeps three scale lines (ceiling, midpoint, zero)
	// legible without making the card taller than one screen.
	TurnChartHeight float32 = 136
	// TurnPlotInset pads the plot from the card's rule so the tallest bar
	// never touches the top grid line.
	TurnPlotInset float32 = design.Space2
)

// CacheHitColor is the one token the cache bars, ring and legend use for hits.
// It uses ChartContext (emerald/teal) to match Trama's Chart.cached semantics.
func CacheHitColor(p design.Palette) style.Color { return p.ChartContext }

// DrawCacheRing paints the hit and miss shares as a donut with a 0.64 inner
// radius. The round caps and the seam keep the two slices visibly apart.
func DrawCacheRing(painter *ui.Painter, r ui.Rect, p design.Palette, hitShare float32) {
	outer := min(r.W, r.H)/2 - CacheRingInset
	if outer <= 0 {
		return
	}
	inner := outer * CacheRingInner
	width := outer - inner
	radius := (outer + inner) / 2
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	hitShare = min(max(hitShare, 0), 1)

	var ring ui.Path
	ringPath(&ring, cx, cy, radius)
	switch {
	case hitShare >= 1:
		painter.StrokePath(&ring, width, CacheHitColor(p))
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
	painter.StrokePath(&slice, width, CacheHitColor(p))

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

// TurnBar is one reply on the chart: the prose it wrote and the thinking it
// did.
type TurnBar struct {
	Body      int
	Reasoning int
}

// TurnUsageTotal sums the prose and thinking tokens across every bar.
func TurnUsageTotal(bars []TurnBar) int { return TurnUsageSum(bars, false) + TurnUsageSum(bars, true) }

// TurnUsageSum totals one series across every bar, prose or thinking.
func TurnUsageSum(bars []TurnBar, reasoning bool) int {
	total := 0
	for _, bar := range bars {
		if reasoning {
			total += bar.Reasoning
			continue
		}
		total += bar.Body
	}
	return total
}

// TurnUsageCeiling rounds the tallest turn up to a readable scale with an even
// midpoint, so the three horizontal rules carry clean values.
func TurnUsageCeiling(bars []TurnBar) int {
	most := 0
	for _, bar := range bars {
		if v := bar.Body + bar.Reasoning; v > most {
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

// TurnAxisCount formats one vertical scale label.
func TurnAxisCount(count int) string {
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

// TurnAxisTicks returns the horizontal turn labels shown under the plot.
func TurnAxisTicks(count int) []string {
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

// TurnBarLayout returns the gap between bars and each bar's width for a plot
// of the given width and bar count.
func TurnBarLayout(width float32, count int) (gap, barWidth float32) {
	if count <= 0 || width <= 0 {
		return 0, 0
	}
	gap = design.Space1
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

// TurnBarAt maps a horizontal pointer position in the plot to a bar index, or
// -1 when the pointer is outside the plot.
func TurnBarAt(x, width float32, count int) int {
	if count <= 0 || width <= 0 || x < 0 || x > width {
		return -1
	}
	gap, barWidth := TurnBarLayout(width, count)
	step := barWidth + gap
	if step <= 0 {
		return -1
	}
	return min(max(int((x+gap/2)/step), 0), count-1)
}

// PaintTurnUsagePlot draws the three scale rules and each turn's stacked body
// and reasoning bars. A hovered index keeps that bar saturated and dims the
// rest so the readout under the pointer stands out.
func PaintTurnUsagePlot(painter *ui.Painter, r ui.Rect, bars []TurnBar, ceiling, hovered int, p design.Palette) {
	if len(bars) == 0 || ceiling <= 0 || r.W <= 0 {
		return
	}
	top := r.Y + TurnPlotInset
	bottom := r.Y + r.H - TurnPlotInset
	height := bottom - top
	if height <= 0 {
		return
	}
	grid := p.RuleFaint
	painter.Line(r.X, top, r.X+r.W, top, 1, grid)
	painter.Line(r.X, top+height/2, r.X+r.W, top+height/2, 1, grid)
	painter.Line(r.X, bottom, r.X+r.W, bottom, 1, p.Rule)

	gap, width := TurnBarLayout(r.W, len(bars))
	capRadius := min(design.RadiusMark, width/2)
	radii := [4]float32{capRadius, capRadius, 0, 0}
	for i, bar := range bars {
		if bar.Body+bar.Reasoning <= 0 {
			continue
		}
		x := r.X + float32(i)*(width+gap)
		bodyColor, reasonColor := p.ChartOutput, p.ChartInput
		if hovered >= 0 && hovered != i {
			bodyColor, reasonColor = bodyColor.Alpha(0.32), reasonColor.Alpha(0.32)
		}
		bodyH := height * float32(bar.Body) / float32(ceiling)
		reasonH := height * float32(bar.Reasoning) / float32(ceiling)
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

// EmptyState explains why the usage chart has nothing to draw yet.
func EmptyState(title, hint string) {
	kit.EmptyState(kit.IconStorage, title, hint, "", nil)
}

// CacheBreakdown renders the global cache split as Trama's breakdown does: the
// hit rate in the middle of a donut and the two shares as aligned legend rows.
func CacheBreakdown(hit, miss, requests, total int) {
	if total <= 0 {
		return
	}
	c := ui.Current()
	hitShare := float64(hit) / float64(total)
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(design.Space2),
	).Children(func() {
		ui.Text("KV Cache 命中 / 未命中").Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			style.Grow(1),
			style.MaxLines(1),
		)
		if requests > 0 {
			ui.Textf("%d 次请求", requests).Style(
				style.FontSize(design.TypeMicroSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
				style.FontFeatures("tnum"),
			)
		}
	})
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(design.Space4),
	).Children(func() {
		ui.Box().Style(
			style.Width(CacheRingSize),
			style.Height(CacheRingSize),
			style.NoShrink(true),
		).Children(func() {
			ui.Box().Style(kit.AbsoluteFillStyle).Draw(func(painter *ui.Painter, r ui.Rect) {
				DrawCacheRing(painter, r, design.For(painter.Theme()), float32(hitShare))
			})
			ui.Column().Style(
				kit.AbsoluteFillStyle,
				style.Align(style.Center),
				style.Justify(style.Center),
			).Children(func() {
				ui.Textf("%.0f%%", hitShare*100).Style(
					style.FontSize(design.TypeSubtitleSize),
					style.FontWeight(600),
					style.LineHeight(design.TypeTightLine),
					style.FontFeatures("tnum"),
					style.MaxLines(1),
				)
				ui.Text("缓存命中").Style(
					style.FontSize(design.TypeMicroSize),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
					style.MaxLines(1),
				)
			})
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(design.Space2)).Children(func() {
			cacheLegendRow(c, kit.DeskColor(c, CacheHitColor), "命中", hit, total)
			cacheLegendRow(c, kit.DeskColor(c, func(p design.Palette) style.Color { return p.ChartInput }), "未命中", miss, total)
		})
	})
}

// cacheLegendRow is one share of the cache ring: a dot, a label and a
// right-aligned tabular count over its percentage.
func cacheLegendRow(c *ui.Context, color func() style.Color, label string, count, total int) {
	share := float64(count) * 100 / float64(total)
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
		LegendDot(color, 8)
		ui.Text(label).Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			style.Grow(1),
			style.MaxLines(1),
		)
		ui.Column().Style(style.Gap(1), style.Align(style.End)).Children(func() {
			ui.Text(formatCount(count)).Style(
				style.FontSize(design.TypeSmallSize),
				style.FontWeight(600),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
				style.FontFeatures("tnum"),
				style.MaxLines(1),
			)
			ui.Textf("%.0f%%", share).Style(
				style.FontSize(design.TypeMicroSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
				style.FontFeatures("tnum"),
				style.MaxLines(1),
			)
		})
	})
}

// TurnUsageChart draws the conversation as a stacked column chart: prose at
// the base in the output color, the thinking that produced it above in the
// input color. The header turns into a readout under the pointer and the
// other bars dim, so one turn can be inspected without labels crowding the
// plot.
func TurnUsageChart(bars []TurnBar, total int) {
	if len(bars) == 0 {
		return
	}
	c := ui.Current()
	head := ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2))
	ceiling := TurnUsageCeiling(bars)
	hovered := ui.NewSignal(-1)

	ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(design.Space2)).Children(func() {
		ui.Column().Style(
			style.Width(design.Space10),
			style.Height(TurnChartHeight),
			style.Justify(style.SpaceBetween),
			style.Align(style.End),
		).Children(func() {
			ui.Text(TurnAxisCount(ceiling)).Style(
				style.FontSize(design.TypeMicroSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
				style.FontFeatures("tnum"),
			)
			ui.Text(TurnAxisCount(ceiling/2)).Style(
				style.FontSize(design.TypeMicroSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
				style.FontFeatures("tnum"),
			)
			ui.Text("0").Style(
				style.FontSize(design.TypeMicroSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
				style.FontFeatures("tnum"),
			)
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			plot := ui.Box().Style(style.Width(style.Fill), style.Height(TurnChartHeight))
			plot.Draw(func(painter *ui.Painter, r ui.Rect) {
				PaintTurnUsagePlot(painter, r, bars, ceiling, hovered.Peek(), design.For(painter.Theme()))
			})
			plot.OnPointerMove(func(x, _ float32) {
				w := plot.LayoutBounds().W
				if w > 0 {
					hovered.Set(TurnBarAt(x, w, len(bars)))
				}
			})
			plot.OnHover(func(in bool) {
				if !in {
					hovered.Set(-1)
				}
			})
			ui.Effect(func() {
				hovered.Get()
				plot.Repaint()
			})
			ui.Row().Style(
				style.Width(style.Fill),
				style.Align(style.Center),
				style.Justify(style.SpaceBetween),
			).Children(func() {
				for _, tick := range TurnAxisTicks(len(bars)) {
					ui.Text(tick).Style(
						style.FontSize(design.TypeMicroSize),
						style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
						style.FontFeatures("tnum"),
					)
				}
			})
		})
	})

	head.Children(func() {
		ui.Text(func() string {
			index := hovered.Get()
			if index >= 0 && index < len(bars) {
				bar := bars[index]
				return fmt.Sprintf("第 %d 轮 · 正文 %s · 思考 %s",
					index+1, formatCount(bar.Body), formatCount(bar.Reasoning))
			}
			return "本对话各轮输出（估算）"
		}).Style(
			style.FontSize(design.TypeCaptionSize),
			style.FontFeatures("tnum"),
			style.Grow(1),
			style.MaxLines(1),
			style.TextColor(func() style.Color {
				p := design.For(c.Theme())
				if index := hovered.Get(); index >= 0 && index < len(bars) {
					return p.Ink
				}
				return p.InkMuted
			}),
		)
		ui.Textf("%d 轮", len(bars)).Style(
			style.FontSize(design.TypeMicroSize),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
			style.FontFeatures("tnum"),
		)
	})

	body, thinking := TurnUsageSum(bars, false), TurnUsageSum(bars, true)
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		tokenLegend(kit.DeskColor(c, func(p design.Palette) style.Color { return p.ChartOutput }), "正文", body, total)
		tokenLegend(kit.DeskColor(c, func(p design.Palette) style.Color { return p.ChartInput }), "思考", thinking, total)
	})
}

// tokenLegend is one chip under the turn chart: the series color, its name,
// its estimated tokens and its share of the chart. Two equal chips share the
// row so the legend reads as a pair rather than a loose caption.
func tokenLegend(color func() style.Color, label string, value, total int) {
	c := ui.Current()
	share := 0
	if total > 0 {
		share = int(float64(value)*100/float64(total) + 0.5)
	}
	ui.Row().Style(
		style.Grow(1),
		style.MinWidth(0),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Padding(design.Space2, design.Space3),
		style.Radius(design.RadiusControl),
		style.Background(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Field })),
		style.BorderWidth(1),
		style.BorderColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.RuleFaint })),
	).Children(func() {
		LegendDot(color, 8)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
			ui.Text(label).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				style.MaxLines(1),
			)
			ui.Text(formatCount(value)).Style(
				style.FontSize(design.TypeUISize),
				style.FontWeight(600),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
				style.FontFeatures("tnum"),
				style.MaxLines(1),
			)
		})
		ui.Textf("%d%%", share).Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
			style.FontFeatures("tnum"),
		)
	})
}

// ContextMeter is the last request's context against the model's window. It
// turns the warning color past 90%, where the writer is close to trimming.
func ContextMeter(used, budget int) {
	if budget <= 0 {
		return
	}
	c := ui.Current()
	ratio := float64(used) / float64(budget)
	readout := kit.DeskColor(c, func(p design.Palette) style.Color {
		if ratio >= 0.9 {
			return p.Warning
		}
		return p.InkMuted
	})
	percent := int(min(max(ratio, 0), 1)*100 + 0.5)
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text("上下文占用").Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				style.Grow(1),
				style.MaxLines(1),
			)
			ui.Textf("%s / %s", formatCount(used), formatCount(budget)).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				style.FontFeatures("tnum"),
				style.MaxLines(1),
			)
			ui.Textf("%d%%", percent).Style(
				style.FontSize(design.TypeCaptionSize),
				style.FontWeight(600),
				style.TextColor(readout),
				style.FontFeatures("tnum"),
				style.MaxLines(1),
			)
		})
		ui.Dynamic(func() {
			p := design.For(c.Theme())
			levels := &ui.MeterLevels{
				Warning:       0.9 * float64(budget),
				Critical:      float64(budget),
				NormalColor:   p.ChartContext,
				WarningColor:  p.Warning,
				CriticalColor: p.Warning,
			}
			ui.Meter(float64(used), 0, float64(budget), levels).Label("上下文占用").Style(
				style.Width(style.Fill),
				style.Height(6),
				style.Radius(design.RadiusPill),
				style.Background(p.Rule),
			)
		})
	})
}

// LegendDot is the small colored dot keying a chart series or cache share.
func LegendDot(color func() style.Color, size float32) ui.Element {
	return ui.Box().Style(
		style.Width(size),
		style.Height(size),
		style.Radius(design.RadiusPill),
		style.Background(color),
		style.NoShrink(true),
	)
}

// formatCount abbreviates large token totals with the product's 万 unit so
// axis and legend labels stay one line.
func formatCount(n int) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1f 万", float64(n)/10000)
	}
	return fmt.Sprintf("%d", n)
}
