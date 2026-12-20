package kit

import (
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
func WindowTitleBar(c *ui.Context, opt TitleBarOptions) {
	p := design.For(c.Theme())
	font := opt.Font
	if font == "" {
		font = design.FontFamily
	}
	ui.Row(c).FillWidth().Height(WindowTitleBarHeight).
		Padding(0, design.Space2, 0, design.Space4).DragWindow().
		AlignItems(ui.Center).Gap(design.Space2).Children(func() {
		titleBarMark(c, p, opt.Icon, opt.Mark)
		ui.Text(c, opt.Title).Font(font).FontSize(design.TypeSmallSize).
			FontWeight(600).TextColor(p.Ink)
		if opt.Subtitle != "" {
			ui.Text(c, "·").FontSize(design.TypeCaptionSize).TextColor(p.InkTertiary)
			ui.Text(c, opt.Subtitle).Font(font).FontSize(design.TypeCaptionSize).
				TextColor(p.InkMuted).MaxLines(1)
		}
		ui.Spacer(c).Grow(1)
		if opt.OnMinimize != nil || opt.OnToggleMaximize != nil || opt.OnClose != nil {
			titleBarControls(c, p, opt)
		}
	})
}

func titleBarMark(c *ui.Context, p design.Palette, icon ui.ImageSource, mark string) {
	if icon != nil {
		ui.Box(c).Size(20, 20).Radius(design.RadiusMark).
			Border(1, p.Rule.Alpha(0.75)).Padding(1, 1).Children(func() {
			ui.Image(c, icon).Size(18, 18).Fit(ui.Cover).Radius(design.RadiusMark)
		})
		return
	}
	if mark == "" {
		return
	}
	ui.Box(c).Size(18, 18).Radius(design.RadiusMark).Background(p.Accent).
		Center().Children(func() {
		ui.Text(c, mark).FontSize(design.TypeCaptionSize).FontWeight(700).TextColor(p.OnAccent)
	})
}

type titleControlShape int

const (
	titleControlMinimize titleControlShape = iota
	titleControlMaximize
	titleControlRestore
	titleControlClose
)

func titleBarControls(c *ui.Context, p design.Palette, opt TitleBarOptions) {
	ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(titleButtonGap).Children(func() {
		if opt.OnMinimize != nil {
			titleControlButton(c, p, "最小化", titleControlMinimize, false, opt.OnMinimize)
		}
		if opt.OnToggleMaximize != nil {
			shape := titleControlMaximize
			label := "最大化"
			if opt.IsMaximized != nil && opt.IsMaximized() {
				shape = titleControlRestore
				label = "还原"
			}
			titleControlButton(c, p, label, shape, true, opt.OnToggleMaximize)
		}
		if opt.OnClose != nil {
			titleControlButton(c, p, "关闭", titleControlClose, false, opt.OnClose)
		}
	})
}

func titleControlButton(c *ui.Context, p design.Palette, label string, shape titleControlShape, snap bool, onActivate func()) {
	button := ui.Box(c).Label(label).Role(ui.RoleButton).Size(titleButtonWidth, titleButtonHeight).
		Center().Cursor(ui.CursorPointer).Radius(design.RadiusTight).Background(ui.Transparent).
		Transition(MotionPress).Tooltip(label)
	if snap {
		button = button.MaximizeButton()
	}
	if shape == titleControlClose {
		if button.Hovered() {
			button.Background(p.Danger)
		}
		if button.Pressed() {
			button.Background(p.Danger.MixOklab(p.Ink, 0.12))
		}
	} else {
		if button.Hovered() {
			button.Background(p.Hover)
		}
		if button.Pressed() {
			button.Background(p.Pressed)
		}
	}
	color := p.InkMuted
	if button.Hovered() {
		color = p.Ink
	}
	if shape == titleControlClose && button.Hovered() {
		color = p.OnAccent
	}
	if button.Pressed() {
		button.Scale(0.94, 0.94)
	}
	button.DrawOver(func(painter *ui.Painter, box ui.Rect) {
		paintTitleControl(painter, box, shape, color)
	})
	if button.Clicked() {
		onActivate()
	}
}

func paintTitleControl(painter *ui.Painter, box ui.Rect, shape titleControlShape, color ui.Color) {
	cx, cy := box.X+box.W/2, box.Y+box.H/2
	half := titleGlyphSize / 2
	capRadius := titleGlyphStroke / 2
	switch shape {
	case titleControlMinimize:
		var path ui.Path
		path.MoveTo(cx-half+capRadius, cy).LineTo(cx+half-capRadius, cy)
		painter.StrokePath(&path, titleGlyphStroke, color)
	case titleControlMaximize:
		painter.Stroke(ui.Rect{X: cx - half, Y: cy - half, W: titleGlyphSize, H: titleGlyphSize},
			color, 1.8, titleGlyphStroke)
	case titleControlRestore:
		var back ui.Path
		back.MoveTo(cx-2.4, cy-half+capRadius).LineTo(cx+half-capRadius, cy-half+capRadius).
			LineTo(cx+half-0.5, cy+2.4)
		back.Join(ui.MiterJoin)
		painter.StrokePath(&back, titleGlyphStroke, color)
		painter.Stroke(ui.Rect{X: cx - half, Y: cy - 2.4, W: 7.4, H: 7.4},
			color, 1.8, titleGlyphStroke)
	case titleControlClose:
		var path ui.Path
		path.MoveTo(cx-half+capRadius, cy-half+capRadius).
			LineTo(cx+half-capRadius, cy+half-capRadius)
		path.MoveTo(cx+half-capRadius, cy-half+capRadius).
			LineTo(cx-half+capRadius, cy+half-capRadius)
		painter.StrokePath(&path, titleGlyphStroke, color)
	}
}
