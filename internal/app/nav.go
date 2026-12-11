package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// The rail's destinations live here: the glyph each label takes, which route counts as
// active, and the two geometries, a full-width vertical row on the wide rail and an icon
// button on the 64 DIP rail. They are split from the design tokens so the token file stays
// the place where values live and this file the place where navigation behaves.

func navGlyph(label string) *ui.SVG {
	switch label {
	case "创作":
		return iconPen
	case "阅读":
		return iconRead
	case "翻译":
		return iconTranslate
	case "世界":
		return iconUniverse
	case "剧情线":
		return iconSpark
	case "宇宙":
		return iconPlanet
	case "设置":
		return iconGear
	case "回收站":
		return iconTrash
	case "书架":
		return iconBookShelf
	default:
		return iconBook
	}
}

func (a *App) navActive(path string) bool {
	current := a.router.Path()
	if strings.HasPrefix(path, "/write/") {
		return strings.HasPrefix(current, "/write/")
	}
	if strings.HasPrefix(path, "/read/") {
		return strings.HasPrefix(current, "/read/") || strings.HasPrefix(current, "/translate/")
	}
	if strings.HasPrefix(path, "/world/") {
		return strings.HasPrefix(current, "/world/")
	}
	if path == "/settings" {
		return current == "/settings" || current == "/materials" || current == "/appearance" ||
			current == "/archive" || current == "/storage" || current == "/about" || current == "/skills"
	}
	return strings.HasPrefix(current, path)
}

func (a *App) navIcon(c *ui.Context, glyph *ui.SVG, label, path string) {
	t := c.Theme()
	active := a.navActive(path)
	if glyph == nil {
		glyph = navGlyph(label)
	}
	item := clickableBase(c).Label(label).Size(44, 36).Center().Radius(RadiusControl).
		Background(ui.Transparent).Transition(motionPress).Tooltip(label)
	if active {
		item.Background(t.SurfaceHover)
	} else if item.Hovered() {
		item.Background(t.SurfaceHover)
	}
	if item.Pressed() {
		item.Scale(0.96, 0.96)
	}
	item.Children(func() {
		color := t.TextMuted
		if active {
			color = t.Accent
		}
		ui.Icon(c, glyph).Size(18, 18).TextColor(color)
	})
	if item.Clicked() && a.router.Path() != path {
		a.router.Push(path)
	}
}

type sidebarNavActiveMatch struct{}

// navRow is the desktop rail's destination: one 34 DIP row with a 16 DIP
// glyph and a 14 DIP label on a single baseline. The active highlight pill
// uses matched geometry so moving between destinations glides smoothly along
// the rail.
func (a *App) navRow(c *ui.Context, glyph *ui.SVG, label, path string) {
	t := c.Theme()
	p := deskPalette(t)
	active := a.navActive(path)
	if glyph == nil {
		glyph = navGlyph(label)
	}
	item := clickableBase(c).Label(label).FillWidth().Height(34).
		Padding(0, Space3).Gap(Space3).Justify(ui.Start).AlignItems(ui.Center).
		Radius(RadiusControl).Border(1, ui.Transparent).Transition(motionPress)
	if !active && item.Hovered() {
		item.Background(p.Hover)
	}
	if item.Pressed() {
		item.Scale(0.985, 0.985)
	}
	item.Children(func() {
		if active {
			pill := ui.Box(c).Key("sidebar-nav-pill").Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(0).Radius(RadiusControl).
				Background(p.Sheet).Border(1, p.Rule.Alpha(0.65)).
				InsetShadow(0, 1, 0, 0, p.Rim).
				Transition(ui.ElementTransition{
					Animation: &springSheet,
					Match:     sidebarNavActiveMatch{},
					Colors:    true,
					Shadows:   true,
					Position:  true,
					Size:      true,
				})
			if !t.Dark {
				_, _, shadow := elevation(p, 1)
				pill.Shadow(0, 1, 4, 0, shadow.Alpha(0.45))
			}
		}
		iconColor := p.InkMuted
		labelColor := p.InkMuted
		weight := 400
		if active {
			iconColor = p.Accent
			labelColor = p.Ink
			weight = 600
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).ZIndex(1).Children(func() {
			ui.Box(c).Width(22).Height(34).Justify(ui.Center).AlignItems(ui.Start).Children(func() {
				ui.Icon(c, glyph).Size(17, 17).TextColor(iconColor).Transition(motionHover)
			})
			ui.Text(c, label).FontSize(TypeUISize).FontWeight(weight).
				TextColor(labelColor).MaxLines(1).Grow(1).Transition(motionHover)
		})
	})
	if item.Clicked() && a.router.Path() != path {
		a.router.Push(path)
	}
}
