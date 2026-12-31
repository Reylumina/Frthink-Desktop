// Package worldview renders the world book workspace: the header and section
// tabs, the split master-detail layout, the reusable entity index pane, entity
// editors, prose cards and overview settings.
package worldview

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

// Section identifies a tab inside the world book workspace.
type Section string

// Sections lists the world book tabs in display order.
var Sections = []Section{"概览", "世界书", "人物卡", "事件卡", "模板与规则", "历史版本"}

// ValidSection reports whether section is one of the visible world tabs.
func ValidSection(section Section) bool {
	return slices.Contains(Sections, section)
}

// SectionSelection is a reactive section selection readable by the view.
type SectionSelection interface {
	ui.Reader[Section]
}

// Props describes everything the world book page shell needs from its owner.
type Props struct {
	UIFont       string
	ProjectTitle string
	Narrow       bool
	ContentWidth float32

	Section     SectionSelection
	Sections    []Section
	Rev         *ui.Signal[uint64]
	TaskActive  *ui.Signal[bool]
	RefreshText *ui.Signal[string]

	OnStop          func()
	OnBack          func()
	OnSave          func()
	OnSelectSection func(Section)
	Body            func(Section)
}

// Render draws the world book page shell: top bar, tab strip, optional refresh
// indicator and the reactive section body with a keyed spring swap.
func Render(p Props) {
	p = p.withDefaults()
	ui.Column().Style(kit.FillAreaStyle).Children(func() {
		header(p)
		subHeader(p)
		content := ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Children(func() {
			ui.Row().Style(
				style.Grow(1),
				style.MinHeight(0),
				style.Width(p.ContentWidth),
				style.AlignSelf(style.Center),
				style.Align(style.Stretch),
			).Children(func() {
				ui.Dynamic(func() {
					p.Rev.Get()
					section := p.Section.Get()
					ui.Column().Key("world-tab:"+string(section)).Style(
						style.Grow(1),
						style.Height(style.Fill),
						style.MinHeight(0),
						kit.MotionTabSwap,
					).Children(func() {
						if p.Body != nil {
							p.Body(section)
						}
					})
				})
			})
		})
		ui.Dynamic(func() {
			if p.TaskActive.Get() {
				content.Disabled(true).DimDisabled(false)
			} else {
				content.Disabled(false)
			}
		})
	})
}

// LoadingState renders the placeholder shown while the project session opens.
func LoadingState() {
	ctx := ui.Current()
	ui.Column().Style(kit.CenterFillStyle).Children(func() {
		ui.Text("正在打开世界…").Style(
			style.TextColor(kit.DeskColor(ctx, func(p design.Palette) style.Color { return p.InkMuted })),
		)
	})
}

func (p Props) withDefaults() Props {
	if p.UIFont == "" {
		p.UIFont = design.FontFamily
	}
	if len(p.Sections) == 0 {
		p.Sections = Sections
	}
	if p.Section == nil {
		p.Section = ui.NewSignal(p.Sections[0])
	}
	if p.Rev == nil {
		p.Rev = ui.NewSignal[uint64](0)
	}
	if p.TaskActive == nil {
		p.TaskActive = ui.NewSignal(false)
	}
	if p.RefreshText == nil {
		p.RefreshText = ui.NewSignal("")
	}
	return p
}

func header(p Props) {
	meta := ""
	if !p.Narrow {
		meta = p.ProjectTitle
	}
	// The title bar and the section tabs form one header group; the hairline
	// sits under the tab strip instead of between the two rows.
	kit.WorkbenchBarRow(func() {
		kit.WorkbenchHeading(p.UIFont, "世界", meta)
		kit.WorkbenchActions(func() {
			ui.Show(func() bool {
				return p.TaskActive.Get()
			}, func() {
				kit.QuietButton("停止").OnClick(func() {
					if p.OnStop != nil {
						p.OnStop()
					}
				})
			})
			kit.QuietButton("返回创作").OnClick(func() {
				if p.OnBack != nil {
					p.OnBack()
				}
			})
			ui.Dynamic(func() {
				active := p.TaskActive.Get()
				kit.PrimaryButtonHeight("保存", design.ControlHeight).Disabled(active).OnClick(func() {
					if p.OnSave != nil {
						p.OnSave()
					}
				})
			})
		})
	})
}

func subHeader(p Props) {
	ctx := ui.Current()
	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(design.Space2, design.Space6, 0, design.Space6)).Children(func() {
			TabBar(p.Sections, p.Section, p.Narrow, p.OnSelectSection)
		})
		kit.HairlineRule()
		ui.Show(func() bool {
			return p.TaskActive.Get()
		}, func() {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(design.Space2, design.Space6, 0, design.Space6),
				style.Gap(design.Space1),
			).Children(func() {
				ui.Show(func() bool {
					return p.RefreshText.Get() != ""
				}, func() {
					ui.Text(func() string {
						return p.RefreshText.Get()
					}).Style(
						style.FontSize(design.TypeCaptionSize),
						style.LineHeight(design.TypeCaptionLine),
						style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
						style.MaxLines(2),
					)
				})
				kit.SkeletonBar().Style(style.Width(240))
			})
		})
	})
}

// TabBar renders the reactive underline tab strip for the world sections.
func TabBar(sections []Section, selected SectionSelection, narrow bool, onSelect func(Section)) {
	size := design.TypeUISize
	if narrow {
		size = design.TypeSmallSize
	}
	sel := ui.NewSelector(selected)
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(design.Space5),
		style.Align(style.Center),
		style.Wrap(true),
	).Children(func() {
		ui.For(sections, func(section Section) string { return string(section) }, func(section Section) {
			tab := underlineTabReactive(string(section), func() bool {
				return sel.Is(section)
			}, size, design.ControlHeight, design.Space1)
			tab.OnClick(func() {
				if onSelect != nil {
					onSelect(section)
				}
			})
		})
	})
}

func underlineTabReactive(label string, active func() bool, fontSize, height, padX float32) ui.Element {
	c := ui.Current()
	attrs := []style.Attr{
		style.Height(height),
		style.Padding(0, padX),
		style.Radius(0),
		style.Background(style.Transparent),
		style.Pressed(style.Scale(0.97)),
		style.Dynamic(func() style.Attr {
			p := design.For(c.Theme())
			attrs := style.Of(
				style.Hover(style.Background(p.Hover)),
				style.Focused(style.Background(p.Hover)),
			)
			if active() {
				return style.Of(
					attrs,
					style.BorderWidth(0, 0, 2, 0),
					style.BorderColor(p.Accent),
				)
			}
			return style.Of(
				attrs,
				style.BorderWidth(0),
				style.BorderColor(style.Transparent),
			)
		}),
		kit.MotionPress,
	}
	tab := kit.Clickable().Label(label).Role(ui.RoleTab).AccessSelected(active).Style(attrs...).FocusRing(false)
	tab.Children(func() {
		ui.Text(label).Style(
			style.FontSize(fontSize),
			style.MaxLines(1),
			style.Dynamic(func() style.Attr {
				p := design.For(c.Theme())
				weight := 400
				color := p.InkMuted
				if active() {
					weight = 600
					color = p.Ink
				}
				return style.Of(
					style.FontWeight(style.Weight(weight)),
					style.TextColor(color),
				)
			}),
		)
	})
	return tab
}

// SplitPane builds the two-column world layout: the entity index beside the
// detail column on a wide window, stacked in narrow windows.
func SplitPane(narrow bool) ui.Element {
	if narrow {
		return ui.Column().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.MinHeight(0),
			style.Padding(design.Space3, 0, design.Space5, 0),
			style.Gap(design.Space4),
		)
	}
	return ui.Row().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.MinHeight(0),
		style.Padding(design.Space3, 0, design.Space5, 0),
		style.Gap(design.Space4),
		style.Align(style.Stretch),
	)
}

// DetailPane wraps the selected entity's scrollable detail column.
func DetailPane(selected *ui.Signal[int], rev *ui.Signal[uint64], width float32, render func(index int)) {
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(kit.FillScrollStyle).Children(func() {
		ui.Dynamic(func() {
			if rev != nil {
				rev.Get()
			}
			index := 0
			if selected != nil {
				index = selected.Get()
			}
			ui.Column().Style(
				style.Padding(design.Space3, design.Space3, design.Space6, design.Space3),
				style.Gap(design.Space5),
				style.Width(width),
			).Children(func() {
				render(index)
			})
		})
	})
}

// EmptyState renders a full-width card containing the standard empty state.
func EmptyState(glyph *ui.SVG, title, subtitle, actionLabel string, onAction func()) {
	kit.CardMaterial().Style(style.Width(style.Fill)).Children(func() {
		kit.EmptyState(glyph, title, subtitle, actionLabel, onAction)
	})
}

// ModuleHead is a card's header: title, optional dynamic title, hint, state
// pill and trailing actions.
type ModuleHead struct {
	Title      string
	TitleValue func() string
	Hint       string
	State      string
	Actions    func()
}

// ModuleCard renders a full-width card with a ModuleHead.
func ModuleCard(head ModuleHead, body func()) {
	ModulePane(head, body).Style(style.Width(style.Fill))
}

// ModulePane builds the same card while leaving its sizing to the caller.
func ModulePane(head ModuleHead, body func()) ui.Element {
	return kit.CardMaterial().Style(style.MinHeight(0), style.Padding(design.Space5)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(design.Space4)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.NoShrink(true), style.Gap(design.Space1)).Children(func() {
				cardHead(head)
			})
			body()
		})
	})
}

func cardHead(head ModuleHead) {
	c := ui.Current()
	if head.Title != "" || head.TitleValue != nil {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space3)).Children(func() {
			title := ui.Text(head.Title)
			if head.TitleValue != nil {
				title = ui.Text(head.TitleValue)
			}
			title.Style(
				style.FontSize(design.TypeHeadingSize),
				style.FontWeight(600),
				style.LetterSpacing(-0.2),
				style.MaxLines(1),
				style.NoShrink(true),
			)
			if head.State != "" {
				kit.StatusPill(head.State, kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted }))
			}
			ui.Spacer().Style(style.Grow(1))
			if head.Actions != nil {
				head.Actions()
			}
		})
	}
	if head.Hint != "" {
		ui.Text(head.Hint).Style(
			style.FontSize(design.TypeSmallSize),
			style.MaxLines(1),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
		)
	}
}
