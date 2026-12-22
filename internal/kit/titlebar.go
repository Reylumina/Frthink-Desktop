package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// WindowTitleBarHeight is the shared height of the app-drawn title bars.
const WindowTitleBarHeight float32 = 40

const (
	titleButtonWidth  float32 = 36
	titleButtonHeight float32 = 28
	titleButtonGap    float32 = 4
	titleGlyphSize    float32 = 10
	titleGlyphStroke  float32 = 1.35
)

// TitleBarOptions describes one app-drawn window title bar.
type TitleBarOptions struct {
	Icon     ui.ImageSource
	Mark     string
	Title    string
	Subtitle string
	Font     string

	IsMaximized      func() bool
	OnMinimize       func()
	OnToggleMaximize func()
	OnClose          func()
}

// WindowTitleBar renders the shared title bar: a draggable brand row with a
// product mark on the left and evenly centered window controls on the right.
func WindowTitleBar(opt TitleBarOptions) {
	c := ui.Current()
	font := opt.Font
	if font == "" {
		font = design.FontFamily
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(WindowTitleBarHeight),
		s.Padding(0, design.Space2, 0, design.Space4),
		s.Align(s.Center),
		s.Gap(design.Space2),
	).DragWindow().Children(func() {
		titleBarMark(c, opt.Icon, opt.Mark)
		ui.Text(opt.Title).Style(
			s.Font(font),
			s.FontSize(design.TypeSmallSize),
			s.FontWeight(600),
			paletteStyle(c, func(p design.Palette) s.Attr {
				return s.TextColor(p.Ink)
			}),
		)
		if opt.Subtitle != "" {
			ui.Text("·").Style(
				s.FontSize(design.TypeCaptionSize),
				paletteStyle(c, func(p design.Palette) s.Attr {
					return s.TextColor(p.InkTertiary)
				}),
			)
			ui.Text(opt.Subtitle).Style(
				s.Font(font),
				s.FontSize(design.TypeCaptionSize),
				s.MaxLines(1),
				paletteStyle(c, func(p design.Palette) s.Attr {
					return s.TextColor(p.InkMuted)
				}),
			)
		}
		ui.Spacer().Style(s.Grow(1))
		if opt.OnMinimize != nil || opt.OnToggleMaximize != nil || opt.OnClose != nil {
			titleBarControls(c, opt)
		}
	})
}

func titleBarMark(c *ui.Context, icon ui.ImageSource, mark string) {
	if icon != nil {
		ui.Box().Style(
			s.Width(20),
			s.Height(20),
			s.Radius(design.RadiusMark),
			s.BorderWidth(1),
			s.Padding(1, 1),
			paletteStyle(c, func(p design.Palette) s.Attr {
				return s.BorderColor(p.Rule.Alpha(0.75))
			}),
		).Children(func() {
			ui.Image(func() ui.ImageSource { return icon }).Fit(ui.Cover).Style(
				s.Width(18),
				s.Height(18),
				s.Radius(design.RadiusMark),
			)
		})
		return
	}
	if mark == "" {
		return
	}
	ui.Box().Style(
		s.Width(18),
		s.Height(18),
		s.Radius(design.RadiusMark),
		s.Align(s.Center),
		s.Justify(s.Center),
		paletteStyle(c, func(p design.Palette) s.Attr {
			return s.Background(p.Accent)
		}),
	).Children(func() {
		ui.Text(mark).Style(
			s.FontSize(design.TypeCaptionSize),
			s.FontWeight(700),
			paletteStyle(c, func(p design.Palette) s.Attr {
				return s.TextColor(p.OnAccent)
			}),
		)
	})
}

type titleControlShape int

const (
	titleControlMinimize titleControlShape = iota
	titleControlMaximize
	titleControlRestore
	titleControlClose
)

func titleBarControls(c *ui.Context, opt TitleBarOptions) {
	ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(titleButtonGap)).Children(func() {
		if opt.OnMinimize != nil {
			titleControlButton(c, "最小化", titleControlMinimize, false, opt.OnMinimize)
		}
		if opt.OnToggleMaximize != nil {
			shape := titleControlMaximize
			label := "最大化"
			if opt.IsMaximized != nil && opt.IsMaximized() {
				shape = titleControlRestore
				label = "还原"
			}
			titleControlButton(c, label, shape, true, opt.OnToggleMaximize)
		}
		if opt.OnClose != nil {
			titleControlButton(c, "关闭", titleControlClose, false, opt.OnClose)
		}
	})
}

func titleControlButton(
	c *ui.Context,
	label string,
	shape titleControlShape,
	snap bool,
	onActivate func(),
) {
	hovered := ui.NewSignal(false)
	button := ui.Box().Label(label).Role(ui.RoleButton).Style(
		s.Width(titleButtonWidth),
		s.Height(titleButtonHeight),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Radius(design.RadiusTight),
		s.Background(s.Transparent),
		paletteStyle(c, func(p design.Palette) s.Attr {
			hoverBackground := p.Hover
			pressedBackground := p.Pressed
			if shape == titleControlClose {
				hoverBackground = p.Danger
				pressedBackground = p.Danger.MixOklab(p.Ink, 0.12)
			}
			return s.Of(
				s.Hover(s.Background(hoverBackground)),
				s.Pressed(
					s.Background(pressedBackground),
					s.Scale(0.94),
				),
			)
		}),
		MotionPress,
	).Tooltip(label)
	if snap {
		button = button.MaximizeButton()
	}
	button.OnHover(func(in bool) {
		hovered.Set(in)
	})
	button.OnClick(func() {
		onActivate()
	})
	button.DrawOver(func(painter *ui.Painter, box ui.Rect) {
		p := design.For(painter.Theme())
		color := titleGlyphColor(p, shape, hovered.Peek())
		paintTitleControl(painter, box, shape, color)
	})
	ui.Effect(func() {
		c.Theme()
		hovered.Get()
		button.Repaint()
	})
}

func titleGlyphColor(p design.Palette, shape titleControlShape, hovered bool) s.Color {
	if !hovered {
		return p.InkMuted
	}
	if shape == titleControlClose {
		return p.OnAccent
	}
	return p.Ink
}

func paintTitleControl(painter *ui.Painter, box ui.Rect, shape titleControlShape, color s.Color) {
	cx, cy := box.X+box.W/2, box.Y+box.H/2
	half := titleGlyphSize / 2
	capRadius := titleGlyphStroke / 2
	switch shape {
	case titleControlMinimize:
		var path ui.Path
		path.MoveTo(cx-half+capRadius, cy).LineTo(cx+half-capRadius, cy)
		painter.StrokePath(&path, titleGlyphStroke, color)
	case titleControlMaximize:
		painter.Border(
			ui.Rect{
				X: cx - half, Y: cy - half,
				W: titleGlyphSize, H: titleGlyphSize,
			},
			color,
			titleGlyphStroke,
			1.8,
		)
	case titleControlRestore:
		var back ui.Path
		back.MoveTo(cx-2.4, cy-half+capRadius).LineTo(cx+half-capRadius, cy-half+capRadius).
			LineTo(cx+half-0.5, cy+2.4)
		back.Join(ui.MiterJoin)
		painter.StrokePath(&back, titleGlyphStroke, color)
		painter.Border(
			ui.Rect{X: cx - half, Y: cy - 2.4, W: 7.4, H: 7.4},
			color,
			titleGlyphStroke,
			1.8,
		)
	case titleControlClose:
		var path ui.Path
		path.MoveTo(cx-half+capRadius, cy-half+capRadius).
			LineTo(cx+half-capRadius, cy+half-capRadius)
		path.MoveTo(cx+half-capRadius, cy-half+capRadius).
			LineTo(cx-half+capRadius, cy+half-capRadius)
		painter.StrokePath(&path, titleGlyphStroke, color)
	}
}
