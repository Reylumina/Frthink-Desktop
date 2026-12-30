package writerview

import (
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

// RailHitWidth is the clickable width of one anchor node. A dot is 3 to 6 DIP
// across, but desktop hit areas are at least 32 DIP, so the cell takes the
// full gutter and the dot stays aligned to the edge.
const RailHitWidth float32 = 32

// RailItem is one rendered anchor node on the prompt rail.
type RailItem struct {
	Row     int
	Preview string
	Active  bool
}

// RailProps configures the pure prompt anchor rail view.
type RailProps struct {
	Items        []RailItem
	BandHeight   func(paneHeight float32) float32
	ActiveMotion style.Attr
	PressMotion  style.Attr
	OnPointer    func(row int, ev ui.PointerEvent, nodeHeight float32)
	OnClick      func(row int)
}

// Rail renders the vertical anchor rail of faint dots along the transcript edge
// with the active turn stretched into an accent pill.
func Rail(props RailProps) {
	if len(props.Items) < 2 {
		return
	}
	ctx := ui.Current()
	rail := ui.Column().Style(
		style.Position(style.Absolute),
		style.Top(0),
		style.Bottom(0),
		style.Right(design.Space1),
		style.Width(RailHitWidth),
		style.Justify(style.Center),
	)
	rail.Children(func() {
		ui.Column().Style(
			style.Width(RailHitWidth),
			style.Dynamic(func() style.Attr {
				return style.Height(props.BandHeight(ctx.Size().Get().Height))
			}),
		).Children(func() {
			ui.For(props.Items, func(item RailItem) int { return item.Row }, func(item RailItem) {
				railNode(ctx, props, item)
			})
		})
	})
}

func railNode(ctx *ui.Context, props RailProps, item RailItem) {
	cell := kit.Clickable().Key("rail-node:"+strconv.Itoa(item.Row)).Label(item.Preview).Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinWidth(RailHitWidth),
		style.Justify(style.Center),
		style.Align(style.End),
		style.Padding(0, design.Space1),
		style.Background(style.Transparent),
		style.BorderWidth(0),
		style.BorderColor(style.Transparent),
	)
	cell.Children(func() {
		if item.Active {
			ui.Box().Key("rail-active-pill").Style(
				style.Width(4),
				style.Height(16),
				style.Radius(2),
				props.ActiveMotion,
				style.Dynamic(func() style.Attr {
					p := design.For(ctx.Theme())
					return style.Of(
						style.Background(p.Accent),
						style.GroupHover(style.Background(p.AccentHover)),
						style.GroupPressed(style.Scale(0.88)),
					)
				}),
			)
			return
		}
		ui.Box().Style(
			style.Width(4),
			style.Height(4),
			style.Radius(2),
			props.PressMotion,
			style.Dynamic(func() style.Attr {
				p := design.For(ctx.Theme())
				return style.Of(
					style.Background(p.InkTertiary.Alpha(0.38)),
					style.GroupHover(style.Background(p.Ink), style.Scale(1.45)),
					style.GroupPressed(style.Scale(0.85)),
				)
			}),
		)
	})
	cell.Tooltip(item.Preview)
	if props.OnPointer != nil {
		cell.OnPointer(func(ev ui.PointerEvent) {
			band := props.BandHeight(ctx.Size().Peek().Height)
			nodeHeight := band / float32(len(props.Items))
			props.OnPointer(item.Row, ev, nodeHeight)
		})
	}
	if props.OnClick != nil {
		cell.OnClick(func() {
			props.OnClick(item.Row)
		})
	}
}
