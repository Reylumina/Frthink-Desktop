package app

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/richtext"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// themeCacheState caches the theme pairs and per-surface themes built for the
// current appearance settings.
type themeCacheState struct {
	md                     markdown.Options
	cachedThemeDark        bool
	cachedThemeName        string
	cachedUIFont           models.ReaderFontChoice
	cachedTheme            *ui.Theme
	cachedLightTheme       *ui.Theme
	cachedDarkTheme        *ui.Theme
	cachedThemePair        designThemeKey
	cachedReaderDarkKey    readerDarkThemeKey
	cachedReaderDarkTheme  *ui.Theme
	cachedRichtextThemeKey richtextThemeKey
	cachedRichtextTheme    *richtext.Theme
	cachedMDKey            markdownThemeKey
	cachedMDTheme          *markdown.Theme
}

// designSans is the platform UI family, kept as the package-local name the
// surfaces use.
const designSans = design.FontFamily

func (s *settingsService) readerFontFamily() string {
	return fontFamilyFor(s.settings.ReaderFont)
}

func (s *settingsService) uiFontFamily() string {
	return fontFamilyFor(s.settings.UIFont)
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
	syncSignal(a, &a.appearance.themeMode, a.settings.Theme)
	family := design.ThemeName(a.settings.ThemeName)
	if !design.KnownTheme(string(family)) {
		family = design.ThemeEditorial
	}
	syncSignal(a, &a.appearance.themeFamily, family)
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
	if a.themes.cachedThemePair != key || a.themes.cachedLightTheme == nil || a.themes.cachedDarkTheme == nil {
		light := *cur
		light.Dark = false
		design.ApplyTheme(&light, deskPalette(&light))
		light.Font = a.uiFontFamily()
		dark := *cur
		dark.Dark = true
		design.ApplyTheme(&dark, deskPalette(&dark))
		dark.Font = light.Font
		a.themes.cachedLightTheme = &light
		a.themes.cachedDarkTheme = &dark
		a.themes.cachedThemePair = key
		a.themes.cachedThemeName = name
		a.themes.cachedUIFont = key.font
		a.themes.cachedReaderDarkTheme = nil
		a.themes.cachedRichtextTheme = nil
	}
	switch a.settings.Theme {
	case models.ThemeDark:
		a.themes.cachedTheme, a.themes.cachedThemeDark = a.themes.cachedDarkTheme, true
		c.SetTheme(a.themes.cachedDarkTheme)
	case models.ThemeLight:
		a.themes.cachedTheme, a.themes.cachedThemeDark = a.themes.cachedLightTheme, false
		c.SetTheme(a.themes.cachedLightTheme)
	default:
		c.SetThemes(a.themes.cachedLightTheme, a.themes.cachedDarkTheme)
		if t := ui.Untrack(c.Theme); t != nil && t.Dark {
			a.themes.cachedTheme, a.themes.cachedThemeDark = a.themes.cachedDarkTheme, true
		} else {
			a.themes.cachedTheme, a.themes.cachedThemeDark = a.themes.cachedLightTheme, false
		}
	}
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

// modulePane builds the same card but leaves its size to the caller, for a pane
// that sits beside another one and takes a fixed width or a share of the row.
func modulePane(head moduleHead, body func()) ui.Element {
	return kit.CardMaterial().Style(style.MinHeight(0), style.Padding(Space5)).Children(func() {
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
			title := ui.Text(head.Title)
			if head.TitleValue != nil {
				title = ui.Text(head.TitleValue)
			}
			title.Style(
				style.FontSize(TypeHeadingSize),
				style.FontWeight(600),
				style.LetterSpacing(-0.2),
				style.MaxLines(1),
				style.NoShrink(true),
			)
			if head.State != "" {
				kit.StatusPill(head.State, kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted }))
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
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
		)
	}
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

func pageTitleSizeStyle(c *ui.Context) style.Attr {
	return kit.SizeStyle(c, func(size ui.Size) style.Attr {
		return style.FontSize(fluidSize(size.Width, titleCompactWidth, titleWideWidth, 24, 28))
	})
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
				kit.StatusPill(count, kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted }))
			}
			ui.Spacer().Style(style.Grow(1))
			if actions != nil {
				actions()
			}
		})
		ui.Box().Style(
			style.Width(style.Fill),
			style.Height(1),
			style.Background(kit.DeskColor(c, func(p design.Palette) style.Color { return p.RuleMid })),
		)
	})
}

// underlineTab renders a quiet editorial tab sitting on a baseline rule: active
// tabs carry a 2 px accent bottom border and semibold ink; inactive tabs stay
// muted and brighten on hover.
func underlineTab(label string, active bool, fontSize, height, padX float32) ui.Element {
	return underlineTabReactive(label, func() bool { return active }, fontSize, height, padX)
}

// underlineTabReactive is underlineTab with a selection owned by a reactive
// caller, so only the tab whose active state changes updates its appearance.
func underlineTabReactive(label string, active func() bool, fontSize, height, padX float32) ui.Element {
	c := ui.Current()
	attrs := []style.Attr{
		style.Height(height),
		style.Padding(0, padX),
		style.Radius(0),
		style.Background(style.Transparent),
		style.Pressed(style.Scale(0.97)),
		style.Dynamic(func() style.Attr {
			p := design.For(c.Theme())
			attrs := style.Of(
				style.Hover(style.Background(p.Hover)),
				style.Focused(style.Background(p.Hover)),
			)
			if active() {
				return style.Of(
					attrs,
					style.BorderWidth(0, 0, 2, 0),
					style.BorderColor(p.Accent),
				)
			}
			return style.Of(
				attrs,
				style.BorderWidth(0),
				style.BorderColor(style.Transparent),
			)
		}),
		motionPress,
	}
	tab := kit.Clickable().Label(label).Role(ui.RoleTab).AccessSelected(active).Style(attrs...).FocusRing(false)
	tab.Children(func() {
		ui.Text(label).Style(
			style.FontSize(fontSize),
			style.MaxLines(1),
			style.Dynamic(func() style.Attr {
				p := design.For(c.Theme())
				weight := 400
				color := p.InkMuted
				if active() {
					weight = 600
					color = p.Ink
				}
				return style.Of(
					style.FontWeight(style.Weight(weight)),
					style.TextColor(color),
					style.GroupHover(style.TextColor(p.Ink)),
				)
			}),
		)
	})
	return tab
}

// statusPill labels a state rather than an action, so it does not sit in a row of
// clickable links looking like one more thing to press.
func statusPill(label string) {
	c := ui.Current()
	kit.StatusPill(label, kit.DeskColor(c, func(p design.Palette) style.Color { return p.Accent }))
}

// keepOneLine holds a variable-length label to one line, so the controls
// beside it keep their place however long a book title, entity name or model
// name gets. The label ends in an ellipsis once it is cut, and offers its full
// text as a tooltip only when that happens. The truncation flag describes the
// previous frame, which is why the check runs right after the text is built.
func keepOneLine(label ui.Element, text string) {
	label.Style(style.SingleLine(true))
	if text != "" {
		label.Tooltip(text)
	}
	label.TooltipTruncated()
}

// actionRule separates two clusters of header actions: reading and point of
// view on one side, editing on the other, the next step last.
func actionRule() {
	c := ui.Current()
	ui.Box().Style(
		style.Width(1),
		style.Height(16),
		style.Background(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Rule })),
	)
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
