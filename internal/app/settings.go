package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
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

var settingsTabLabels = []string{"连接与模型", "提示词与资料", "存档与备份", "存储与用量", "外观与交互", "关于"}

// settingsTabNames are the stable names used in notes and tests. The six
// sections share the /settings page; the active one lives in settingsTabState
// so a click swaps the body in place, keeps the rail mounted and does not run
// a router transition.
var settingsTabNames = []string{"providers", "writing", "archive", "storage", "appearance", "about"}

func (a *App) currentSettingsTab() settingsTab {
	path := ui.Untrack(a.router.Path)
	switch {
	case strings.HasPrefix(path, "/skills"):
		a.settingsTabState = settingsTabWriting
	case strings.HasPrefix(path, "/materials"):
		a.settingsTabState = settingsTabWriting
	case strings.HasPrefix(path, "/archive"):
		a.settingsTabState = settingsTabArchive
	case strings.HasPrefix(path, "/storage"):
		a.settingsTabState = settingsTabStorage
	case strings.HasPrefix(path, "/appearance"):
		a.settingsTabState = settingsTabAppearance
	case strings.HasPrefix(path, "/about"):
		a.settingsTabState = settingsTabAbout
	}
	return a.settingsTabState
}

func (a *App) settingsPage() {
	tab := a.currentSettingsTab()
	narrow := isNarrow() || a.pageWidth() < 900
	if narrow {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Padding(Space6, Space5, 0, Space5),
		).Children(func() {
			a.settingsPageHeader()
			a.settingsTabs(tab)
			ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() { a.settingsBody(tab, true) })
			divider()
			a.settingsFooter()
		})
		return
	}
	// Settings is a section rail beside its content, centered inside a full-bleed
	// paper backdrop so wide windows never show mismatched shell bands on the sides.
	band := a.contentWidth()
	ui.Column().Style(fillAreaStyle).Children(func() {
		ui.Column().Style(
			style.Height(style.Fill),
			style.Width(band),
			style.AlignSelf(style.Center),
			style.Padding(Space6, 0, 0, 0),
		).Children(func() {
			a.settingsPageHeader()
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
				).Children(func() { a.settingsRail(tab) })
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() { a.settingsBody(tab, false) })
			})
			divider()
			a.settingsFooter()
		})
	})
}

// settingsRail is the vertical section list: glyph, label, and live summary.
// The active highlight changes with the section at once, as a tab selection
// does; a pill gliding between rows would cover the labels it passes.
func (a *App) settingsRail(activeTab settingsTab) {
	c := ui.Current()
	for i, label := range settingsTabLabels {
		index := settingsTab(i)
		active := index == activeTab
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
		}
		if !active {
			itemStyle = append(itemStyle, deskStyle(c, func(p design.Palette) style.Attr {
				return style.Hover(style.Background(p.Hover))
			}))
		}
		item := clickableBase().Label(label).Style(itemStyle...).FocusRing(false)
		item.Children(func() {
			if active {
				railSelectionPill("settings-rail-pill")
			}
			weight := 400
			if active {
				weight = 600
			}
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space3), style.ZIndex(1)).Children(func() {
				ui.Icon(settingsTabGlyph(index)).Style(
					style.Width(16),
					style.Height(16),
					motionHover,
					deskStyle(c, func(p design.Palette) style.Attr {
						iconColor := p.InkMuted
						if active {
							iconColor = p.Accent
						}
						return style.TextColor(iconColor)
					}),
				)
				keepOneLine(ui.Text(label).Style(
					style.FontSize(TypeUISize),
					style.FontWeight(style.Weight(weight)),
					style.Grow(1),
					style.MinWidth(0),
					motionHover,
					deskStyle(c, func(p design.Palette) style.Attr {
						color := p.InkMuted
						if active {
							color = p.Ink
						}
						return style.TextColor(color)
					}),
				), label)
				if index == settingsTabAppearance {
					ui.Dynamic(func() {
						detail := design.ThemeLabel(a.themeFamily.Get())
						ui.Text(detail).Style(
							style.FontSize(TypeCaptionSize),
							style.MaxLines(1),
							style.TextColor(deskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
						)
					})
				} else if detail := a.settingsTabDetail(index); detail != "" {
					ui.Text(detail).Style(
						style.FontSize(TypeCaptionSize),
						style.MaxLines(1),
						style.TextColor(deskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
					)
				}
			})
		})
		item.OnClick(func() {
			if !active {
				a.switchSettingsTab(index)
			}
		})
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
func (a *App) settingsTabDetail(tab settingsTab) string {
	switch tab {
	case settingsTabProviders:
		if provider := a.settings.ActiveProvider(); provider != nil {
			return provider.DisplayTitle()
		}
		return "未配置"
	case settingsTabWriting:
		return fmt.Sprintf("%d 个技能", len(a.settings.Skills))
	case settingsTabArchive:
		return fmt.Sprintf("%d 本", a.countProjects(false))
	case settingsTabAbout:
		return "v" + version.Version
	}
	return ""
}

// switchSettingsTab is the one place the six settings sections are named, so
// the rail and the narrow category row cannot drift apart. The section is app
// state, not a route: the page stays mounted, the rail keeps the focus and the
// body swaps without a page transition. Deep links such as /materials/skills
// and /archive still select their section through currentSettingsTab.
func (a *App) switchSettingsTab(tab settingsTab) {
	if int(tab) < 0 || int(tab) >= len(settingsTabNames) {
		return
	}
	a.settingsTabState = tab
	if a.router.Path() != "/settings" {
		a.replacePage("/settings")
		return
	}
	a.Invalidate()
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
func (a *App) settingsBody(tab settingsTab, narrow bool) {
	ui.Column().Key(fmt.Sprintf("settings-tab:%d", tab)).Style(
		style.Grow(1),
		style.Width(style.Fill),
		style.MinHeight(0),
	).Children(func() {
		a.settingsBodyContent(tab, narrow)
	})
}

func (a *App) settingsBodyContent(tab settingsTab, _ bool) {
	switch tab {
	case settingsTabWriting:
		a.settingsWritingBody()
	case settingsTabArchive:
		a.settingsArchiveBody()
	case settingsTabStorage:
		a.settingsStorageBody()
	case settingsTabAbout:
		a.settingsAboutBody()
	case settingsTabAppearance:
		settingsScroll(func() {
			moduleCard(moduleHead{Title: "外观与排版"}, func() {
				a.globalSettings()
			})
			moduleCard(moduleHead{Title: "正文预览"}, func() {
				a.appearancePreview()
			})
			a.shortcutsCard()
		})
	default:
		settingsScroll(func() {
			a.providerStrip()
			a.providerEditor()
			ruledSectionHead("全局配置", "", nil)
			a.taskModelsCard()
			a.providerBudgets()
			a.pcCoreCard()
		})
	}
}

func (a *App) settingsPageHeader() {
	c := ui.Current()
	title := a.settingsShellTitle()
	subtitle := ""
	if title == "设置" {
		subtitle = "云模型、提示词与本地数据"
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space3), style.Align(style.Center)).Children(func() {
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(Space3), style.Align(style.Baseline)).Children(func() {
			ui.Text(title).Style(
				style.Font(a.uiFontFamily()),
				pageTitleSizeStyle(c),
				style.FontWeight(600),
				style.LineHeight(TypeTitleLine),
				style.LetterSpacing(-0.5),
				style.MaxLines(1),
			)
			if subtitle != "" {
				ui.Text(subtitle).Style(
					style.FontSize(TypeSmallSize),
					style.MaxLines(1),
					style.TextColor(deskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
				)
			}
		})
		secondaryButton("返回").OnClick(func() {
			a.goBack("/library")
		})
	})
}

// settingsShellTitle names the active settings page or secondary sub-page.
func (a *App) settingsShellTitle() string {
	path := ui.Untrack(a.router.Path)
	switch {
	case strings.HasPrefix(path, "/materials/skills"), strings.HasPrefix(path, "/skills"):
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

func (a *App) settingsTabs(activeTab settingsTab) {
	index := int(activeTab)
	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space3), style.Wrap(true)).Children(func() {
			for i, label := range settingsTabLabels {
				active := i == index
				tab := underlineTab(label, active, TypeSmallSize, ControlHeightSmall, Space1)
				tab.OnClick(func() {
					if i != index {
						a.switchSettingsTab(settingsTab(i))
					}
				})
			}
		})
		divider()
	})
}

func (a *App) settingsFooter() {
	c := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(Space3),
		style.Align(style.Center),
		style.Padding(Space3, 0),
	).Children(func() {
		primaryButton("保存设置").OnClick(func() {
			a.SaveSettings()
		})
		if a.settingsStatus != "" {
			ui.Text(a.settingsStatus).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			)
		}
		ui.Spacer().Style(style.Grow(1))
		ui.Textf("%s v%s", version.AppName, version.Version).Style(
			style.TextColor(deskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
			style.FontSize(TypeCaptionSize),
			style.FontFeatures("tnum"),
		)
	})
}
