package app

import (
	"math"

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

// applyDesign installs the desk tokens into the MyGo theme, so stock controls
// and drawn surfaces share one palette, radius, spacing unit and type size.
// Only theme attributes change; every widget stays native.
func (a *App) applyDesign(c *ui.Context) {
	cur := c.Theme()
	dark := cur.Dark
	switch a.settings.Theme {
	case models.ThemeDark:
		dark = true
	case models.ThemeLight:
		dark = false
	}
	if a.cachedTheme != nil && a.cachedThemeDark == dark && a.cachedThemeName == a.settings.ThemeName && a.cachedUIFont == a.settings.UIFont {
		c.SetTheme(a.cachedTheme)
		return
	}
	base := *cur
	base.Dark = dark
	design.SetActiveTheme(design.ThemeName(a.settings.ThemeName))
	p := deskPalette(&base)
	design.ApplyTheme(&base, p)
	base.Font = a.uiFontFamily()
	a.cachedTheme = &base
	a.cachedThemeDark = dark
	a.cachedThemeName = a.settings.ThemeName
	a.cachedUIFont = a.settings.UIFont
	a.cachedEditorTheme = nil
	a.cachedReaderDarkTheme = nil
	c.SetTheme(&base)
}

// cardMaterial is the shared card surface: a sheet background, hairline
// border, and light-mode dual micro-shadow. Dark cards stay flat.
func cardMaterial(c *ui.Context) ui.Element {
	return kit.CardMaterial(c)
}

// moduleHead is a card's header: a title, the hint under it, an optional state
// pill beside the title and the actions at the end of its row.
type moduleHead struct {
	Title   string
	Hint    string
	State   string
	Actions func()
}

func moduleCard(c *ui.Context, head moduleHead, body func()) {
	modulePane(c, head, body).FillWidth()
}

// modulePane builds the same card but leaves its size to the caller, for a pane that sits
// beside another one and takes a fixed width or a share of the row. The padding is 16 DIP,
// the title sits 4 DIP above its hint, and the body starts 12 DIP below the header.
func modulePane(c *ui.Context, head moduleHead, body func()) ui.Element {
	p := deskPalette(c.Theme())
	return cardMaterial(c).MinHeight(0).Padding(Space5).Children(func() {
		ui.Column(c).FillWidth().Grow(1).MinHeight(0).Gap(Space4).Children(func() {
			ui.Column(c).FillWidth().Shrink(0).Gap(Space1).Children(func() { cardHead(c, p, head) })
			body()
		})
	})
}

// cardHead draws the title row and hint a module card opens with. It is split out only so a
// card drawn without a body still shares the same header rhythm.
func cardHead(c *ui.Context, p design.Palette, head moduleHead) {
	if head.Title != "" {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space3).Children(func() {
			ui.Text(c, head.Title).FontSize(TypeHeadingSize).FontWeight(600).LetterSpacing(-0.2).MaxLines(1).Shrink(0)
			if head.State != "" {
				statusPillIn(c, head.State, p.InkMuted)
			}
			ui.Spacer(c).Grow(1)
			if head.Actions != nil {
				head.Actions()
			}
		})
	}
	if head.Hint != "" {
		ui.Text(c, head.Hint).FontSize(TypeSmallSize).TextColor(p.InkMuted).MaxLines(1)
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
	et.ActiveLine = ui.Transparent
	et.LineNumber = p.InkMuted.Alpha(0.55)
	et.Selection = p.Selection
	et.InactiveSelection = p.Selection.Alpha(0.45)
	et.Cursor = p.Accent
	return et
}

// masthead is the one title row every top-level page shares: the fluid page
// title, a quiet inline subtitle and the page actions aligned to the trailing
// edge. Section content stays aligned to the start of this row.
func (a *App) masthead(c *ui.Context, title, subtitle string, actions func()) {
	p := deskPalette(c.Theme())
	ui.Row(c).FillWidth().Gap(Space3).Wrap().AlignItems(ui.Center).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(Space3).AlignItems(ui.Baseline).Children(func() {
			ui.Text(c, title).Font(a.uiFontFamily()).FontSize(pageTitleSize(c)).FontWeight(600).
				LineHeight(TypeTitleLine).LetterSpacing(pageTitleTracking).MaxLines(1)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(TypeSmallSize).TextColor(p.InkTertiary).
					FontFeatures("tnum").MaxLines(1)
			}
		})
		if actions != nil {
			ui.Row(c).Gap(Space2).AlignItems(ui.Center).Children(actions)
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
func pageTitle(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(pageTitleSize(c)).FontWeight(600).LineHeight(TypeTitleLine).LetterSpacing(pageTitleTracking)
}

func pageTitleSize(c *ui.Context) float32 {
	width, _ := c.Size()
	return fluidSize(width, titleCompactWidth, titleWideWidth, 24, 28)
}

func sectionLabel(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(TypeCaptionSize).FontWeight(400).TextColor(deskPalette(c.Theme()).InkMuted)
}

// ruledSectionHead draws a quiet editorial section header: semibold title,
// an optional tabular count pill, optional trailing actions, and a 1 px
// hairline rule spanning the column.
func ruledSectionHead(c *ui.Context, title, count string, actions func()) {
	p := deskPalette(c.Theme())
	ui.Column(c).FillWidth().Gap(Space2).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
			ui.Text(c, title).FontSize(TypeHeadingSize).FontWeight(600).MaxLines(1).Shrink(0)
			if count != "" {
				statusPillIn(c, count, p.InkMuted)
			}
			ui.Spacer(c).Grow(1)
			if actions != nil {
				actions()
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(p.RuleMid)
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
