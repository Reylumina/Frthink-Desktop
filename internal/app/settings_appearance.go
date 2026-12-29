package app

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/textutil"
)

type appearanceState struct {
	appearancePreviewRev ui.Signal[uint64]
	themeMode            *ui.Signal[models.AppTheme]
	themeFamily          *ui.Signal[design.ThemeName]
}

func (a *App) appearancePreview() {
	ui.Dynamic(func() {
		a.appearancePreviewSignal().Get()
		c := ui.Current()
		typography := a.bodyTypography()
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space3)).Children(func() {
			ui.Text("第一章 夜航船").Style(
				style.Font(typography.FontFamily),
				style.FontSize(TypeSubtitleSize),
				style.LineHeight(TypeSubtitleLine),
				style.FontWeight(600),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
			)
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(typography.ParagraphGap))).Children(func() {
				ui.For(appearanceSampleProse, func(paragraph string) string { return paragraph }, func(paragraph string) {
					ui.Text(textutil.Indent(paragraph)).Style(
						style.Font(typography.FontFamily),
						style.FontSize(float32(typography.FontSize)),
						style.LineHeight(float32(typography.LineHeight)),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
					)
				})
			})
		})
	})
}

func (s *appearanceState) appearancePreviewSignal() *ui.Signal[uint64] {
	return &s.appearancePreviewRev
}

func (s *appearanceState) bumpAppearancePreview() {
	s.appearancePreviewRev.Set(s.appearancePreviewRev.Peek() + 1)
}

// shortcutsCard lists the window's key bindings. Every row is a binding the app
// registers in its view; nothing here is aspirational.
func (a *App) shortcutsCard() {
	c := ui.Current()
	moduleCard(moduleHead{Title: "快捷键"}, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space1)).Children(func() {
			ui.For(appShortcuts, func(row appShortcut) string { return row.keys }, func(row appShortcut) {
				ui.Row().Style(
					style.Width(style.Fill),
					style.MinHeight(ControlHeight),
					style.Align(style.Center),
					style.Gap(Space3),
				).Children(func() {
					ui.Text(row.action).Style(
						style.FontSize(TypeUISize),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
						style.Grow(1),
						style.MaxLines(1),
					)
					kbdChip(row.keys)
				})
			})
		})
	})
}

// appShortcuts mirrors the bindings registered in App.View. A new shortcut
// belongs here in the same change, or the card starts lying.
type appShortcut struct{ keys, action string }

var appShortcuts = []appShortcut{
	{"Ctrl + B", "收起或展开侧边栏"},
	{"Ctrl + Shift + F", "专注模式"},
	{"Ctrl + K", "命令面板"},
	{"Ctrl + S", "保存"},
	{"Ctrl + ,", "设置"},
	{"Ctrl + 1", "创作"},
	{"Ctrl + 2", "阅读"},
}

func (a *App) globalSettings() {
	ui.Column().Style(style.Gap(Space4)).Children(func() {
		// Appearance and family are one decision — what the desk looks like — so
		// they sit closer to each other than anything else on the page.
		ui.Column().Style(style.Gap(Space3)).Children(func() {
			a.themeRow()
			a.themeSwatchStrip()
			a.uiFontRow()
			a.readerFontRow()
		})
		ui.Column().Style(style.Gap(Space4)).Children(func() {
			typographySliders(typographySliderProps{
				sizeLabel: "正文字号", lineLabel: "行间距", gapLabel: "段落间距",
				size: &a.settings.BodyFontSize, lineHeight: &a.settings.ReaderLineHeight, gap: &a.settings.ParagraphGap,
				onChange: func() {
					a.scheduleSettingsSave()
					a.bumpAppearancePreview()
				},
			})
		})
	})
}

// themeRow switches appearance mode (System / Light / Dark 3-in-1 icon);
// the six style families live in the swatch strip below so there is one control
// per choice.
func (a *App) themeRow() {
	c := ui.Current()
	modeLabel := func() string {
		switch a.themeMode.Get() {
		case models.ThemeLight:
			return "浅色"
		case models.ThemeDark:
			return "深色"
		default:
			return "跟随系统"
		}
	}
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space3)).Children(func() {
		ui.Text("明暗外观").Style(style.FontSize(TypeSmallSize), style.Grow(1), style.MinWidth(0))
		ui.Row().Style(style.Gap(Space2), style.Align(style.Center)).Children(func() {
			ui.Text(modeLabel).Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			a.appearanceCycleButton()
		})
	})
}

func (a *App) selectThemeName(name design.ThemeName) {
	a.settings.ThemeName = string(name)
	a.scheduleSettingsSave()
	a.ApplyTheme()
}

func (a *App) uiFontRow() {
	a.fontChoiceRow("界面字体", &a.settings.UIFont)
}

func (a *App) readerFontRow() {
	a.fontChoiceRow("阅读字体", &a.settings.ReaderFont)
}

func (a *App) fontChoiceRow(title string, target *models.ReaderFontChoice) {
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
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space3)).Children(func() {
		ui.Text(title).Style(style.FontSize(TypeSmallSize), style.Grow(1), style.MinWidth(0))
		ui.Column().Style(style.Width(200)).Children(func() {
			selectField(&selected, labels, func(label string) string { return label }, 0, ControlHeightComfort, func() {
				index := slices.IndexFunc(choices, func(ch models.ReaderFontChoice) bool {
					return ch.Title() == selected
				})
				if index < 0 || choices[index] == *target {
					return
				}
				*target = choices[index]
				a.scheduleSettingsSave()
				if target == &a.settings.UIFont {
					a.ApplyTheme()
					a.invalidateSidebar()
				}
				a.Invalidate()
			})
		})
	})
}

func (a *App) themeSwatchStrip() {
	c := ui.Current()
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Wrap(true)).Children(func() {
		ui.For(design.ThemeNames(), func(name design.ThemeName) string { return string(name) }, func(name design.ThemeName) {
			selected := func() bool { return a.themeFamily.Get() == name }
			pillStyle := []style.Attr{
				style.Height(ControlHeight),
				style.Padding(0, Space3),
				style.Gap(Space2),
				style.Align(style.Center),
				style.Radius(RadiusPill),
				style.BorderWidth(1),
				style.Pressed(style.Scale(0.96)),
				motionPress,
				deskStyle(c, func(p palette) style.Attr {
					attrs := style.Of(
						style.BorderColor(p.Rule),
						style.Hover(style.Background(p.Hover)),
					)
					if selected() {
						return style.Of(attrs, style.Background(p.Selected), style.BorderColor(p.Accent))
					}
					return attrs
				}),
			}
			pill := clickableBase().Label(design.ThemeLabel(name)).Style(pillStyle...).AccessSelected(selected)
			pill.Children(func() {
				// Miniature two-tone specimen chip: paper ground + accent spine.
				ui.Row().Style(
					style.Width(16),
					style.Height(12),
					style.Radius(RadiusMark),
					style.Overflow(style.Clip),
					themeStyle(c, func(t *ui.Theme, _ design.Palette) style.Attr {
						pal := design.PaletteFor(name, t.Dark)
						return style.Of(
							style.Background(pal.Paper),
							style.BorderWidth(1),
							style.BorderColor(pal.RuleStrong),
						)
					}),
				).Children(func() {
					ui.Box().Style(
						style.Width(4),
						style.Height(style.Fill),
						themeStyle(c, func(t *ui.Theme, _ design.Palette) style.Attr {
							return style.Background(design.PaletteFor(name, t.Dark).Accent)
						}),
					)
					ui.Box().Style(
						style.Grow(1),
						style.Height(style.Fill),
						themeStyle(c, func(t *ui.Theme, _ design.Palette) style.Attr {
							return style.Background(design.PaletteFor(name, t.Dark).Sheet)
						}),
					)
				})
				ui.Text(design.ThemeLabel(name)).Style(
					style.FontSize(TypeCaptionSize),
					style.FontWeight(func() style.Weight {
						if selected() {
							return style.Weight(600)
						}
						return style.Weight(400)
					}),
					deskStyle(c, func(p palette) style.Attr {
						color := p.InkMuted
						if selected() {
							color = p.Ink
						}
						return style.TextColor(color)
					}),
				)
			})
			pill.OnClick(func() {
				if !selected() {
					a.selectThemeName(name)
				}
			})
		})
	})
}
