package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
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
		return iconGlobe
	case "演绎":
		return iconSpark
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
	if path == "" {
		return false
	}
	current := ui.Untrack(a.router.Path)
	if isWriteRoute(path) {
		return isWriteRoute(current)
	}
	if isReadRoute(path) {
		return isReadRoute(current) || isTranslateRoute(current)
	}
	if isWorldRoute(path) {
		return isWorldRoute(current)
	}
	if isRoleplayRoute(path) {
		return isRoleplayRoute(current)
	}
	if path == "/settings" {
		return current == "/settings" || strings.HasPrefix(current, "/materials/")
	}
	return strings.HasPrefix(current, path)
}

// NavIcon renders one icon-only destination in the narrow sidebar rail.
func (a *App) NavIcon(glyph *ui.SVG, label, path string) {
	c := ui.Current()
	active := a.navActive(path)
	if glyph == nil {
		glyph = navGlyph(label)
	}
	itemStyle := []style.Attr{
		style.Width(44),
		style.Height(36),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Radius(RadiusControl),
		style.Background(style.Transparent),
		style.Pressed(style.Scale(0.96)),
		motionPress,
	}
	itemStyle = append(itemStyle, kit.DeskStyle(c, func(p design.Palette) style.Attr {
		attrs := style.Of(style.Hover(style.Background(p.Hover)))
		if active {
			attrs = style.Of(attrs, style.Background(p.Sheet))
		}
		return attrs
	}))
	item := kit.Clickable().Label(label).Style(itemStyle...).Tooltip(label)
	item.Children(func() {
		ui.Icon(glyph).Style(
			style.Width(18),
			style.Height(18),
			kit.DeskStyle(c, func(p design.Palette) style.Attr {
				color := p.InkMuted
				if active {
					color = p.Accent
				}
				return style.Of(
					style.TextColor(color),
					style.GroupHover(style.TextColor(p.Ink)),
				)
			}),
		)
	})
	item.OnClick(func() {
		a.activateNav(label, path)
	})
}

func (a *App) activateNav(label, path string) {
	if path == "" {
		if label == "创作" {
			a.shelf.NewProject("")
			return
		}
		a.Toast("尚未打开书项目")
		if a.router.Path() != "/library" {
			a.switchPage("/library")
		}
		return
	}
	if a.router.Path() != path {
		a.switchPage(path)
	}
}

// NavRow is the desktop rail's destination: one 34 DIP row with a 16 DIP
// glyph and a 14 DIP label on a single baseline. The active highlight appears
// with the page: a section switch is a tab change, not a move along the rail,
// so a pill gliding across the empty rows would only cover their labels.
func (a *App) NavRow(glyph *ui.SVG, label, path string) {
	c := ui.Current()
	active := a.navActive(path)
	if glyph == nil {
		glyph = navGlyph(label)
	}
	itemStyle := []style.Attr{
		style.Width(style.Fill),
		style.Height(34),
		style.Padding(0, Space3),
		style.Gap(Space3),
		style.Justify(style.Start),
		style.Align(style.Center),
		style.Radius(RadiusControl),
		style.BorderWidth(1),
		style.BorderColor(style.Transparent),
		style.Pressed(style.Scale(0.985)),
		motionPress,
	}
	if !active {
		itemStyle = append(itemStyle, kit.DeskStyle(c, func(p design.Palette) style.Attr {
			return style.Hover(style.Background(p.Hover))
		}))
	}
	item := kit.Clickable().Label(label).Style(itemStyle...)
	item.Children(func() {
		if active {
			kit.RailSelectionPill("sidebar-nav-pill")
		}
		weight := 400
		if active {
			weight = 600
		}
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space3), style.ZIndex(1)).Children(func() {
			ui.Box().Style(style.Width(22), style.Height(34), style.Justify(style.Center), style.Align(style.Start)).Children(func() {
				ui.Icon(glyph).Style(
					style.Width(17),
					style.Height(17),
					motionHover,
					kit.DeskStyle(c, func(p design.Palette) style.Attr {
						iconColor := p.InkMuted
						if active {
							iconColor = p.Accent
						}
						return style.Of(
							style.TextColor(iconColor),
							style.GroupHover(style.TextColor(p.Ink)),
						)
					}),
				)
			})
			ui.Text(label).Style(
				style.FontSize(TypeUISize),
				style.FontWeight(style.Weight(weight)),
				style.MaxLines(1),
				style.Grow(1),
				motionHover,
				kit.DeskStyle(c, func(p design.Palette) style.Attr {
					labelColor := p.InkMuted
					if active {
						labelColor = p.Ink
					}
					return style.Of(
						style.TextColor(labelColor),
						style.GroupHover(style.TextColor(p.Ink)),
					)
				}),
			)
		})
	})
	item.OnClick(func() {
		a.activateNav(label, path)
	})
}
