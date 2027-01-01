package sidebarview

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

type navDestination struct {
	key   string
	label string
	path  string
}

func workbenchDestinations(p Props) []navDestination {
	return []navDestination{
		{key: "library", label: "书架", path: "/library"},
		{key: "write", label: "创作", path: p.WritePath},
		{key: "read", label: "阅读", path: p.ReadPath},
		{key: "world", label: "世界", path: p.WorldPath},
		{key: "roleplay", label: "演绎", path: p.RoleplayPath},
		{key: "universe", label: "宇宙", path: "/universe"},
	}
}

func (d navDestination) active(p Props) bool {
	return d.path != "" && p.ActiveSection == d.key
}

func navGlyph(label string) *ui.SVG {
	switch label {
	case "创作":
		return kit.IconPen
	case "阅读":
		return kit.IconRead
	case "翻译":
		return kit.IconTranslate
	case "世界":
		return kit.IconGlobe
	case "演绎":
		return kit.IconSpark
	case "剧情线":
		return kit.IconSpark
	case "宇宙":
		return kit.IconPlanet
	case "设置":
		return kit.IconGear
	case "回收站":
		return kit.IconTrash
	case "书架":
		return kit.IconBookShelf
	default:
		return kit.IconBook
	}
}

func renderNavRow(p Props, dest navDestination) {
	c := ui.Current()
	active := dest.active(p)
	itemStyle := []style.Attr{
		style.Width(style.Fill),
		style.Height(34),
		style.Padding(0, design.Space3),
		style.Gap(design.Space3),
		style.Justify(style.Start),
		style.Align(style.Center),
		style.Radius(design.RadiusControl),
		style.BorderWidth(1),
		style.BorderColor(style.Transparent),
		style.Pressed(style.Scale(0.985)),
		kit.MotionPress,
	}
	if !active {
		itemStyle = append(itemStyle, kit.DeskStyle(c, func(pal design.Palette) style.Attr {
			return style.Hover(style.Background(pal.Hover))
		}))
	}
	item := kit.Clickable().Label(dest.label).Style(itemStyle...)
	item.Children(func() {
		if active {
			kit.RailSelectionPill("sidebar-nav-pill")
		}
		weight := 400
		if active {
			weight = 600
		}
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space3), style.ZIndex(1)).Children(func() {
			ui.Box().Style(style.Width(22), style.Height(34), style.Justify(style.Center), style.Align(style.Start)).Children(func() {
				ui.Icon(navGlyph(dest.label)).Style(
					style.Width(17),
					style.Height(17),
					kit.MotionHover,
					kit.DeskStyle(c, func(pal design.Palette) style.Attr {
						iconColor := pal.InkMuted
						if active {
							iconColor = pal.Accent
						}
						return style.Of(
							style.TextColor(iconColor),
							style.GroupHover(style.TextColor(pal.Ink)),
						)
					}),
				)
			})
			ui.Text(dest.label).Style(
				style.FontSize(design.TypeUISize),
				style.FontWeight(style.Weight(weight)),
				style.MaxLines(1),
				style.Grow(1),
				kit.MotionHover,
				kit.DeskStyle(c, func(pal design.Palette) style.Attr {
					labelColor := pal.InkMuted
					if active {
						labelColor = pal.Ink
					}
					return style.Of(
						style.TextColor(labelColor),
						style.GroupHover(style.TextColor(pal.Ink)),
					)
				}),
			)
		})
	})
	item.OnClick(func() {
		p.Nav.OpenDestination(dest.label, dest.path)
	})
}

func renderNavIcon(p Props, dest navDestination) {
	c := ui.Current()
	active := dest.active(p)
	itemStyle := []style.Attr{
		style.Width(44),
		style.Height(36),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Radius(design.RadiusControl),
		style.Background(style.Transparent),
		style.Pressed(style.Scale(0.96)),
		kit.MotionPress,
	}
	itemStyle = append(itemStyle, kit.DeskStyle(c, func(p design.Palette) style.Attr {
		attrs := style.Of(style.Hover(style.Background(p.Hover)))
		if active {
			attrs = style.Of(attrs, style.Background(p.Sheet))
		}
		return attrs
	}))
	item := kit.Clickable().Label(dest.label).Style(itemStyle...).Tooltip(dest.label)
	item.Children(func() {
		ui.Icon(navGlyph(dest.label)).Style(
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
		p.Nav.OpenDestination(dest.label, dest.path)
	})
}
