package kit

// Ported and rewritten from Onevra (MIT, https://github.com/oneo-me/onevra).

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// SplitOrientation selects how a SplitPane arranges its two panes.
type SplitOrientation int

const (
	// SplitHorizontal places the first pane left and the second right.
	SplitHorizontal SplitOrientation = iota
	// SplitVertical places the first pane above the second.
	SplitVertical
)

// SplitPaneOptions configures a ratio-driven split container.
type SplitPaneOptions struct {
	// Orientation defaults to SplitHorizontal.
	Orientation SplitOrientation
	// MinRatio and MaxRatio bound the first pane as a fraction from 0 to 1.
	// Zero uses 0.15 for the minimum and 0.85 for the maximum.
	MinRatio, MaxRatio float32
	// DividerLabel names the keyboard-focusable divider for assistive
	// technology. Empty uses "调整分栏".
	DividerLabel string
}

const splitPaneKeyboardStep float32 = 0.02

type splitPane struct {
	c          *ui.Context
	ratio      *ui.Signal[float32]
	firstPane  func()
	secondPane func()
	minRatio   float32
	maxRatio   float32
	vertical   bool
	label      string
	hovered    *ui.Signal[bool]
	dragging   *ui.Signal[bool]
	root       ui.Element
	handle     ui.Element
	dragRatio  float32
	dragStartX float32
	dragStartY float32
}

// SplitPane renders two clipped panes separated by a draggable hairline.
// ratio is the first pane's share in [0, 1] and is clamped to the configured
// bounds when the divider is dragged or moved with the keyboard. Arrow keys
// move the divider, while Home and End jump to the bounds.
func SplitPane(
	ratio *ui.Signal[float32],
	firstPane, secondPane func(),
	options ...SplitPaneOptions,
) ui.Element {
	if ratio == nil {
		panic("kit.SplitPane: ratio signal must not be nil")
	}
	var opts SplitPaneOptions
	if len(options) > 0 {
		opts = options[0]
	}
	minRatio, maxRatio := opts.MinRatio, opts.MaxRatio
	if minRatio == 0 {
		minRatio = 0.15
	}
	if maxRatio == 0 {
		maxRatio = 0.85
	}
	minRatio, maxRatio = clamp01(minRatio), clamp01(maxRatio)
	if minRatio > maxRatio {
		minRatio, maxRatio = maxRatio, minRatio
	}
	label := opts.DividerLabel
	if label == "" {
		label = "调整分栏"
	}
	sp := &splitPane{
		c:          ui.Current(),
		ratio:      ratio,
		firstPane:  firstPane,
		secondPane: secondPane,
		minRatio:   minRatio,
		maxRatio:   maxRatio,
		vertical:   opts.Orientation == SplitVertical,
		label:      label,
		hovered:    ui.NewSignal(false),
		dragging:   ui.NewSignal(false),
	}
	sp.build()
	return sp.root
}

func (sp *splitPane) build() {
	sp.root = ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.MinWidth(0),
		s.MinHeight(0),
		s.Align(s.Stretch),
		s.Direction(s.Horizontal),
	)
	if sp.vertical {
		sp.root.Style(s.Direction(s.Vertical))
	}
	sp.root.Children(func() {
		sp.buildPane(sp.reactiveRatio, sp.firstPane)
		sp.buildDivider()
		sp.buildPane(func() float32 { return 1 - sp.reactiveRatio() }, sp.secondPane)
	})
}

func (sp *splitPane) buildPane(grow func() float32, content func()) {
	pane := ui.Box().Style(
		s.MinWidth(0),
		s.MinHeight(0),
		s.Overflow(s.Clip),
		s.Grow(grow),
	)
	if sp.vertical {
		pane.Style(s.Width(s.Fill), s.Height(0))
	} else {
		pane.Style(s.Width(0), s.Height(s.Fill))
	}
	if content != nil {
		pane.Children(content)
	}
}

func (sp *splitPane) buildDivider() {
	divider := ui.Box().Style(
		s.NoShrink(true),
		s.ZIndex(1),
		s.Align(s.Center),
		s.Justify(s.Center),
	)
	if sp.vertical {
		divider.Style(s.Width(s.Fill), s.Height(1))
	} else {
		divider.Style(s.Width(1), s.Height(s.Fill))
	}
	divider.Children(sp.buildHandle)
}

func (sp *splitPane) buildHandle() {
	handle := ui.Box().
		Role(ui.RoleSplitter).
		Label(sp.label).
		Focusable().
		FocusRing(false).
		Orientation(splitterOrientation(sp.vertical)).
		Range(float64(sp.minRatio), float64(sp.maxRatio), func() float64 {
			return float64(sp.reactiveRatio())
		}).
		OnHover(func(in bool) { sp.hovered.Set(in) })
	sp.handle = handle
	if sp.vertical {
		handle.Style(
			s.Position(s.Absolute),
			s.Left(0),
			s.Right(0),
			s.Top(-4),
			s.Height(9),
			s.Cursor(s.CursorResizeNS),
			s.Background(s.Transparent),
			s.Align(s.Center),
			s.Justify(s.Center),
		)
	} else {
		handle.Style(
			s.Position(s.Absolute),
			s.Top(0),
			s.Bottom(0),
			s.Left(-4),
			s.Width(9),
			s.Cursor(s.CursorResizeEW),
			s.Background(s.Transparent),
			s.Align(s.Center),
			s.Justify(s.Center),
		)
	}
	handle.OnPointer(sp.onDividerPointer)
	handle.OnKey(sp.onDividerKey)
	handle.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if handle.FocusVisible() {
			p.FocusRing(r, design.RadiusTight)
		}
	})
	handle.Children(func() {
		line := ui.Box().Style(
			s.NoShrink(true),
			MotionHover,
			s.Background(DeskColor(sp.c, func(p design.Palette) s.Color {
				switch {
				case sp.dragging.Get():
					return p.Accent
				case sp.hovered.Get():
					return p.Accent.Alpha(0.55)
				default:
					return p.RuleStrong
				}
			})),
		)
		if sp.vertical {
			line.Style(s.Width(s.Fill), s.Height(1))
		} else {
			line.Style(s.Width(1), s.Height(s.Fill))
		}
	})
}

func (sp *splitPane) onDividerPointer(ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		sp.handle.Focus()
		sp.dragging.Set(true)
		sp.dragRatio = sp.currentRatio()
		sp.dragStartX, sp.dragStartY = ev.Window.X, ev.Window.Y
	case ui.PointerMove:
		if !sp.dragging.Peek() {
			return
		}
		bounds := sp.root.LayoutBounds()
		total, delta := bounds.W, ev.Window.X-sp.dragStartX
		if sp.vertical {
			total, delta = bounds.H, ev.Window.Y-sp.dragStartY
		}
		room := max(total-1, 1)
		next := min(max(sp.dragRatio+delta/room, sp.minRatio), sp.maxRatio)
		if next != sp.ratio.Peek() {
			sp.ratio.Set(next)
		}
	case ui.PointerRelease, ui.PointerCancel:
		sp.dragging.Set(false)
	}
}

func (sp *splitPane) onDividerKey(ev ui.KeyEvent) bool {
	if ev.Mods != 0 {
		return false
	}
	next := sp.currentRatio()
	switch ev.Key {
	case ui.KeyLeft, ui.KeyRight:
		if sp.vertical {
			return false
		}
		if ev.Key == ui.KeyLeft {
			next -= splitPaneKeyboardStep
		} else {
			next += splitPaneKeyboardStep
		}
	case ui.KeyUp, ui.KeyDown:
		if !sp.vertical {
			return false
		}
		if ev.Key == ui.KeyUp {
			next -= splitPaneKeyboardStep
		} else {
			next += splitPaneKeyboardStep
		}
	case ui.KeyHome:
		next = sp.minRatio
	case ui.KeyEnd:
		next = sp.maxRatio
	default:
		return false
	}
	sp.ratio.Set(min(max(next, sp.minRatio), sp.maxRatio))
	return true
}

func (sp *splitPane) currentRatio() float32 {
	return min(max(sp.ratio.Peek(), sp.minRatio), sp.maxRatio)
}

func (sp *splitPane) reactiveRatio() float32 {
	return min(max(sp.ratio.Get(), sp.minRatio), sp.maxRatio)
}

func splitterOrientation(vertical bool) ui.Orientation {
	if vertical {
		return ui.Horizontal
	}
	return ui.Vertical
}
