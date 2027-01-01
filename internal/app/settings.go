package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	*appLifecycleState
	*appSessionState
	*settingsService
	router       *ui.Router
	appearance   *appearanceController
	archive      *archiveController
	pcCoreCtrl   *pcCoreController
	providerCtrl *providersController
	shelf        *shelfController
	skills       *skillsController
	corpus       *corpusController
	rules        *rulesController
	confirm      *confirmController
	toast        func(string)
	schedule     func()
	save         func() error
	fnReplace    func(string)
	fnGoBack     func(string)
	fnPush       func(string)
	fnPageWidth  func() float32
	fnContent    func() float32
	fnUIFont     func() string
}

func (p *settingsPort) Toast(text string) { p.toast(text) }

func (p *settingsPort) scheduleSettingsSave() { p.schedule() }

func (p *settingsPort) saveNow() error { return p.save() }

func (p *settingsPort) replacePage(path string) { p.fnReplace(path) }

func (p *settingsPort) goBack(path string) { p.fnGoBack(path) }

func (p *settingsPort) pushPage(path string) { p.fnPush(path) }

func (p *settingsPort) pageWidth() float32 { return p.fnPageWidth() }

func (p *settingsPort) contentWidth() float32 { return p.fnContent() }

func (p *settingsPort) uiFontFamily() string { return p.fnUIFont() }

func newSettingsController(a *settingsPort) *settingsController {
	return &settingsController{app: a}
}

func (c *settingsController) currentSettingsTab() settingsTab {
	a := c.app
	path := a.router.Path()
	if strings.HasPrefix(path, "/materials/") {
		return settingsTabWriting
	}
	return settingsTabForName(a.router.Query("tab"))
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
	a := c.app
	ctx := ui.Current()
	active := ui.NewMemo(func() settingsTab { return c.currentSettingsTab() })
	sel := ui.NewSelector(active)
	ui.For(settingsTabItems, func(item settingsTabItem) string { return item.name }, func(tabItem settingsTabItem) {
		index := tabItem.tab
		label := tabItem.label
		itemStyle := []style.Attr{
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
				p := design.For(ctx.Theme())
				if sel.Is(index) {
					return style.Attr{}
				}
				return style.Hover(style.Background(p.Hover))
			}),
		}
		item := kit.Clickable().Label(label).Style(itemStyle...).FocusRing(false)
		item.AccessSelected(func() bool { return sel.Is(index) })
		item.Children(func() {
			ui.Show(func() bool { return sel.Is(index) }, func() {
				kit.RailSelectionPill(fmt.Sprintf("settings-rail-pill-%d", index))
			})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space3), style.ZIndex(1)).Children(func() {
				ui.Icon(settingsTabGlyph(index)).Style(
					style.Width(16),
					style.Height(16),
					motionHover,
					style.Dynamic(func() style.Attr {
						p := design.For(ctx.Theme())
						color := p.InkMuted
						if sel.Is(index) {
							color = p.Accent
						}
						return style.TextColor(color)
					}),
				)
				keepOneLine(ui.Text(label).Style(
					style.FontSize(TypeUISize),
					style.Grow(1),
					style.MinWidth(0),
					motionHover,
					style.Dynamic(func() style.Attr {
						p := design.For(ctx.Theme())
						weight := 400
						color := p.InkMuted
						if sel.Is(index) {
							weight = 600
							color = p.Ink
						}
						return style.Of(
							style.FontWeight(style.Weight(weight)),
							style.TextColor(color),
						)
					}),
				), label)
				switch index {
				case settingsTabAppearance:
					ui.Text(func() string { return design.ThemeLabel(a.appearance.themeFamily.Get()) }).Style(
						style.FontSize(TypeCaptionSize),
						style.MaxLines(1),
						style.TextColor(kit.DeskColor(ctx, func(p design.Palette) style.Color { return p.InkTertiary })),
					)
				case settingsTabProviders:
					ui.Text(func() string {
						a.providerCtrl.providerRev.Get()
						return c.settingsTabDetail(settingsTabProviders)
					}).Style(
						style.FontSize(TypeCaptionSize),
						style.MaxLines(1),
						style.TextColor(kit.DeskColor(ctx, func(p design.Palette) style.Color { return p.InkTertiary })),
					)
				default:
					if detail := c.settingsTabDetail(index); detail != "" {
						ui.Text(detail).Style(
							style.FontSize(TypeCaptionSize),
							style.MaxLines(1),
							style.TextColor(kit.DeskColor(ctx, func(p design.Palette) style.Color { return p.InkTertiary })),
						)
					}
				}
			})
		})
		item.OnClick(func() {
			a.replacePage(settingsRoute(index))
		})
	})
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
			a.appearance.shortcutsCard()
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
				style.Font(a.uiFontFamily()),
				pageTitleSizeStyle(ctx),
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
