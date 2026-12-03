package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/version"
)

// settingsPage edits providers, global preferences, archives, storage and the
// prompt library. The categories and their order follow the iOS settings list:
// connection, prompts, archive, storage, appearance, about. The path chooses
// the visible category, so the old /skills link keeps working.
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

func (a *App) currentSettingsTab() settingsTab {
	switch {
	case strings.HasPrefix(a.router.Path(), "/skills"):
		return settingsTabWriting
	case strings.HasPrefix(a.router.Path(), "/materials"):
		return settingsTabWriting
	case strings.HasPrefix(a.router.Path(), "/archive"):
		return settingsTabArchive
	case strings.HasPrefix(a.router.Path(), "/storage"):
		return settingsTabStorage
	case strings.HasPrefix(a.router.Path(), "/appearance"):
		return settingsTabAppearance
	case strings.HasPrefix(a.router.Path(), "/about"):
		return settingsTabAbout
	default:
		return settingsTabProviders
	}
}

func (a *App) settingsPage(c *ui.Context) {
	tab := a.currentSettingsTab()
	narrow := isNarrow(c) || a.pageWidth(c) < 900
	if narrow {
		ui.Column(c).Fill().Background(deskPalette(c.Theme()).Paper).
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
	band := a.pageWidth(c) - 96
	if band > 1200 {
		band = 1200
	}
	p := deskPalette(c.Theme())
	ui.Column(c).Fill().Background(p.Paper).Children(func() {
		ui.Column(c).FillHeight().Width(band).AlignSelf(ui.Center).Padding(Space6, 0, 0, 0).Children(func() {
			a.settingsPageHeader(c)
			ui.Row(c).Grow(1).FillWidth().AlignItems(ui.Stretch).Gap(Space6).Padding(Space4, 0, 0, 0).Children(func() {
				ui.Column(c).Width(224).Gap(Space1).Children(func() { a.settingsRail(c, tab) })
				ui.Box(c).Width(1).FillHeight().Background(p.RuleStrong)
				ui.Column(c).Grow(1).MinWidth(0).Children(func() { a.settingsBody(c, tab, false) })
			})
			divider(c)
			a.settingsFooter(c)
		})
	})
}

// settingsRail is the vertical section list. Each row carries the glyph that
// names the section at a glance, the label, and the one fact worth knowing
// before opening it — the same shape the iOS settings list uses.
func (a *App) settingsRail(c *ui.Context, activeTab settingsTab) {
	p := deskPalette(c.Theme())
	dy, blur, shadow := elevation(p, 1)
	for i, label := range settingsTabLabels {
		index := settingsTab(i)
		item := clickableBase(c).Label(label).FillWidth().Height(ControlHeightLarge).
			Padding(0, Space3).Gap(Space3).Justify(ui.Start).AlignItems(ui.Center).
			Radius(RadiusControl).Border(1, ui.Transparent).FocusRing(false).Transition(motionPress)
		if index == activeTab {
			item.Background(p.Sheet).BorderColor(p.Edge).Shadow(0, dy, blur, 0, shadow)
		} else if item.Hovered() {
			item.Background(p.Hover)
		}
		item.Children(func() {
			color, weight := p.InkMuted, 400
			iconColor := p.InkMuted
			tileBg := p.Field
			if index == activeTab {
				color, weight = p.Ink, 600
				iconColor = p.Accent
				tileBg = p.Accent.Alpha(0.14)
			}
			ui.Box(c).Size(26, 26).Radius(RadiusTight).Background(tileBg).Center().Children(func() {
				ui.Icon(c, settingsTabGlyph(index)).Size(14, 14).TextColor(iconColor)
			})
			keepOneLine(ui.Text(c, label).FontSize(TypeUISize).FontWeight(weight).TextColor(color).Grow(1).MinWidth(0), label)
			if detail := a.settingsTabDetail(index); detail != "" {
				ui.Text(c, detail).FontSize(TypeCaptionSize).TextColor(p.InkTertiary).MaxLines(1)
			}
		})
		if item.Clicked() && index != activeTab {
			a.switchSettingsTab(index)
		}
	}
}

// settingsTabGlyph is the icon each section keeps everywhere in the product.
func settingsTabGlyph(tab settingsTab) *ui.SVG {
	switch tab {
	case settingsTabProviders:
		return iconGlobe
	case settingsTabWriting:
		return iconBook
	case settingsTabArchive:
		return iconArchive
	case settingsTabStorage:
		return iconFolder
	case settingsTabAppearance:
		return iconSliders
	default:
		return iconGear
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
		return fmt.Sprintf("%d 本", len(a.visibleProjects(false)))
	case settingsTabAppearance:
		return design.ThemeLabel(design.ThemeName(a.settings.ThemeName))
	case settingsTabAbout:
		return "v" + version.Version
	}
	return ""
}

// switchSettingsTab is the one place the six settings routes are named, so the rail and the
// narrow category row cannot drift apart.
func (a *App) switchSettingsTab(tab settingsTab) {
	switch tab {
	case settingsTabProviders:
		a.router.Replace("/settings")
	case settingsTabWriting:
		a.router.Replace("/materials")
	case settingsTabArchive:
		a.router.Replace("/archive")
	case settingsTabStorage:
		a.router.Replace("/storage")
	case settingsTabAppearance:
		a.router.Replace("/appearance")
	case settingsTabAbout:
		a.router.Replace("/about")
	}
}

// settingsBody renders the active tab. The writing tab stacks its modules in one
// scroll; the appearance tab shows its preview beside the controls when there is
// room and below them when there is not.
func (a *App) settingsBody(c *ui.Context, tab settingsTab, narrow bool) {
	ui.Column(c).Key(fmt.Sprintf("settings-tab:%d", tab)).Grow(1).FillWidth().MinHeight(0).
		Transition(motionTabSwap).Children(func() {
		a.settingsBodyContent(c, tab, narrow)
	})
}

func (a *App) settingsBodyContent(c *ui.Context, tab settingsTab, narrow bool) {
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
		if narrow {
			content := ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).Children(func() {
				ui.Column(c).FillWidth().Gap(Space4).Children(func() {
					card(c).Padding(Space4).Gap(Space3).Children(func() { a.globalSettings(c) })
					a.appearancePreview(c)
					a.shortcutsCard(c)
				})
			})
			scrollFade(content)
			return
		}
		content := ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(Space2, Space2, Space6, Space2).Gap(Space4).Children(func() {
				card(c).Padding(Space6).Gap(Space5).Children(func() {
					a.globalSettings(c)
					divider(c)
					a.appearancePreview(c)
				})
				a.shortcutsCard(c)
			})
		})
		scrollFade(content)
	default:
		a.providerStrip(c)
		// The two provider modules are the page's content, not cards inside a page card.
		// Wrapping them in a third surface produced a sheet, a rule and a second sheet
		// before the eye reached the fields.
		content := ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(Space4, 0, Space5, 0).Gap(Space5).Children(func() {
				a.providerCurrentCard(c)
				a.providerEditor(c)
				a.taskModelsCard(c)
				a.providerBudgets(c)
				a.pcCoreCard(c)
			})
		})
		scrollFade(content)
	}
}

// appearancePreview renders the manuscript at the current body size, line
// height and paragraph gap, so the sliders above change something visible.
// The passage is longer than the card used to show, so the page itself
// scrolls; a scroll region inside the card would have needed a second wheel
// target that the page's own scroll swallows.
func (a *App) appearancePreview(c *ui.Context) {
	theme := c.Theme()
	ui.Column(c).FillWidth().Gap(Space3).Children(func() {
		ui.Text(c, "正文预览").FontSize(TypeSmallSize).FontWeight(600)
		ui.Column(c).FillWidth().Gap(float32(a.settings.ParagraphGap)).Children(func() {
			for _, paragraph := range appearanceSampleProse {
				ui.Text(c, paragraph).
					Font(a.readerFontFamily()).
					FontSize(float32(a.settings.BodyFontSize)).
					LineHeight(float32(a.settings.ReaderLineHeight)).
					TextColor(theme.Text)
			}
		})
	})
}

// shortcutsCard lists the window's key bindings. Every row is a binding the app
// registers in its view; nothing here is aspirational.
func (a *App) shortcutsCard(c *ui.Context) {
	p := deskPalette(c.Theme())
	moduleCard(c, moduleHead{Title: "快捷键", Hint: "Windows 与 Linux 用 Ctrl，macOS 用 ⌘。"}, func() {
		for i, row := range appShortcuts {
			if i > 0 {
				divider(c)
			}
			ui.Row(c).FillWidth().Height(32).AlignItems(ui.Center).Gap(Space3).Children(func() {
				ui.Text(c, row.action).FontSize(TypeUISize).TextColor(p.Ink).Grow(1).MaxLines(1)
				ui.Text(c, row.keys).FontSize(TypeCaptionSize).TextColor(p.InkMuted)
			})
		}
	})
}

// appShortcuts mirrors the bindings registered in App.View. A new shortcut
// belongs here in the same change, or the card starts lying.
var appShortcuts = []struct{ keys, action string }{
	{"Ctrl + B", "收起或展开侧边栏"},
	{"Ctrl + Shift + B", "收起或展开结构栏"},
	{"Ctrl + Shift + F", "专注模式"},
	{"Ctrl + K", "命令面板"},
	{"Ctrl + S", "保存"},
	{"Ctrl + ,", "设置"},
	{"Ctrl + 1", "创作"},
	{"Ctrl + 2", "阅读"},
}

func (a *App) settingsPageHeader(c *ui.Context) {
	pageHeader(c, "", a.settingsShellTitle(), "", nil)
}

// settingsShellTitle names the page the navigation stack is on, as the iOS
// navigation title does when a settings category opens a secondary page.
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
	theme := c.Theme()
	index := int(activeTab)
	// Six categories do not fit a segmented track on a 640 DIP window, so the
	// narrow shell uses the same wrapped row of category pills the world page
	// uses for its sections.
	ui.Row(c).FillWidth().Gap(Space1).Wrap().Children(func() {
		for i, label := range settingsTabLabels {
			active := i == index
			tab := clickableBase(c).Label(label).Role(ui.RoleTab).AccessSelected(active).
				Height(ControlHeightSmall).Padding(0, Space3).Radius(RadiusPill).
				Background(ui.Transparent).Transition(motionPress)
			if active {
				tab.Background(deskPalette(theme).Selected)
			} else if tab.Hovered() {
				tab.Background(deskPalette(theme).Hover)
			}
			tab.Children(func() {
				color := theme.TextMuted
				weight := 400
				if active {
					color = theme.Text
					weight = 600
				}
				ui.Text(c, label).FontSize(TypeSmallSize).FontWeight(weight).TextColor(color)
			})
			if tab.Clicked() && i != index {
				a.switchSettingsTab(settingsTab(i))
			}
		}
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

func (a *App) globalSettings(c *ui.Context) {
	ui.Column(c).Gap(Space4).Children(func() {
		// Appearance and family are one decision — what the desk looks like — so
		// they sit closer to each other than anything else on the page.
		ui.Column(c).Gap(Space3).Children(func() {
			a.themeRow(c)
			a.themeSwatchStrip(c)
			a.readerFontRow(c)
			a.motionFrameRateRow(c)
		})
		divider(c)
		ui.Column(c).Gap(Space4).Children(func() {
			settingSlider(c, "正文字号", fmt.Sprintf("%.0f pt", a.settings.BodyFontSize), func() {
				size := a.settings.BodyFontSize
				notchSlider(c, &size, models.MinBodyFontSize, models.MaxBodyFontSize, 1)
				if size != a.settings.BodyFontSize {
					a.settings.BodyFontSize = size
				}
			}).FillWidth()
			settingSlider(c, "行间距", fmt.Sprintf("%.1f", a.settings.ReaderLineHeight), func() {
				lineHeight := a.settings.ReaderLineHeight
				notchSlider(c, &lineHeight, models.MinReaderLineHeight, models.MaxReaderLineHeight, 0.1)
				if lineHeight != a.settings.ReaderLineHeight {
					a.settings.ReaderLineHeight = lineHeight
				}
			}).FillWidth()
			settingSlider(c, "段落间距", fmt.Sprintf("%.0f", a.settings.ParagraphGap), func() {
				gap := a.settings.ParagraphGap
				notchSlider(c, &gap, 0, 24, 1)
				if gap != a.settings.ParagraphGap {
					a.settings.ParagraphGap = gap
				}
			}).FillWidth()
		})
	})
}

// themeRow is the one appearance decision: a light or dark rendering of one of
// the six desks, named together as "浅色 · 云舞净白". There is no 跟随系统
// entry; an archive written by an older build still follows the system until
// the author picks one of the two renderings.
func (a *App) themeRow(c *ui.Context) {
	appearance := a.themeAppearance(c)
	family := design.ThemeLabel(design.ThemeName(a.settings.ThemeName))
	if family == "" {
		family = design.ThemeLabel(design.ThemeEditorial)
	}
	current := appearance + " · " + family
	options := make([]string, 0, 2+len(design.ThemeNames()))
	options = append(options, "浅色", "深色")
	options = append(options, familyLabels()...)
	choice := current
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Children(func() {
		ui.Text(c, "主题").FontSize(TypeSmallSize).Grow(1).MinWidth(0)
		ui.Column(c).Width(200).Children(func() {
			selectField(c, &choice, options, func(label string) string { return label }, 0, ControlHeightComfort)
		})
	})
	if choice == current {
		return
	}
	switch {
	case themeNameFromLabel(choice) != "":
		a.settings.ThemeName = string(themeNameFromLabel(choice))
	case choice == "浅色":
		a.settings.Theme = models.ThemeLight
	case choice == "深色":
		a.settings.Theme = models.ThemeDark
	}
	a.scheduleSettingsSave()
	if a.window != nil {
		a.Update(a.ApplyTheme)
	}
}

func (a *App) readerFontRow(c *ui.Context) {
	choices := models.AllReaderFontChoices()
	labels := make([]string, len(choices))
	current := a.settings.ReaderFont.Title()
	if current == "" {
		current = models.ReaderFontSystemDefault.Title()
	}
	for i, ch := range choices {
		labels[i] = ch.Title()
	}
	selected := current
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Children(func() {
		ui.Text(c, "阅读字体").FontSize(TypeSmallSize).Grow(1).MinWidth(0)
		ui.Column(c).Width(200).Children(func() {
			selectField(c, &selected, labels, func(label string) string { return label }, 0, ControlHeightComfort)
		})
	})
	if selected == current {
		return
	}
	for _, ch := range choices {
		if ch.Title() == selected {
			a.settings.ReaderFont = ch
			a.scheduleSettingsSave()
			break
		}
	}
}

func (a *App) motionFrameRateRow(c *ui.Context) {
	choices := []models.MotionFrameRate{models.MotionFPS60, models.MotionFPS120}
	labels := make([]string, len(choices))
	current := a.settings.MotionFrameRate.Title()
	for i, ch := range choices {
		labels[i] = ch.Title()
	}
	selected := current
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Children(func() {
		ui.Text(c, "界面动画帧率").FontSize(TypeSmallSize).Grow(1).MinWidth(0)
		ui.Column(c).Width(200).Children(func() {
			selectField(c, &selected, labels, func(label string) string { return label }, 0, ControlHeightComfort)
		})
	})
	if selected == current {
		return
	}
	for _, ch := range choices {
		if ch.Title() == selected {
			a.settings.MotionFrameRate = ch
			a.settings.LimitAnimationFrameRate = ch == models.MotionFPS60
			a.scheduleSettingsSave()
			break
		}
	}
}

func (a *App) themeSwatchStrip(c *ui.Context) {
	p := deskPalette(c.Theme())
	dark := c.Theme().Dark
	activeName := design.ThemeName(a.settings.ThemeName)
	if !design.KnownTheme(string(activeName)) {
		activeName = design.ThemeEditorial
	}
	ui.Row(c).FillWidth().Gap(Space2).Wrap().Children(func() {
		for _, name := range design.ThemeNames() {
			pal := design.PaletteFor(name, dark)
			selected := name == activeName
			pill := clickableBase(c).Label(design.ThemeLabel(name)).Height(ControlHeight).
				Padding(0, Space3).Gap(Space2).AlignItems(ui.Center).Radius(RadiusPill).
				Border(1, p.Rule).Transition(motionPress).AccessSelected(selected)
			if selected {
				pill.Background(p.Selected).BorderColor(p.Accent)
			} else if pill.Hovered() {
				pill.Background(p.Hover)
			}
			pill.Children(func() {
				ui.Box(c).Size(12, 12).Radius(RadiusPill).Background(pal.Paper).Border(1, pal.Accent)
				weight := 400
				color := p.InkMuted
				if selected {
					weight = 600
					color = p.Ink
				}
				ui.Text(c, design.ThemeLabel(name)).FontSize(TypeCaptionSize).FontWeight(weight).TextColor(color)
			})
			if pill.Clicked() && !selected {
				a.settings.ThemeName = string(name)
				a.scheduleSettingsSave()
				if a.window != nil {
					a.Update(a.ApplyTheme)
				}
			}
		}
	})
}

// themeAppearance is the rendering the window is using now. A system-following
// archive reports whichever one the system handed it.
func (a *App) themeAppearance(c *ui.Context) string {
	switch a.settings.Theme {
	case models.ThemeLight:
		return "浅色"
	case models.ThemeDark:
		return "深色"
	}
	if c.Theme().Dark {
		return "深色"
	}
	return "浅色"
}

// familyLabels are the six palette names the theme picker lists after the two
// renderings. The unnamed neutral desk is a fallback for unknown values only,
// so it is not offered.
func familyLabels() []string {
	labels := make([]string, 0, len(design.ThemeNames()))
	for _, name := range design.ThemeNames() {
		labels = append(labels, design.ThemeLabel(name))
	}
	return labels
}

// themeNameFromLabel maps a picker label back to its family, or "" for a
// rendering choice.
func themeNameFromLabel(label string) design.ThemeName {
	for _, name := range design.ThemeNames() {
		if design.ThemeLabel(name) == label {
			return name
		}
	}
	return ""
}
