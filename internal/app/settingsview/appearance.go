package settingsview

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// Shortcut describes one key binding row shown in the shortcuts card.
type Shortcut struct {
	Keys   string
	Action string
}

// AppearanceTypography holds the resolved font/spacing snapshot for preview.
type AppearanceTypography struct {
	FontFamily   string
	FontSize     float64
	LineHeight   float64
	ParagraphGap float64
}

// AppearancePreviewProps configures the live prose preview card.
type AppearancePreviewProps struct {
	PreviewRev *ui.Signal[uint64]
	Typography func() AppearanceTypography
	Paragraphs []string
}

// AppearancePreview renders the sample prose preview driven by PreviewRev.
func AppearancePreview(p AppearancePreviewProps) {
	ui.Dynamic(func() {
		if p.PreviewRev != nil {
			p.PreviewRev.Get()
		}
		ctx := ui.Current()
		typography := p.Typography()
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space3)).Children(func() {
			ui.Text("第一章 夜航船").Style(
				style.Font(typography.FontFamily),
				style.FontSize(design.TypeSubtitleSize),
				style.LineHeight(design.TypeSubtitleLine),
				style.FontWeight(600),
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Ink })),
			)
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(typography.ParagraphGap))).Children(func() {
				ui.For(p.Paragraphs, func(paragraph string) string { return paragraph }, func(paragraph string) {
					ui.Text(textutil.Indent(paragraph)).Style(
						style.Font(typography.FontFamily),
						style.FontSize(float32(typography.FontSize)),
						style.LineHeight(float32(typography.LineHeight)),
						style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Ink })),
					)
				})
			})
		})
	})
}

// ShortcutsCard lists the window's registered key bindings.
func ShortcutsCard(shortcuts []Shortcut) {
	ctx := ui.Current()
	ModuleCard(ModuleHead{Title: "快捷键"}, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
			ui.For(shortcuts, func(row Shortcut) string { return row.Keys }, func(row Shortcut) {
				ui.Row().Style(
					style.Width(style.Fill),
					style.MinHeight(design.ControlHeight),
					style.Align(style.Center),
					style.Gap(design.Space3),
				).Children(func() {
					ui.Text(row.Action).Style(
						style.FontSize(design.TypeUISize),
						style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.Ink })),
						style.Grow(1),
						style.MaxLines(1),
					)
					kit.KbdChip(row.Keys)
				})
			})
		})
	})
}

// AppearanceControlsProps configures the appearance & typography card body.
type AppearanceControlsProps struct {
	ThemeMode          *ui.Signal[models.AppTheme]
	ThemeFamily        *ui.Signal[design.ThemeName]
	CycleButton        func()
	OnSelectTheme      func(design.ThemeName)
	UIFont             *models.ReaderFontChoice
	ReaderFont         *models.ReaderFontChoice
	OnFontChange       func(isUI bool)
	BodyFontSize       *float64
	ReaderLineHeight   *float64
	ParagraphGap       *float64
	OnTypographyChange func()
}

// AppearanceControls renders theme mode, theme family swatches, font pickers
// and typography sliders.
func AppearanceControls(p AppearanceControlsProps) {
	ui.Column().Style(style.Gap(design.Space4)).Children(func() {
		ui.Column().Style(style.Gap(design.Space3)).Children(func() {
			themeRow(p.ThemeMode, p.CycleButton)
			themeSwatchStrip(p.ThemeFamily, p.OnSelectTheme)
			fontChoiceRow("界面字体", p.UIFont, func() {
				if p.OnFontChange != nil {
					p.OnFontChange(true)
				}
			})
			fontChoiceRow("阅读字体", p.ReaderFont, func() {
				if p.OnFontChange != nil {
					p.OnFontChange(false)
				}
			})
		})
		ui.Column().Style(style.Gap(design.Space4)).Children(func() {
			TypographySliders(TypographySliderProps{
				SizeLabel: "正文字号", LineLabel: "行间距", GapLabel: "段落间距",
				Size: p.BodyFontSize, LineHeight: p.ReaderLineHeight, Gap: p.ParagraphGap,
				OnChange: p.OnTypographyChange,
			})
		})
	})
}

func themeRow(themeMode *ui.Signal[models.AppTheme], cycleButton func()) {
	ctx := ui.Current()
	modeLabel := func() string {
		switch themeMode.Get() {
		case models.ThemeLight:
			return "浅色"
		case models.ThemeDark:
			return "深色"
		default:
			return "跟随系统"
		}
	}
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space3)).Children(func() {
		ui.Text("明暗外观").Style(style.FontSize(design.TypeSmallSize), style.Grow(1), style.MinWidth(0))
		ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center)).Children(func() {
			ui.Text(modeLabel).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(pal design.Palette) style.Color { return pal.InkMuted })),
			)
			if cycleButton != nil {
				cycleButton()
			}
		})
	})
}

func fontChoiceRow(title string, target *models.ReaderFontChoice, onChange func()) {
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
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space3)).Children(func() {
		ui.Text(title).Style(style.FontSize(design.TypeSmallSize), style.Grow(1), style.MinWidth(0))
		ui.Column().Style(style.Width(200)).Children(func() {
			kit.SelectField(&selected, labels, func(label string) string { return label }, 0, design.ControlHeightComfort, func() {
				index := slices.IndexFunc(choices, func(ch models.ReaderFontChoice) bool {
					return ch.Title() == selected
				})
				if index < 0 || choices[index] == *target {
					return
				}
				*target = choices[index]
				if onChange != nil {
					onChange()
				}
			})
		})
	})
}

func themeSwatchStrip(themeFamily *ui.Signal[design.ThemeName], onSelect func(design.ThemeName)) {
	ctx := ui.Current()
	ui.Row().Style(style.Width(style.Fill), style.Gap(design.Space2), style.Wrap(true)).Children(func() {
		ui.For(design.ThemeNames(), func(name design.ThemeName) string { return string(name) }, func(name design.ThemeName) {
			selected := func() bool { return themeFamily.Get() == name }
			pillStyle := []style.Attr{
				style.Height(design.ControlHeight),
				style.Padding(0, design.Space3),
				style.Gap(design.Space2),
				style.Align(style.Center),
				style.Radius(design.RadiusPill),
				style.BorderWidth(1),
				style.Pressed(style.Scale(0.96)),
				kit.MotionPress,
				kit.DeskStyle(ctx, func(pal design.Palette) style.Attr {
					attrs := style.Of(
						style.BorderColor(pal.Rule),
						style.Hover(style.Background(pal.Hover)),
					)
					if selected() {
						return style.Of(attrs, style.Background(pal.Selected), style.BorderColor(pal.Accent))
					}
					return attrs
				}),
			}
			pill := kit.Clickable().Label(design.ThemeLabel(name)).Style(pillStyle...).AccessSelected(selected)
			pill.Children(func() {
				ui.Row().Style(
					style.Width(16),
					style.Height(12),
					style.Radius(design.RadiusMark),
					style.Overflow(style.Clip),
					kit.ThemeStyle(ctx, func(t *ui.Theme, _ design.Palette) style.Attr {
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
						kit.ThemeStyle(ctx, func(t *ui.Theme, _ design.Palette) style.Attr {
							return style.Background(design.PaletteFor(name, t.Dark).Accent)
						}),
					)
					ui.Box().Style(
						style.Grow(1),
						style.Height(style.Fill),
						kit.ThemeStyle(ctx, func(t *ui.Theme, _ design.Palette) style.Attr {
							return style.Background(design.PaletteFor(name, t.Dark).Sheet)
						}),
					)
				})
				ui.Text(design.ThemeLabel(name)).Style(
					style.FontSize(design.TypeCaptionSize),
					style.FontWeight(func() style.Weight {
						if selected() {
							return style.Weight(600)
						}
						return style.Weight(400)
					}),
					kit.DeskStyle(ctx, func(pal design.Palette) style.Attr {
						color := pal.InkMuted
						if selected() {
							color = pal.Ink
						}
						return style.TextColor(color)
					}),
				)
			})
			pill.OnClick(func() {
				if !selected() && onSelect != nil {
					onSelect(name)
				}
			})
		})
	})
}
