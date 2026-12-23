package app

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// designSans is the platform UI family, kept as the package-local name the
// surfaces use.
const designSans = design.FontFamily

func (a *App) readerFontFamily() string {
	return fontFamilyFor(a.settings.ReaderFont)
}

func (a *App) uiFontFamily() string {
	return fontFamilyFor(a.settings.UIFont)
}

func fontFamilyFor(choice models.ReaderFontChoice) string {
	switch choice {
	case models.ReaderFontWenkai:
		return "LXGW WenKai, LXGW WenKai Screen, LXGW WenKai GB, 霞鹜文楷, KaiTi, STKaiti, Kaiti SC, BiauKai, " + designSans
	case models.ReaderFontSerif:
		return "Noto Serif SC, Source Han Serif SC, 思源宋体, Songti SC, STSong, SimSun, NSimSun, Georgia, serif"
	case models.ReaderFontSans:
		return "PingFang SC, Microsoft YaHei UI, Noto Sans SC, Segoe UI, system-ui, sans-serif"
	default:
		return designSans
	}
}

// designThemeKey identifies the desk theme pair built for one palette family
// and interface font.
type designThemeKey struct {
	name string
	font models.ReaderFontChoice
}

// syncThemeSignals mirrors the appearance settings into the signals the theme
// controls follow, so switching light and dark restyles in place.
func (a *App) syncThemeSignals() {
	if a.themeMode != nil {
		if mode := a.settings.Theme; a.themeMode.Peek() != mode {
			writeSignal(a, a.themeMode, mode)
		}
	}
	family := design.ThemeName(a.settings.ThemeName)
	if !design.KnownTheme(string(family)) {
		family = design.ThemeEditorial
	}
	if a.themeFamily != nil && a.themeFamily.Peek() != family {
		writeSignal(a, a.themeFamily, family)
	}
}

// applyDesign installs the desk tokens into the MyGo theme, so stock controls
// and drawn surfaces share one palette, radius, spacing unit and type size.
// The light and dark pairs are installed together for the system appearance,
// so a theme switch repaints bindings without remaking the view.
func (a *App) applyDesign() {
	c := a.uiCtx
	if c == nil {
		return
	}
	cur := ui.Untrack(c.Theme)
	if cur == nil {
		return
	}
	name := a.settings.ThemeName
	if !design.KnownTheme(name) {
		name = string(design.ThemeEditorial)
	}
	design.SetActiveTheme(design.ThemeName(name))
	key := designThemeKey{name: name, font: a.settings.UIFont}
	if a.cachedThemePair != key || a.cachedLightTheme == nil || a.cachedDarkTheme == nil {
		light := *cur
		light.Dark = false
		design.ApplyTheme(&light, deskPalette(&light))
		light.Font = a.uiFontFamily()
		dark := *cur
		dark.Dark = true
		design.ApplyTheme(&dark, deskPalette(&dark))
		dark.Font = light.Font
		a.cachedLightTheme = &light
		a.cachedDarkTheme = &dark
		a.cachedThemePair = key
		a.cachedThemeName = name
		a.cachedUIFont = key.font
		a.cachedEditorTheme = nil
		a.cachedReaderDarkTheme = nil
	}
	switch a.settings.Theme {
	case models.ThemeDark:
		a.cachedTheme, a.cachedThemeDark = a.cachedDarkTheme, true
		c.SetTheme(a.cachedDarkTheme)
	case models.ThemeLight:
		a.cachedTheme, a.cachedThemeDark = a.cachedLightTheme, false
		c.SetTheme(a.cachedLightTheme)
	default:
		c.SetThemes(a.cachedLightTheme, a.cachedDarkTheme)
		if t := ui.Untrack(c.Theme); t != nil && t.Dark {
			a.cachedTheme, a.cachedThemeDark = a.cachedDarkTheme, true
		} else {
			a.cachedTheme, a.cachedThemeDark = a.cachedLightTheme, false
		}
	}
}

// cardMaterial is the shared card surface: a sheet background, hairline
// border, and light-mode dual micro-shadow. Dark cards stay flat.
func cardMaterial() ui.Element {
	return kit.CardMaterial()
}

// moduleHead is a card's header: a title, the hint under it, an optional state
// pill beside the title and the actions at the end of its row.
type moduleHead struct {
	Title      string
	TitleValue func() string
	Hint       string
	State      string
	Actions    func()
}

func moduleCard(head moduleHead, body func()) {
	modulePane(head, body).Style(style.Width(style.Fill))
}

// modulePane builds the same card but leaves its size to the caller, for a pane that sits
// beside another one and takes a fixed width or a share of the row. The padding is 16 DIP,
// the title sits 4 DIP above its hint, and the body starts 12 DIP below the header.
func modulePane(head moduleHead, body func()) ui.Element {
	return cardMaterial().Style(style.MinHeight(0), style.Padding(Space5)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(Space4)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.NoShrink(true), style.Gap(Space1)).Children(func() { cardHead(head) })
			body()
		})
	})
}

// cardHead draws the title row and hint a module card opens with. It is split out only so a
// card drawn without a body still shares the same header rhythm.
func cardHead(head moduleHead) {
	c := ui.Current()
	if head.Title != "" || head.TitleValue != nil {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space3)).Children(func() {
			var title ui.Element
			if head.TitleValue != nil {
				title = ui.Text(head.TitleValue)
			} else {
				title = ui.Text(head.Title)
			}
			title.Style(
				style.FontSize(TypeHeadingSize),
				style.FontWeight(600),
				style.LetterSpacing(-0.2),
				style.MaxLines(1),
				style.NoShrink(true),
			)
			if head.State != "" {
				statusPillIn(head.State, deskColor(c, func(p design.Palette) style.Color { return p.InkMuted }))
			}
			ui.Spacer().Style(style.Grow(1))
			if head.Actions != nil {
				head.Actions()
			}
		})
	}
	if head.Hint != "" {
		ui.Text(head.Hint).Style(
			style.FontSize(TypeSmallSize),
			style.MaxLines(1),
			style.TextColor(deskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
		)
	}
}

// manuscriptEditorTheme removes the code editor's active-line strip and code
// palette, leaving a plain page with an ink caret. Cached per theme on App.
func (a *App) editorTheme(t *ui.Theme) *editor.Theme {
	key := editorThemeKey{dark: t.Dark, name: a.settings.ThemeName}
	if a.cachedEditorTheme != nil && a.cachedEditorThemeKey == key {
		return a.cachedEditorTheme
	}
	a.cachedEditorThemeKey = key
	a.cachedEditorTheme = manuscriptEditorTheme(t)
	return a.cachedEditorTheme
}

func manuscriptEditorTheme(t *ui.Theme) *editor.Theme {
	p := deskPalette(t)
	et := editor.DefaultTheme(t)
	// The manuscript is a white sheet; the page around it is the same white,
	// so the text sits on paper rather than on a tinted band.
	et.Background = p.Sheet
	et.Text = p.Ink
	et.ActiveLine = style.Transparent
	et.LineNumber = p.InkMuted.Alpha(0.55)
	et.Selection = p.Selection
	et.InactiveSelection = p.Selection.Alpha(0.45)
	et.Cursor = p.Accent
	return et
}

// masthead is the one title row every top-level page shares: the fluid page
// title, a quiet inline subtitle and the page actions aligned to the trailing
// edge. Section content stays aligned to the start of this row.
func (a *App) masthead(title, subtitle string, actions func()) {
	c := ui.Current()
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space3), style.Wrap(true), style.Align(style.Center)).Children(func() {
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(Space3), style.Align(style.Baseline)).Children(func() {
			ui.Text(title).Style(
				style.Font(a.uiFontFamily()),
				pageTitleSizeStyle(c),
				style.FontWeight(600),
				style.LineHeight(TypeTitleLine),
				style.LetterSpacing(pageTitleTracking),
				style.MaxLines(1),
			)
			if subtitle != "" {
				ui.Text(subtitle).Style(
					style.FontSize(TypeSmallSize),
					style.TextColor(deskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
					style.FontFeatures("tnum"),
					style.MaxLines(1),
				)
			}
		})
		if actions != nil {
			ui.Row().Style(style.Gap(Space2), style.Align(style.Center)).Children(actions)
		}
	})
}

// Page titles follow the Windows Fluent ramp at wide widths: 24 to 28 pt. A
// hard step at one DIP width lands on a common Windows laptop size (1920 by
// 1080 at 150% is 1280 DIPs), where dragging the window by one pixel would move
// the title by four points. The compact and wide endpoints are therefore joined
// by a short linear band and rounded to half a point; no window width has a
// visible seam.
//
// The arithmetic stays in DIPs. MyGo applies the monitor scale once when it
// rasterizes, so physical pixels never enter this calculation.
const (
	titleCompactWidth float32 = 1200
	titleWideWidth    float32 = 1440
)

func fluidSize(width, minWidth, maxWidth, minSize, maxSize float32) float32 {
	if width <= minWidth {
		return minSize
	}
	if width >= maxWidth {
		return maxSize
	}
	t := (width - minWidth) / (maxWidth - minWidth)
	size := minSize + (maxSize-minSize)*t
	return float32(math.Round(float64(size)*2)) / 2
}

// pageTitleTracking tightens the fluid page title slightly; large CJK display
// type reads too loose at the font's default spacing.
const pageTitleTracking float32 = -0.5

// pageTitle draws the one heading every page shares. The size steps down with the window
// in pageTitleSize, while the weight and the leading stay put, which is what makes the
// pages read as one product.
func pageTitle(text string) {
	c := ui.Current()
	ui.Text(text).Style(
		pageTitleSizeStyle(c),
		style.FontWeight(600),
		style.LineHeight(TypeTitleLine),
		style.LetterSpacing(pageTitleTracking),
	)
}

func pageTitleSizeStyle(c *ui.Context) style.Attr {
	return sizeStyle(c, func(size ui.Size) style.Attr {
		return style.FontSize(fluidSize(size.Width, titleCompactWidth, titleWideWidth, 24, 28))
	})
}

func sectionLabel(text string) {
	c := ui.Current()
	ui.Text(text).Style(
		style.FontSize(TypeCaptionSize),
		style.FontWeight(400),
		style.TextColor(deskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
	)
}

// ruledSectionHead draws a quiet editorial section header: semibold title,
// an optional tabular count pill, optional trailing actions, and a 1 px
// hairline rule spanning the column.
func ruledSectionHead(title, count string, actions func()) {
	c := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
			ui.Text(title).Style(style.FontSize(TypeHeadingSize), style.FontWeight(600), style.MaxLines(1), style.NoShrink(true))
			if count != "" {
				statusPillIn(count, deskColor(c, func(p design.Palette) style.Color { return p.InkMuted }))
			}
			ui.Spacer().Style(style.Grow(1))
			if actions != nil {
				actions()
			}
		})
		ui.Box().Style(
			style.Width(style.Fill),
			style.Height(1),
			style.Background(deskColor(c, func(p design.Palette) style.Color { return p.RuleMid })),
		)
	})
}

// applyDefaultTheme resolves a settings document that names no palette family
// to the default 暖陶纸感 editorial desk.
func (a *App) applyDefaultTheme() {
	if design.KnownTheme(a.settings.ThemeName) {
		return
	}
	a.settings.ThemeName = string(design.ThemeEditorial)
}

// ThemeName returns the active palette family name.
func (a *App) ThemeName() design.ThemeName {
	if design.KnownTheme(a.settings.ThemeName) {
		return design.ThemeName(a.settings.ThemeName)
	}
	return design.ThemeEditorial
}
