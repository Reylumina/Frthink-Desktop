package universeview

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

var kinds = []models.UniverseEntryKind{
	models.UniversePreset,
	models.UniverseWorldbook,
	models.UniverseSkill,
}

func indexHead(p Props) paneHead {
	hint := "全局写作用，每本书可以单独启用。"
	if p.HasSession {
		hint = "在本书里按需启用，改动对这本书生效。"
	}
	state := ""
	if n := len(p.Source.Entries()); n > 0 {
		state = fmt.Sprintf("%d 条", n)
	}
	return paneHead{Title: "宇宙资料", Hint: hint, State: state, Actions: func() {
		anchor := kit.QuietButton("新建资料")
		anchor.OnClick(func() {
			p.CreateOpen.Set(!p.CreateOpen.Peek())
		})
		kit.PopoverBase(anchor, p.CreateOpen, func(panel ui.Element) {
			panel = kit.StylePopover(panel, 148, design.Space2)
			panel.Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
					item := func(label string, action func()) {
						kit.TextAction(label).Style(
							style.Width(style.Fill),
							style.Height(design.ControlHeight),
							style.FontSize(design.TypeSmallSize),
						).OnClick(func() {
							p.CreateOpen.Set(false)
							action()
						})
					}
					item("新建宇宙资料", func() {
						p.Entries.NewEntry()
					})
					item("新建共享资料", func() {
						p.Shared.NewShared()
					})
					item("导入共享资料", func() {
						p.Shared.ImportShared()
					})
				})
			})
		})
	}}
}

func list(p Props, entries []models.UniverseEntry, selection Selection) {
	c := ui.Current()
	selector := ui.NewSelector(selection)
	if len(entries) == 0 {
		kit.EmptyState(kit.IconPlanet, "还没有宇宙资料",
			"全局预设、共享世界书和 Skill 都放在这里，跨书共用。",
			"新建宇宙资料", func() {
				p.Entries.NewEntry()
			})
		sharedSources(p)
		return
	}
	byKind := make(map[models.UniverseEntryKind][]models.UniverseEntry, len(kinds))
	for _, entry := range entries {
		byKind[entry.Kind] = append(byKind[entry.Kind], entry)
	}
	for _, kind := range kinds {
		visible := byKind[kind]
		if len(visible) == 0 {
			continue
		}
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(design.Space2, 0, design.Space1, 0),
			style.Gap(design.Space1),
		).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
				ui.Text(kindLabel(kind)).Style(
					style.FontSize(design.TypeCaptionSize),
					style.FontWeight(600),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
				)
				ui.Spacer().Style(style.Grow(1))
				ui.Textf("%d", len(visible)).Style(
					style.FontSize(design.TypeCaptionSize),
					style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
					style.FontFeatures("tnum"),
				)
			})
			kit.HairlineRule()
		})
		ui.Column().Style(style.Gap(1)).Children(func() {
			ui.For(visible, func(entry models.UniverseEntry) string { return entry.ID }, func(entry models.UniverseEntry) {
				entryRow(p, entry, selector)
			})
		})
	}
	sharedSources(p)
}

func sharedSources(p Props) {
	ui.Dynamic(func() {
		p.SharedSourcesRev.Get()
		sharedSourceRows(p)
	})
}

func sharedSourceRows(p Props) {
	sources := p.Source.SharedSources()
	if len(sources) == 0 {
		return
	}
	c := ui.Current()
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(design.Space3, 0, 0, 0),
		style.Gap(design.Space1),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text("共享资料").Style(
				style.FontSize(design.TypeCaptionSize),
				style.FontWeight(600),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			)
			ui.Spacer().Style(style.Grow(1))
			ui.Textf("%d", len(sources)).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
				style.FontFeatures("tnum"),
			)
		})
		kit.HairlineRule()
	})
	ui.Column().Style(style.Gap(1)).Children(func() {
		ui.For(sources, func(source SharedSource) string { return source.ID }, func(source SharedSource) {
			sharedSourceRow(p, source)
		})
	})
}

func sharedSourceRow(p Props, source SharedSource) {
	row := listRow(rowSpec{
		Label:    source.Name,
		Title:    source.Name,
		Detail:   source.Detail,
		Selected: source.Selected,
		Trailing: func() {
			if !source.ShowSwitch {
				return
			}
			linked := new(source.Linked)
			switchControl(linked, "本书引用「"+source.Name+"」", func() {
				p.Shared.ToggleShared(source.ID, *linked)
			})
		},
	})
	row.OnClick(func() {
		p.Nav.OpenShared(source.ID)
	})
}

func entryRow(p Props, entry models.UniverseEntry, selector *ui.Selector[string]) {
	title := entry.Title
	if strings.TrimSpace(title) == "" {
		title = "新建宇宙资料"
	}
	enabled := p.Source.Enabled(entry)
	label := switchLabel(p, entry)
	detail, warning := "", false
	if !enabled {
		detail, warning = "已停用", true
	} else {
		detail = textutil.Preview(entry.Body, 70)
	}
	row := listRow(rowSpec{
		Label:   title,
		Title:   title,
		Detail:  detail,
		Warning: warning,
		SelectedFunc: func() bool {
			return selector.Is(entry.ID)
		},
		Trailing: func() {
			toggle := new(enabled)
			switchControl(toggle, label, func() {
				p.Entries.Toggle(entry, *toggle)
			})
		},
	})
	row.OnClick(func() {
		p.Entries.Select(entry.ID)
	})
}

type rowSpec struct {
	Label        string
	Title        string
	Detail       string
	Warning      bool
	Selected     bool
	SelectedFunc func() bool
	Trailing     func()
}

func listRow(entry rowSpec) ui.Element {
	c := ui.Current()
	selected := func() bool { return entry.Selected }
	if entry.SelectedFunc != nil {
		selected = entry.SelectedFunc
	}
	rowStyle := []style.Attr{
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space2),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Radius(design.RadiusControl),
		kit.MotionHover,
	}
	rowStyle = append(rowStyle, style.Dynamic(func() style.Attr {
		p := design.For(c.Theme())
		if selected() {
			return style.Background(p.Selected)
		}
		return style.Hover(style.Background(p.Hover))
	}))
	outer := ui.Row().Style(rowStyle...)
	var button ui.Element
	outer.Children(func() {
		button = kit.Clickable().Label(entry.Label).Style(
			style.Grow(1),
			style.MinWidth(0),
			style.Padding(0),
			style.Align(style.Center),
			style.Radius(design.RadiusTight),
			style.Pressed(style.Scale(0.99)),
			kit.MotionSurface,
		).AccessSelected(selected)
		button.Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(design.Space1)).Children(func() {
				ui.Text(entry.Title).Style(style.FontSize(design.TypeUISize), style.FontWeight(600), style.MaxLines(1))
				if entry.Detail != "" {
					ui.Text(entry.Detail).Style(
						style.FontSize(design.TypeCaptionSize),
						style.MaxLines(1),
						style.FontFeatures("tnum"),
						kit.DeskStyle(c, func(p design.Palette) style.Attr {
							color := p.InkMuted
							if entry.Warning {
								color = p.Warning
							}
							return style.TextColor(color)
						}),
					)
				}
			})
		})
		if entry.Trailing != nil {
			entry.Trailing()
		}
	})
	return button
}
