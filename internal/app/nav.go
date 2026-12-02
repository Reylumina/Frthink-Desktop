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
		return iconGlobe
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
		return strings.HasPrefix(current, "/write/") || strings.HasPrefix(current, "/style/")
	}
	if strings.HasPrefix(path, "/read/") {
		return strings.HasPrefix(current, "/read/") || strings.HasPrefix(current, "/translate/")
	}
	if strings.HasPrefix(path, "/world/") {
		return strings.HasPrefix(current, "/world/") || strings.HasPrefix(current, "/narrative/") ||
			strings.HasPrefix(current, "/audit/")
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

// navRow is the desktop rail's destination: one 34 DIP row with a 16 DIP
// glyph and a 14 DIP label on a single baseline. The vertical icon-over-label
// tile belongs to the compact icon rail; on a resizable desktop column the
// horizontal row is denser and leaves the list below it room to breathe.
func (a *App) navRow(c *ui.Context, glyph *ui.SVG, label, path string) {
	p := deskPalette(c.Theme())
	active := a.navActive(path)
	if glyph == nil {
		glyph = navGlyph(label)
	}
	item := clickableBase(c).Label(label).FillWidth().Height(34).
		Padding(0, Space2).Gap(Space3).Justify(ui.Start).AlignItems(ui.Center).
		Radius(RadiusControl).Transition(motionPress)
	if active {
		// One neutral fill carries selection. Accent ink, a rim and a heavier
		// label together made the destination louder than the writing.
		item.Background(p.Selected)
	} else if item.Hovered() {
		item.Background(p.Hover)
	}
	item.Children(func() {
		iconColor := p.InkMuted
		labelColor := p.InkMuted
		if active {
			iconColor = p.Ink
			labelColor = p.Ink
		}
		// The glyph sits in the same 26 DIP column the shelf below gives its cover
		// tile, so the destinations and the book titles share one left edge instead
		// of the icons hugging the window edge.
		ui.Box(c).Width(26).Height(34).Justify(ui.Center).AlignItems(ui.Start).Children(func() {
			ui.Icon(c, glyph).Size(18, 18).TextColor(iconColor)
		})
		ui.Text(c, label).FontSize(TypeUISize).
			TextColor(labelColor).MaxLines(1).Grow(1)
	})
	if item.Clicked() && a.router.Path() != path {
		a.router.Push(path)
	}
}
