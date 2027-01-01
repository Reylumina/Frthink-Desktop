package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/settingsview"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/version"
)

// settingsPage edits providers, writing preferences, archives, storage,
// appearance, and about. The route path selects the active section.
type settingsTab int

const (
	settingsTabProviders settingsTab = iota
	settingsTabWriting
	settingsTabArchive
	settingsTabStorage
	settingsTabAppearance
	settingsTabAbout
)

type settingsTabItem struct {
	tab   settingsTab
	label string
	name  string
}

// settingsTabItems is the single ordered source for the rail, the narrow tab
// row and the /settings query names. MyGo keeps the same page mounted when
// only its query changes, so switching sections swaps the body in place.
var settingsTabItems = []settingsTabItem{
	{tab: settingsTabProviders, label: "连接与模型", name: "providers"},
	{tab: settingsTabWriting, label: "提示词与资料", name: "writing"},
	{tab: settingsTabArchive, label: "存档与备份", name: "archive"},
	{tab: settingsTabStorage, label: "存储与用量", name: "storage"},
	{tab: settingsTabAppearance, label: "外观与交互", name: "appearance"},
	{tab: settingsTabAbout, label: "关于", name: "about"},
}

// settingsController owns the settings tabs, writing preferences, usage reset
// signals, shortcuts drafts and agent profile/approval UI state.
type settingsController struct {
	app *settingsPort

	newShortcutName string
	newShortcutText string
	writingRev      ui.Signal[uint64]
	usageRev        ui.Signal[uint64]
	// agentsRev wakes the agent profile selector and skill editor after
	// profile changes without rebuilding the settings page.
	agentsRev ui.Signal[uint64]
}

type settingsPort struct {
	*appRuntime
	commonUIActions
	appearance   *appearanceController
	archive      *archiveController
	pcCoreCtrl   *pcCoreController
	providerCtrl *providersController
	shelf        *shelfController
	skills       *skillsController
	corpus       *corpusController
	rules        *rulesController
	confirm      *confirmController
}

func newSettingsController(a *settingsPort) *settingsController {
	return &settingsController{app: a}
}

func (c *settingsController) currentSettingsTab() settingsTab {
	a := c.app
	path := a.routePath()
	if strings.HasPrefix(path, "/materials/") {
		return settingsTabWriting
	}
	return settingsTabForName(a.routeQuery("tab"))
}

func settingsTabForName(name string) settingsTab {
	index := slices.IndexFunc(settingsTabItems, func(item settingsTabItem) bool {
		return item.name == name
	})
	if index < 0 {
		return settingsTabProviders
	}
	return settingsTabItems[index].tab
}

func settingsRoute(tab settingsTab) string {
	return "/settings?tab=" + settingsTabItems[tab].name
}

func (c *settingsController) settingsPage() {
	a := c.app
	narrow := isNarrow() || a.pageWidth() < 900
	if narrow {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Padding(Space6, Space5, 0, Space5),
		).Children(func() {
			c.settingsPageHeader()
			c.settingsTabs()
			ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
				ui.DynamicOn(c.currentSettingsTab, c.settingsBody)
			})
			kit.HairlineRule()
			c.settingsFooter()
		})
		return
	}
	// Settings is a section rail beside its content, centered inside a full-bleed
	// paper backdrop so wide windows never show mismatched shell bands on the sides.
	band := a.contentWidth()
	ui.Column().Style(kit.FillAreaStyle).Children(func() {
		ui.Column().Style(
			style.Height(style.Fill),
			style.Width(band),
			style.AlignSelf(style.Center),
			style.Padding(Space6, 0, 0, 0),
		).Children(func() {
			c.settingsPageHeader()
			ui.Row().Style(
				style.Grow(1),
				style.Width(style.Fill),
				style.Align(style.Stretch),
				style.Gap(Space6),
				style.Padding(Space5, 0, 0, 0),
			).Children(func() {
				ui.Column().Style(
					style.Width(224),
					style.Padding(Space1, Space1),
					style.Gap(Space1),
				).Children(func() { c.settingsRail() })
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.DynamicOn(c.currentSettingsTab, c.settingsBody)
				})
			})
			kit.HairlineRule()
			c.settingsFooter()
		})
	})
}

// settingsRail is the vertical section list: glyph, label, and live summary.
// The active highlight changes with the section at once, as a tab selection
// does; a pill gliding between rows would cover the labels it passes.
func (c *settingsController) settingsRail() {
	rail := settingsRail{
		ctrl: c,
		ctx:  ui.Current(),
		sel:  ui.NewSelector(ui.NewMemo(func() settingsTab { return c.currentSettingsTab() })),
	}
	ui.For(settingsTabItems, func(item settingsTabItem) string { return item.name }, rail.renderTab)
}

type settingsRail struct {
	ctrl *settingsController
	ctx  *ui.Context
	sel  *ui.Selector[settingsTab]
}

type railItem struct {
	rail settingsRail
	tab  settingsTabItem
}

func (r settingsRail) renderTab(tabItem settingsTabItem) {
	item := railItem{rail: r, tab: tabItem}
	click := kit.Clickable().Label(item.tab.label).Style(item.itemStyle()...).FocusRing(false)
	click.AccessSelected(item.selected)
	click.Children(item.children)
	click.OnClick(item.open)
}

func (i railItem) selected() bool {
	return i.rail.sel.Is(i.tab.tab)
}

func (i railItem) open() {
	i.rail.ctrl.app.replacePage(settingsRoute(i.tab.tab))
}

func (i railItem) itemStyle() []style.Attr {
	return []style.Attr{
		style.Width(style.Fill),
		style.Height(ControlHeightLarge),
		style.Padding(0, Space3),
		style.Gap(Space3),
		style.Justify(style.Start),
		style.Align(style.Center),
		style.Radius(RadiusControl),
		style.BorderWidth(1),
		style.BorderColor(style.Transparent),
		style.Pressed(style.Scale(0.985)),
		motionPress,
		style.Dynamic(func() style.Attr {
			p := design.For(i.rail.ctx.Theme())
			if i.selected() {
				return style.Attr{}
			}
			return style.Hover(style.Background(p.Hover))
		}),
	}
}

func (i railItem) iconStyle() style.Attr {
	p := design.For(i.rail.ctx.Theme())
	color := p.InkMuted
	if i.selected() {
		color = p.Accent
	}
	return style.TextColor(color)
}

func (i railItem) labelStyle() style.Attr {
	p := design.For(i.rail.ctx.Theme())
	weight := 400
	color := p.InkMuted
	if i.selected() {
		weight = 600
		color = p.Ink
	}
	return style.Of(
		style.FontWeight(style.Weight(weight)),
		style.TextColor(color),
	)
}

func (i railItem) children() {
	ui.Show(i.selected, func() {
		kit.RailSelectionPill(fmt.Sprintf("settings-rail-pill-%d", i.tab.tab))
	})
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space3), style.ZIndex(1)).Children(func() {
		ui.Icon(settingsTabGlyph(i.tab.tab)).Style(
			style.Width(16),
			style.Height(16),
			motionHover,
			style.Dynamic(i.iconStyle),
		)
		keepOneLine(ui.Text(i.tab.label).Style(
			style.FontSize(TypeUISize),
			style.Grow(1),
			style.MinWidth(0),
			motionHover,
			style.Dynamic(i.labelStyle),
		), i.tab.label)
		i.trailing()
	})
}

func (i railItem) trailing() {
	a := i.rail.ctrl.app
	switch i.tab.tab {
	case settingsTabAppearance:
		ui.Text(func() string { return design.ThemeLabel(a.appearance.themeFamily.Get()) }).Style(i.detailStyle()...)
	case settingsTabProviders:
		ui.Text(func() string {
			a.providerCtrl.providerRev.Get()
			return i.rail.ctrl.settingsTabDetail(settingsTabProviders)
		}).Style(i.detailStyle()...)
	default:
		if detail := i.rail.ctrl.settingsTabDetail(i.tab.tab); detail != "" {
			ui.Text(detail).Style(i.detailStyle()...)
		}
	}
}

func (i railItem) detailStyle() []style.Attr {
	return []style.Attr{
		style.FontSize(TypeCaptionSize),
		style.MaxLines(1),
		style.TextColor(kit.DeskColor(i.rail.ctx, func(p design.Palette) style.Color { return p.InkTertiary })),
	}
}

// settingsTabGlyph is the icon each section keeps everywhere in the product.
func settingsTabGlyph(tab settingsTab) *ui.SVG {
	switch tab {
	case settingsTabProviders:
		return iconModel
	case settingsTabWriting:
		return iconPrompt
	case settingsTabArchive:
		return iconArchive
	case settingsTabStorage:
		return iconStorage
	case settingsTabAppearance:
		return iconPalette
	default:
		return iconInfo
	}
}

// settingsTabDetail is the trailing fact on a rail row: what the section holds
// right now, so the author can see the state without opening it.
func (c *settingsController) settingsTabDetail(tab settingsTab) string {
	a := c.app
	switch tab {
	case settingsTabProviders:
		if provider := a.settings.ActiveProvider(); provider != nil {
			return provider.DisplayTitle()
		}
		return "未配置"
	case settingsTabWriting:
		return fmt.Sprintf("%d 个技能", len(a.settings.Skills))
	case settingsTabArchive:
		return fmt.Sprintf("%d 本", a.shelf.countProjects(false))
	case settingsTabAbout:
		return "v" + version.Version
	default:
	}
	return ""
}

// settingsScroll wraps a tab body in the shared scroll column so every
// settings tab keeps the same outer inset and card shadow room.
func settingsScroll(body func()) {
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(Space4, Space3, Space8, Space3), style.Gap(Space5)).Children(body)
	})
}

// settingsBody renders the active tab. Sections switch at once, as tab bar
// sections do; the rail highlight changes with them.
func (c *settingsController) settingsBody(tab settingsTab) {
	ui.Column().Key(fmt.Sprintf("settings-tab:%d", tab)).Style(
		style.Grow(1),
		style.Width(style.Fill),
		style.MinHeight(0),
	).Children(func() {
		c.settingsBodyContent(tab)
	})
}

func (c *settingsController) settingsBodyContent(tab settingsTab) {
	a := c.app
	switch tab {
	case settingsTabWriting:
		c.settingsWritingBody()
	case settingsTabArchive:
		a.archive.settingsArchiveBody()
	case settingsTabStorage:
		a.archive.settingsStorageBody()
	case settingsTabAbout:
		a.archive.settingsAboutBody()
	case settingsTabAppearance:
		settingsScroll(func() {
			moduleCard(moduleHead{Title: "外观与排版"}, func() {
				a.appearance.globalSettings()
			})
			moduleCard(moduleHead{Title: "正文预览"}, func() {
				a.appearance.preview()
			})
			settingsview.ShortcutsCard(appShortcuts)
		})
	default:
		settingsScroll(func() {
			a.providerCtrl.providerStrip()
			ui.Dynamic(func() {
				a.providerCtrl.providerRev.Get()
				a.providerCtrl.providerEditor()
			})
			ruledSectionHead("全局配置", "", nil)
			a.providerCtrl.providerBudgets()
			a.pcCoreCtrl.card()
			ui.Dynamic(func() {
				a.providerCtrl.providerRev.Get()
				a.providerCtrl.taskModelsCard()
			})
		})
	}
}

func (c *settingsController) settingsPageHeader() {
	a := c.app
	ctx := ui.Current()
	title := c.settingsShellTitle()
	subtitle := ""
	if title == "设置" {
		subtitle = "云模型、提示词与本地数据"
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space3), style.Align(style.Center)).Children(func() {
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(Space3), style.Align(style.Baseline)).Children(func() {
			ui.Text(title).Style(
				style.Font(a.uiFontSignal()),
				kit.PageTitleSizeStyle(ctx),
				style.FontWeight(600),
				style.LineHeight(TypeTitleLine),
				style.LetterSpacing(-0.5),
				style.MaxLines(1),
			)
			if subtitle != "" {
				ui.Text(subtitle).Style(
					style.FontSize(TypeSmallSize),
					style.MaxLines(1),
					style.TextColor(kit.DeskColor(ctx, func(p design.Palette) style.Color { return p.InkTertiary })),
				)
			}
		})
		kit.SecondaryButton("返回").OnClick(func() {
			a.goBack("/library")
		})
	})
}

// settingsShellTitle names the active settings page or secondary sub-page.
func (c *settingsController) settingsShellTitle() string {
	path := ui.Untrack(c.app.router.Path)
	switch {
	case strings.HasPrefix(path, "/materials/skills"):
		return "全局预设与技能"
	case strings.HasPrefix(path, "/materials/corpus"):
		return "语料收集库"
	case strings.HasPrefix(path, "/materials/rules"):
		return "长期规则摘要"
	case strings.HasPrefix(path, "/materials/worldbuild"):
		return "世界建立要求"
	case strings.HasPrefix(path, "/materials/prompts"):
		return "提示词集成"
	default:
		return "设置"
	}
}

func (c *settingsController) settingsTabs() {
	a := c.app
	active := ui.NewMemo(func() settingsTab { return c.currentSettingsTab() })
	sel := ui.NewSelector(active)
	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space3), style.Wrap(true)).Children(func() {
			ui.For(settingsTabItems, func(item settingsTabItem) string { return item.name }, func(item settingsTabItem) {
				index := item.tab
				tab := underlineTabReactive(item.label, func() bool {
					return sel.Is(index)
				}, TypeSmallSize, ControlHeightSmall, Space1)
				tab.OnClick(func() {
					a.replacePage(settingsRoute(index))
				})
			})
		})
		kit.HairlineRule()
	})
}

func (c *settingsController) settingsFooter() {
	a := c.app
	ctx := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(Space3),
		style.Align(style.Center),
		style.Padding(Space3, 0),
	).Children(func() {
		kit.PrimaryButton("保存设置").OnClick(func() {
			a.providerCtrl.SaveSettings()
		})
		ui.Show(func() bool {
			a.providerCtrl.providerRev.Get()
			return a.providerCtrl.settingsStatus != ""
		}, func() {
			ui.Text(func() string {
				a.providerCtrl.providerRev.Get()
				return a.providerCtrl.settingsStatus
			}).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(p design.Palette) style.Color { return p.InkMuted })),
			)
		})
		ui.Spacer().Style(style.Grow(1))
		ui.Textf("%s v%s", version.AppName, version.Version).Style(
			style.TextColor(kit.DeskColor(ctx, func(p design.Palette) style.Color { return p.InkTertiary })),
			style.FontSize(TypeCaptionSize),
			style.FontFeatures("tnum"),
		)
	})
}
