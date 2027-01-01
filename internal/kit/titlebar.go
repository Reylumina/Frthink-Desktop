package kit

import (
	"github.com/egoist/mygo"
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
	// SubtitleFunc, when set, provides the subtitle reactively and takes
	// precedence over Subtitle.
	SubtitleFunc func() string
	Font         string

	IsMaximized      func() bool
	OnMinimize       func()
	OnToggleMaximize func()
	OnClose          func()
}

// WindowTitleBar renders the shared title bar: a draggable brand row with a
// product mark on the left and evenly centered window controls on the right.
func WindowTitleBar(options TitleBarOptions) {
	c := ui.Current()
	font := options.Font
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(WindowTitleBarHeight),
		s.Padding(0, design.Space2, 0, design.Space4),
		s.Align(s.Center),
		s.Gap(design.Space2),
	).DragWindow().Children(func() {
		titleBarMark(c, options.Icon, options.Mark)
		titleStyle := []s.Attr{
			s.FontSize(design.TypeSmallSize),
			s.FontWeight(600),
			DeskStyle(c, func(p design.Palette) s.Attr {
				return s.TextColor(p.Ink)
			}),
		}
		if font != "" {
			titleStyle = append([]s.Attr{s.Font(font)}, titleStyle...)
		}
		ui.Text(options.Title).Style(titleStyle...)
		if options.SubtitleFunc != nil {
			ui.Show(func() bool { return options.SubtitleFunc() != "" }, func() {
				titleBarSubtitleSeparator(c)
				titleBarSubtitle(c, font, options.SubtitleFunc)
			})
		} else if options.Subtitle != "" {
			titleBarSubtitleSeparator(c)
			titleBarSubtitle(c, font, options.Subtitle)
		}
		ui.Spacer().Style(s.Grow(1))
		if options.OnMinimize != nil || options.OnToggleMaximize != nil || options.OnClose != nil {
			titleBarControls(c, options)
		}
	})
}

func titleBarSubtitleSeparator(c *ui.Context) {
	ui.Text("/").Style(
		s.FontSize(design.TypeCaptionSize),
		DeskStyle(c, func(p design.Palette) s.Attr {
			return s.TextColor(p.InkTertiary)
		}),
	)
}

func titleBarSubtitle[V ui.StringValue](c *ui.Context, font string, subtitle V) {
	attrs := []s.Attr{
		s.FontSize(design.TypeCaptionSize),
		s.MaxLines(1),
		DeskStyle(c, func(p design.Palette) s.Attr {
			return s.TextColor(p.InkMuted)
		}),
	}
	if font != "" {
		attrs = append([]s.Attr{s.Font(font)}, attrs...)
	}
	ui.Text(subtitle).Style(attrs...)
}

func titleBarMark(c *ui.Context, icon ui.ImageSource, mark string) {
	if icon != nil {
		ui.Box().Style(
			s.Width(20),
			s.Height(20),
			s.Radius(design.RadiusMark),
			s.BorderWidth(1),
			s.Padding(1, 1),
			DeskStyle(c, func(p design.Palette) s.Attr {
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
		DeskStyle(c, func(p design.Palette) s.Attr {
			return s.Background(p.Accent)
		}),
	).Children(func() {
		ui.Text(mark).Style(
			s.FontSize(design.TypeCaptionSize),
			s.FontWeight(700),
			DeskStyle(c, func(p design.Palette) s.Attr {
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

func titleBarControls(c *ui.Context, options TitleBarOptions) {
	ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(titleButtonGap)).Children(func() {
		if options.OnMinimize != nil {
			titleControlButton(c, "最小化", fixedTitleShape(titleControlMinimize), false, options.OnMinimize)
		}
		if options.OnToggleMaximize != nil {
			titleBarMaximizeButton(c, options)
		}
		if options.OnClose != nil {
			titleControlButton(c, "关闭", fixedTitleShape(titleControlClose), false, options.OnClose)
		}
	})
}

func titleBarMaximizeButton(c *ui.Context, options TitleBarOptions) {
	maximized := ui.NewSignal(options.IsMaximized != nil && options.IsMaximized())
	observeWindowMaximize(c, maximized)
	if options.IsMaximized != nil {
		ui.Watch(func() bool {
			_ = c.Size().Get()
			return options.IsMaximized()
		}, func(v, _ bool) {
			maximized.Set(v)
		})
	}
	label := func() string {
		if maximized.Get() {
			return "还原"
		}
		return "最大化"
	}
	shape := func() titleControlShape {
		if maximized.Peek() {
			return titleControlRestore
		}
		return titleControlMaximize
	}
	button := titleControlButton(c, label, shape, true, func() {
		options.OnToggleMaximize()
		if options.IsMaximized != nil {
			maximized.Set(options.IsMaximized())
		}
	})
	ui.Watch(maximized.Get, func(_, _ bool) {
		button.Repaint()
	})
}

func observeWindowMaximize(c *ui.Context, maximized *ui.Signal[bool]) {
	win := mygo.CurrentWindow()
	if win == nil {
		return
	}
	offMaximize := win.OnMaximize(func() {
		c.Post(func() { maximized.Set(true) })
	})
	offUnmaximize := win.OnUnmaximize(func() {
		c.Post(func() { maximized.Set(false) })
	})
	ui.OnCleanup(func() {
		offMaximize()
		offUnmaximize()
	})
}

func fixedTitleShape(shape titleControlShape) func() titleControlShape {
	return func() titleControlShape { return shape }
}

func titleControlButton[V ui.StringValue](
	c *ui.Context,
	label V,
	shape func() titleControlShape,
	snap bool,
	onActivate func(),
) ui.Element {
	isClose := shape() == titleControlClose
	button := ui.ButtonBase().TabStop(false).FocusRing(false).Label(label).Tooltip(label).Style(
		s.Width(titleButtonWidth),
		s.Height(titleButtonHeight),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Radius(design.RadiusTight),
		s.Background(s.Transparent),
		DeskStyle(c, func(p design.Palette) s.Attr {
			hoverBackground := p.Hover
			pressedBackground := p.Pressed
			if isClose {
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
	)
	if snap {
		button = button.MaximizeButton()
	}
	button.OnClick(func() {
		onActivate()
	})
	button.DrawOver(func(painter *ui.Painter, bounds ui.Rect) {
		p := design.For(painter.Theme())
		shape := shape()
		color := titleGlyphColor(p, shape, painter.Hovered())
		paintTitleControl(painter, bounds, shape, color)
	})
	return button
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

func paintTitleControl(painter *ui.Painter, bounds ui.Rect, shape titleControlShape, color s.Color) {
	cx, cy := bounds.X+bounds.W/2, bounds.Y+bounds.H/2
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
