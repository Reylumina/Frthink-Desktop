package app

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/textutil"
)

type appearanceController struct {
	app         *App
	previewRev  ui.Signal[uint64]
	themeMode   *ui.Signal[models.AppTheme]
	themeFamily *ui.Signal[design.ThemeName]
}

func newAppearanceController(a *App) *appearanceController {
	return &appearanceController{
		app:         a,
		themeMode:   ui.NewSignal(models.ThemeSystem),
		themeFamily: ui.NewSignal(design.ThemeEditorial),
	}
}

func (c *appearanceController) preview() {
	ui.Dynamic(func() {
		c.previewSignal().Get()
		ctx := ui.Current()
		typography := c.app.bodyTypography()
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space3)).Children(func() {
			ui.Text("第一章 夜航船").Style(
				style.Font(typography.FontFamily),
				style.FontSize(TypeSubtitleSize),
				style.LineHeight(TypeSubtitleLine),
				style.FontWeight(600),
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.Ink })),
			)
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(typography.ParagraphGap))).Children(func() {
				ui.For(appearanceSampleProse, func(paragraph string) string { return paragraph }, func(paragraph string) {
					ui.Text(textutil.Indent(paragraph)).Style(
						style.Font(typography.FontFamily),
						style.FontSize(float32(typography.FontSize)),
						style.LineHeight(float32(typography.LineHeight)),
						style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.Ink })),
					)
				})
			})
		})
	})
}

func (c *appearanceController) previewSignal() *ui.Signal[uint64] {
	return &c.previewRev
}

func (c *appearanceController) bumpPreview() {
	c.previewRev.Set(c.previewRev.Peek() + 1)
}

// shortcutsCard lists the window's key bindings. Every row is a binding the app
// registers in its view; nothing here is aspirational.
func (c *appearanceController) shortcutsCard() {
	ctx := ui.Current()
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
						style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.Ink })),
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

func (c *appearanceController) globalSettings() {
	settings := &c.app.settings
	ui.Column().Style(style.Gap(Space4)).Children(func() {
		// Appearance and family are one decision — what the desk looks like — so
		// they sit closer to each other than anything else on the page.
		ui.Column().Style(style.Gap(Space3)).Children(func() {
			c.themeRow()
			c.themeSwatchStrip()
			c.uiFontRow()
			c.readerFontRow()
		})
		ui.Column().Style(style.Gap(Space4)).Children(func() {
			typographySliders(typographySliderProps{
				sizeLabel: "正文字号", lineLabel: "行间距", gapLabel: "段落间距",
				size: &settings.BodyFontSize, lineHeight: &settings.ReaderLineHeight, gap: &settings.ParagraphGap,
				onChange: func() {
					c.app.scheduleSettingsSave()
					c.bumpPreview()
				},
			})
		})
	})
}

// themeRow switches appearance mode (System / Light / Dark 3-in-1 icon);
// the six style families live in the swatch strip below so there is one control
// per choice.
func (c *appearanceController) themeRow() {
	ctx := ui.Current()
	modeLabel := func() string {
		switch c.themeMode.Get() {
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
				style.TextColor(deskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			)
			c.app.appearanceCycleButton()
		})
	})
}

func (c *appearanceController) selectThemeName(name design.ThemeName) {
	c.app.settings.ThemeName = string(name)
	c.app.scheduleSettingsSave()
	c.app.ApplyTheme()
}

func (c *appearanceController) uiFontRow() {
	c.fontChoiceRow("界面字体", &c.app.settings.UIFont)
}

func (c *appearanceController) readerFontRow() {
	c.fontChoiceRow("阅读字体", &c.app.settings.ReaderFont)
}

func (c *appearanceController) fontChoiceRow(title string, target *models.ReaderFontChoice) {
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
				c.app.scheduleSettingsSave()
				if target == &c.app.settings.UIFont {
					c.app.ApplyTheme()
					c.app.invalidateSidebar()
				}
				c.app.Invalidate()
			})
		})
	})
}

func (c *appearanceController) themeSwatchStrip() {
	ctx := ui.Current()
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Wrap(true)).Children(func() {
		ui.For(design.ThemeNames(), func(name design.ThemeName) string { return string(name) }, func(name design.ThemeName) {
			selected := func() bool { return c.themeFamily.Get() == name }
			pillStyle := []style.Attr{
				style.Height(ControlHeight),
				style.Padding(0, Space3),
				style.Gap(Space2),
				style.Align(style.Center),
				style.Radius(RadiusPill),
				style.BorderWidth(1),
				style.Pressed(style.Scale(0.96)),
				motionPress,
				deskStyle(ctx, func(p palette) style.Attr {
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
					themeStyle(ctx, func(t *ui.Theme, _ design.Palette) style.Attr {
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
						themeStyle(ctx, func(t *ui.Theme, _ design.Palette) style.Attr {
							return style.Background(design.PaletteFor(name, t.Dark).Accent)
						}),
					)
					ui.Box().Style(
						style.Grow(1),
						style.Height(style.Fill),
						themeStyle(ctx, func(t *ui.Theme, _ design.Palette) style.Attr {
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
					deskStyle(ctx, func(p palette) style.Attr {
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
					c.selectThemeName(name)
				}
			})
		})
	})
}
