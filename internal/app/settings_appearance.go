package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
)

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

func (a *App) globalSettings(c *ui.Context) {
	ui.Column(c).Gap(Space4).Children(func() {
		// Appearance and family are one decision — what the desk looks like — so
		// they sit closer to each other than anything else on the page.
		ui.Column(c).Gap(Space3).Children(func() {
			a.themeRow(c)
			a.themeSwatchStrip(c)
			a.uiFontRow(c)
			a.readerFontRow(c)
		})
		ui.Column(c).Gap(Space4).Children(func() {
			settingSlider(c, "正文字号", fmt.Sprintf("%.0f pt", a.settings.BodyFontSize), func() {
				size := a.settings.BodyFontSize
				notchSlider(c, &size, models.MinBodyFontSize, models.MaxBodyFontSize, 1)
				if size != a.settings.BodyFontSize {
					a.settings.BodyFontSize = size
					a.scheduleSettingsSave()
				}
			}).FillWidth()
			settingSlider(c, "行间距", fmt.Sprintf("%.1f", a.settings.ReaderLineHeight), func() {
				lineHeight := a.settings.ReaderLineHeight
				notchSlider(c, &lineHeight, models.MinReaderLineHeight, models.MaxReaderLineHeight, 0.1)
				if lineHeight != a.settings.ReaderLineHeight {
					a.settings.ReaderLineHeight = lineHeight
					a.scheduleSettingsSave()
				}
			}).FillWidth()
			settingSlider(c, "段落间距", fmt.Sprintf("%.0f", a.settings.ParagraphGap), func() {
				gap := a.settings.ParagraphGap
				notchSlider(c, &gap, 0, 24, 1)
				if gap != a.settings.ParagraphGap {
					a.settings.ParagraphGap = gap
					a.scheduleSettingsSave()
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
