package app

import (
	"fmt"
	"strings"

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
	switch {
	case strings.HasPrefix(a.router.Path(), "/skills"):
		a.settingsTabState = settingsTabWriting
	case strings.HasPrefix(a.router.Path(), "/materials"):
		a.settingsTabState = settingsTabWriting
	case strings.HasPrefix(a.router.Path(), "/archive"):
		a.settingsTabState = settingsTabArchive
	case strings.HasPrefix(a.router.Path(), "/storage"):
		a.settingsTabState = settingsTabStorage
	case strings.HasPrefix(a.router.Path(), "/appearance"):
		a.settingsTabState = settingsTabAppearance
	case strings.HasPrefix(a.router.Path(), "/about"):
		a.settingsTabState = settingsTabAbout
	}
	return a.settingsTabState
}

func (a *App) settingsPage(c *ui.Context) {
	tab := a.currentSettingsTab()
	narrow := isNarrow(c) || a.pageWidth(c) < 900
	if narrow {
		ui.Column(c).Fill().
			Padding(Space6, Space5, 0, Space5).Children(func() {
			a.settingsPageHeader(c)
			a.settingsTabs(c, tab)
			ui.Column(c).Grow(1).MinHeight(0).Children(func() { a.settingsBody(c, tab, true) })
			divider(c)
			a.settingsFooter(c)
		})
		return
	}
	// Settings is a section rail beside its content, centered inside a full-bleed
	// paper backdrop so wide windows never show mismatched shell bands on the sides.
	band := a.contentWidth(c)
	ui.Column(c).Fill().Children(func() {
		ui.Column(c).FillHeight().Width(band).AlignSelf(ui.Center).Padding(Space6, 0, 0, 0).Children(func() {
			a.settingsPageHeader(c)
			ui.Row(c).Grow(1).FillWidth().AlignItems(ui.Stretch).Gap(Space6).Padding(Space5, 0, 0, 0).Children(func() {
				ui.Column(c).Width(224).Padding(Space1, Space1).Gap(Space1).Children(func() { a.settingsRail(c, tab) })
				ui.Column(c).Grow(1).MinWidth(0).Children(func() { a.settingsBody(c, tab, false) })
			})
			divider(c)
			a.settingsFooter(c)
		})
	})
}

// settingsRail is the vertical section list: glyph, label, and live summary.
// The active highlight changes with the section at once, as a tab selection
// does; a pill gliding between rows would cover the labels it passes.
func (a *App) settingsRail(c *ui.Context, activeTab settingsTab) {
	t := c.Theme()
	p := deskPalette(t)
	dy, blur, shadow := elevation(p, 1)
	for i, label := range settingsTabLabels {
		index := settingsTab(i)
		active := index == activeTab
		item := clickableBase(c).Label(label).FillWidth().Height(ControlHeightLarge).
			Padding(0, Space3).Gap(Space3).Justify(ui.Start).AlignItems(ui.Center).
			Radius(RadiusControl).Border(1, ui.Transparent).FocusRing(false).Transition(motionPress)
		if !active && item.Hovered() {
			item.Background(p.Hover)
		}
		if item.Pressed() {
			item.Scale(0.985, 0.985)
		}
		item.Children(func() {
			if active {
				pill := ui.Box(c).Key("settings-rail-pill").Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(0).Radius(RadiusControl).
					IgnoreInput(true).
					Background(p.Sheet).Border(1, p.Edge).InsetShadow(0, 1, 0, 0, p.Rim)
				if !t.Dark {
					pill.Shadow(0, dy, blur, 0, shadow)
				}
			}
			color, weight := p.InkMuted, 400
			iconColor := p.InkMuted
			if active {
				color, weight = p.Ink, 600
				iconColor = p.Accent
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).ZIndex(1).Children(func() {
				ui.Icon(c, settingsTabGlyph(index)).Size(16, 16).TextColor(iconColor).Transition(motionHover)
				keepOneLine(ui.Text(c, label).FontSize(TypeUISize).FontWeight(weight).TextColor(color).Grow(1).MinWidth(0).Transition(motionHover), label)
				if detail := a.settingsTabDetail(index); detail != "" {
					ui.Text(c, detail).FontSize(TypeCaptionSize).TextColor(p.InkTertiary).MaxLines(1)
				}
			})
		})
		if item.Clicked() && !active {
			a.switchSettingsTab(index)
		}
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
	case settingsTabAppearance:
		return design.ThemeLabel(design.ThemeName(a.settings.ThemeName))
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
func settingsScroll(c *ui.Context, body func()) {
	ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).Children(func() {
		ui.Column(c).FillWidth().Padding(Space4, Space3, Space8, Space3).Gap(Space5).Children(body)
	})
}

// settingsBody renders the active tab. Sections switch at once, as tab bar
// sections do; the rail highlight changes with them.
func (a *App) settingsBody(c *ui.Context, tab settingsTab, narrow bool) {
	ui.Column(c).Key(fmt.Sprintf("settings-tab:%d", tab)).Grow(1).FillWidth().MinHeight(0).Children(func() {
		a.settingsBodyContent(c, tab, narrow)
	})
}

func (a *App) settingsBodyContent(c *ui.Context, tab settingsTab, _ bool) {
	switch tab {
	case settingsTabWriting:
		a.settingsWritingBody(c)
	case settingsTabArchive:
		a.settingsArchiveBody(c)
	case settingsTabStorage:
		a.settingsStorageBody(c)
	case settingsTabAbout:
		a.settingsAboutBody(c)
	case settingsTabAppearance:
		settingsScroll(c, func() {
			moduleCard(c, moduleHead{Title: "外观与排版", Hint: "主题、字体与阅读版式实时生效。"}, func() {
				a.globalSettings(c)
			})
			moduleCard(c, moduleHead{Title: "正文预览"}, func() {
				a.appearancePreview(c)
			})
			a.shortcutsCard(c)
		})
	default:
		settingsScroll(c, func() {
			a.providerStrip(c)
			a.providerEditor(c)
			ruledSectionHead(c, "全局配置", "", nil)
			a.taskModelsCard(c)
			a.providerBudgets(c)
			a.pcCoreCard(c)
		})
	}
}

// appearancePreview renders sample prose at the current body size, line
// height, and paragraph gap so typography sliders update a live sample.

func (a *App) settingsPageHeader(c *ui.Context) {
	p := deskPalette(c.Theme())
	title := a.settingsShellTitle()
	subtitle := ""
	if title == "设置" {
		subtitle = "云模型、提示词与本地数据"
	}
	ui.Row(c).FillWidth().Gap(Space3).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(Space3).AlignItems(ui.Baseline).Children(func() {
			ui.Text(c, title).Font(a.uiFontFamily()).FontSize(pageTitleSize(c)).FontWeight(600).
				LineHeight(TypeTitleLine).LetterSpacing(-0.5).MaxLines(1)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(TypeSmallSize).TextColor(p.InkTertiary).MaxLines(1)
			}
		})
		if secondaryButton(c, "返回").Clicked() {
			a.goBack("/library")
		}
	})
}

// settingsShellTitle names the active settings page or secondary sub-page.
func (a *App) settingsShellTitle() string {
	path := a.router.Path()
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

func (a *App) settingsTabs(c *ui.Context, activeTab settingsTab) {
	index := int(activeTab)
	ui.Column(c).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Gap(Space3).Wrap().Children(func() {
			for i, label := range settingsTabLabels {
				active := i == index
				tab := underlineTab(c, label, active, TypeSmallSize, ControlHeightSmall, Space1)
				if tab.Clicked() && i != index {
					a.switchSettingsTab(settingsTab(i))
				}
			}
		})
		divider(c)
	})
}

func (a *App) settingsFooter(c *ui.Context) {
	p := deskPalette(c.Theme())
	ui.Row(c).FillWidth().Gap(Space3).AlignItems(ui.Center).Padding(Space3, 0).Children(func() {
		if primaryButton(c, "保存设置").Clicked() {
			a.SaveSettings()
		}
		if a.settingsStatus != "" {
			ui.Text(c, a.settingsStatus).TextColor(p.InkMuted).FontSize(TypeCaptionSize)
		}
		ui.Spacer(c).Grow(1)
		ui.Text(c, fmt.Sprintf("%s v%s", version.AppName, version.Version)).
			TextColor(p.InkTertiary).FontSize(TypeCaptionSize).FontFeatures("tnum")
	})
}
