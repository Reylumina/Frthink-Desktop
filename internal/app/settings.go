package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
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

type settingsRailActiveMatch struct{}

// settingsRail is the vertical section list: glyph, label, and live summary.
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
					Background(p.Sheet).Border(1, p.Edge).InsetShadow(0, 1, 0, 0, p.Rim).
					Transition(ui.ElementTransition{
						Animation: &springSheet,
						Match:     settingsRailActiveMatch{},
						Colors:    true,
						Shadows:   true,
						Position:  true,
						Size:      true,
					})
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

// settingsScroll wraps a tab body in the shared fade-edged scroll column so
// every settings tab keeps the same outer inset and card shadow room.
func settingsScroll(c *ui.Context, body func()) {
	scrollFade(ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1)).Children(func() {
		ui.Column(c).FillWidth().Padding(Space4, Space3, Space8, Space3).Gap(Space5).Children(body)
	})
}

// settingsBody renders the active tab; ui.Router handles the route transition.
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
func (a *App) appearancePreview(c *ui.Context) {
	p := deskPalette(c.Theme())
	ui.Column(c).FillWidth().Gap(Space3).Children(func() {
		ui.Text(c, "第一章 · 夜航船").Font(a.readerFontFamily()).FontSize(TypeSubtitleSize).
			LineHeight(TypeSubtitleLine).FontWeight(600).TextColor(p.Ink)
		ui.Column(c).FillWidth().Gap(float32(a.settings.ParagraphGap)).Children(func() {
			for _, paragraph := range appearanceSampleProse {
				ui.Text(c, paragraph).
					Font(a.readerFontFamily()).
					FontSize(float32(a.settings.BodyFontSize)).
					LineHeight(float32(a.settings.ReaderLineHeight)).
					TextColor(p.Ink)
			}
		})
	})
}

// shortcutsCard lists the window's key bindings. Every row is a binding the app
// registers in its view; nothing here is aspirational.
func (a *App) shortcutsCard(c *ui.Context) {
	p := deskPalette(c.Theme())
	moduleCard(c, moduleHead{Title: "快捷键", Hint: "Windows 与 Linux 用 Ctrl，macOS 用 ⌘。"}, func() {
		ui.Column(c).FillWidth().Gap(Space1).Children(func() {
			for _, row := range appShortcuts {
				ui.Row(c).FillWidth().MinHeight(ControlHeight).AlignItems(ui.Center).Gap(Space3).Children(func() {
					ui.Text(c, row.action).FontSize(TypeUISize).TextColor(p.Ink).Grow(1).MaxLines(1)
					kbdChip(c, row.keys)
				})
			}
		})
	})
}

// appShortcuts mirrors the bindings registered in App.View. A new shortcut
// belongs here in the same change, or the card starts lying.
var appShortcuts = []struct{ keys, action string }{
	{"Ctrl + B", "收起或展开侧边栏"},
	{"Ctrl + Shift + F", "专注模式"},
	{"Ctrl + K", "命令面板"},
	{"Ctrl + S", "保存"},
	{"Ctrl + ,", "设置"},
	{"Ctrl + 1", "创作"},
	{"Ctrl + 2", "阅读"},
}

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

func (a *App) globalSettings(c *ui.Context) {
	ui.Column(c).Gap(Space4).Children(func() {
		// Appearance and family are one decision — what the desk looks like — so
		// they sit closer to each other than anything else on the page.
		ui.Column(c).Gap(Space3).Children(func() {
			a.themeRow(c)
			a.themeSwatchStrip(c)
			a.uiFontRow(c)
			a.readerFontRow(c)
			a.motionFrameRateRow(c)
		})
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

// themeRow separates appearance mode (System / Light / Dark 3-in-1 icon) from
// the six theme style families so switching light/dark never resets the style.
func (a *App) themeRow(c *ui.Context) {
	p := deskPalette(c.Theme())
	modeLabel := "跟随系统"
	switch a.settings.Theme {
	case models.ThemeLight:
		modeLabel = "浅色"
	case models.ThemeDark:
		modeLabel = "深色"
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Children(func() {
		ui.Text(c, "明暗外观").FontSize(TypeSmallSize).Grow(1).MinWidth(0)
		ui.Row(c).Gap(Space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, modeLabel).FontSize(TypeCaptionSize).TextColor(p.InkMuted)
			a.appearanceCycleButton(c)
		})
	})
	family := design.ThemeLabel(design.ThemeName(a.settings.ThemeName))
	if family == "" {
		family = design.ThemeLabel(design.ThemeEditorial)
	}
	options := familyLabels()
	choice := family
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Children(func() {
		ui.Text(c, "主题").FontSize(TypeSmallSize).Grow(1).MinWidth(0)
		ui.Column(c).Width(200).Children(func() {
			selectField(c, &choice, options, func(label string) string { return label }, 0, ControlHeightComfort)
		})
	})
	if choice == family {
		return
	}
	if name := themeNameFromLabel(choice); name != "" {
		a.settings.ThemeName = string(name)
		a.scheduleSettingsSave()
		if a.window != nil {
			a.ApplyTheme()
			a.Invalidate()
		}
	}
}

func (a *App) uiFontRow(c *ui.Context) {
	a.fontChoiceRow(c, "界面字体", &a.settings.UIFont)
}

func (a *App) readerFontRow(c *ui.Context) {
	a.fontChoiceRow(c, "阅读字体", &a.settings.ReaderFont)
}

func (a *App) fontChoiceRow(c *ui.Context, title string, target *models.ReaderFontChoice) {
	choices := models.AllReaderFontChoices()
	labels := make([]string, len(choices))
	current := target.Title()
	if current == "" {
		current = models.ReaderFontSystemDefault.Title()
	}
	for i, ch := range choices {
		labels[i] = ch.Title()
	}
	selected := current
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Children(func() {
		ui.Text(c, title).FontSize(TypeSmallSize).Grow(1).MinWidth(0)
		ui.Column(c).Width(200).Children(func() {
			selectField(c, &selected, labels, func(label string) string { return label }, 0, ControlHeightComfort)
		})
	})
	if selected == current {
		return
	}
	for _, ch := range choices {
		if ch.Title() == selected {
			*target = ch
			a.scheduleSettingsSave()
			a.Invalidate()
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
			if pill.Pressed() {
				pill.Scale(0.96, 0.96)
			}
			pill.Children(func() {
				// Miniature two-tone specimen chip: paper ground + accent spine.
				ui.Row(c).Size(16, 12).Radius(3).Background(pal.Paper).Border(1, pal.RuleStrong).Clip().Children(func() {
					ui.Box(c).Width(4).FillHeight().Background(pal.Accent)
					ui.Box(c).Grow(1).FillHeight().Background(pal.Sheet)
				})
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
					a.ApplyTheme()
					a.Invalidate()
				}
			}
		}
	})
}

// familyLabels are the six palette names offered in the theme picker.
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
