package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// The shared kit glyphs stay available under their package-local names so
// every screen in internal/app keeps reading one icon set.
var (
	iconBook         = kit.IconBook
	iconBookPages    = kit.IconBookPages
	iconCoverBook    = kit.IconCoverBook
	iconBookShelf    = kit.IconBookShelf
	iconPen          = kit.IconPen
	iconRead         = kit.IconRead
	iconGlobe        = kit.IconGlobe
	iconTranslate    = kit.IconTranslate
	iconSpark        = kit.IconSpark
	iconModel        = kit.IconModel
	iconGear         = kit.IconGear
	iconArchive      = kit.IconArchive
	iconUniverse     = kit.IconUniverse
	iconPlanet       = kit.IconPlanet
	iconPrompt       = kit.IconPrompt
	iconStorage      = kit.IconStorage
	iconPalette      = kit.IconPalette
	iconInfo         = kit.IconInfo
	iconPlus         = kit.IconPlus
	iconChevron      = kit.IconChevron
	iconChevronRight = kit.IconChevronRight
	iconArrow        = kit.IconArrow
	iconTrash        = kit.IconTrash
	iconCheck        = kit.IconCheck
	iconCircle       = kit.IconCircle
	iconSliders      = kit.IconSliders
	iconFolder       = kit.IconFolder
	iconMore         = kit.IconMore
	iconCopy         = kit.IconCopy
	iconRefresh      = kit.IconRefresh
	iconSearch       = kit.IconSearch
	iconX            = kit.IconX
	iconThemeSystem  = kit.IconThemeSystem
	iconThemeLight   = kit.IconThemeLight
	iconThemeDark    = kit.IconThemeDark
)

// appearanceCycleButton is the 3-in-1 System / Light / Dark cycling icon.
func (a *App) appearanceCycleButton() {
	c := ui.Current()
	mode := a.themeMode
	glyph := func() *ui.SVG {
		switch mode.Get() {
		case models.ThemeLight:
			return iconThemeLight
		case models.ThemeDark:
			return iconThemeDark
		default:
			return iconThemeSystem
		}
	}
	tip := func() string {
		switch mode.Get() {
		case models.ThemeLight:
			return "外观：浅色（点击切换深色）"
		case models.ThemeDark:
			return "外观：深色（点击切换跟随系统）"
		default:
			return "外观：跟随系统（点击切换浅色）"
		}
	}
	btn := clickableBase().Label("切换外观").Style(
		style.Width(34),
		style.Height(34),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Radius(RadiusControl),
		style.Background(style.Transparent),
		style.Pressed(style.Scale(0.95)),
		motionPress,
		deskStyle(c, func(p palette) style.Attr {
			return style.Hover(style.Background(p.Hover))
		}),
	).Tooltip(tip)
	btn.Children(func() {
		ui.Icon(glyph).Style(
			style.Width(16),
			style.Height(16),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
	})
	btn.OnClick(func() {
		switch mode.Peek() {
		case models.ThemeLight:
			a.settings.Theme = models.ThemeDark
		case models.ThemeDark:
			a.settings.Theme = models.ThemeSystem
		default:
			a.settings.Theme = models.ThemeLight
		}
		a.scheduleSettingsSave()
		a.ApplyTheme()
	})
}
