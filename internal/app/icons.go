package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// icon builds a clean, high-clarity 24x24 vector glyph (1.75 pt stroke, round
// caps and joins) following standard modern UI iconography.
func icon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	iconBook         = icon(`<path d="M4 19.5v-15A2.5 2.5 0 0 1 6.5 2H20v20H6.5a2.5 2.5 0 0 1 0-5H20"/><path d="M9 7h6"/>`)
	iconBookPages    = icon(`<path d="M4 19.5v-15A2.5 2.5 0 0 1 6.5 2H20v20H6.5a2.5 2.5 0 0 1 0-5H20"/><path d="M8.5 7h7M8.5 11h5"/>`)
	iconCoverBook    = icon(`<rect x="4" y="2.5" width="16" height="19" rx="2.5"/><path d="M8.5 7.5h7M8.5 11.5h7M8.5 15.5h4"/>`)
	iconBookShelf    = icon(`<path d="M4 19.5V5a2 2 0 0 1 2-2h2.5v16.5"/><path d="M9 19.5V7a2 2 0 0 1 2-2h2.5v14.5"/><path d="m14.5 19.5 1.8-12.3a1.5 1.5 0 0 1 1.7-1.3l2.2.4L18.4 19.5"/><path d="M3 19.5h18"/>`)
	iconPen          = icon(`<path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z"/>`)
	iconRead         = icon(`<path d="M2 3h6a4 4 0 0 1 4 4v14a3 3 0 0 0-3-3H2z"/><path d="M22 3h-6a4 4 0 0 0-4 4v14a3 3 0 0 1 3-3h7z"/>`)
	iconGlobe        = icon(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18"/><path d="M12 3a14 14 0 0 1 0 18"/><path d="M12 3a14 14 0 0 0 0 18"/>`)
	iconTranslate    = icon(`<path d="m5 8 6 6M4 14l6-6 2-3M2 5h12M7 2h1"/><path d="m22 22-5-10-5 10M14 18h6"/>`)
	iconSpark        = icon(`<path d="M12 3l1.9 5.8a2 2 0 0 0 1.3 1.3L21 12l-5.8 1.9a2 2 0 0 0-1.3 1.3L12 21l-1.9-5.8a2 2 0 0 0-1.3-1.3L3 12l5.8-1.9a2 2 0 0 0 1.3-1.3Z"/>`)
	iconModel        = icon(`<path d="m12 3 8.5 4.75L12 12.5 3.5 7.75z"/><path d="m3.5 12.25 8.5 4.75 8.5-4.75M3.5 16.5 12 21.25 20.5 16.5"/>`)
	iconGear         = icon(`<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>`)
	iconArchive      = icon(`<rect x="2" y="3" width="20" height="5" rx="1"/><path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8"/><path d="M10 12h4"/>`)
	iconUniverse     = icon(`<circle cx="12" cy="12" r="5"/><path d="M2 15.5c2.2 2.4 7 1.6 11.4-.9 4.4-2.5 7.4-5.7 8.6-8.1"/><path d="M21.9 6.6c-1.4-2-5.6-1.4-10.4 1.4-4.8 2.8-8.2 6.2-9.5 7.6"/><circle cx="19.2" cy="4.8" r="1" fill="currentColor" stroke="none"/>`)
	iconPlanet       = icon(`<circle cx="12" cy="12" r="5"/><ellipse cx="12" cy="12" rx="10" ry="3.8" transform="rotate(-24 12 12)"/>`)
	iconPrompt       = icon(`<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6M8 13h8M8 17h5"/>`)
	iconStorage      = icon(`<ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M3 5v14a9 3 0 0 0 18 0V5"/><path d="M3 12a9 3 0 0 0 18 0"/>`)
	iconPalette      = icon(`<circle cx="13.5" cy="6.5" r=".7" fill="currentColor" stroke="none"/><circle cx="17.5" cy="10.5" r=".7" fill="currentColor" stroke="none"/><circle cx="8.5" cy="7.5" r=".7" fill="currentColor" stroke="none"/><circle cx="6.5" cy="12.5" r=".7" fill="currentColor" stroke="none"/><path d="M12 2C6.5 2 2 6.5 2 12s4.5 10 10 10c.93 0 1.65-.75 1.65-1.69 0-.43-.18-.83-.44-1.12-.29-.29-.44-.65-.44-1.12a1.64 1.64 0 0 1 1.67-1.67h2c3.05 0 5.55-2.5 5.55-5.55C21.97 6.01 17.46 2 12 2z"/>`)
	iconInfo         = icon(`<circle cx="12" cy="12" r="9"/><path d="M12 16v-4M12 8h.01"/>`)
	iconPlus         = icon(`<path d="M12 5v14M5 12h14"/>`)
	iconChevron      = icon(`<path d="m6 9 6 6 6-6"/>`)
	iconChevronRight = icon(`<path d="m9 18 6-6-6-6"/>`)
	iconArrow        = icon(`<path d="M19 12H5M12 19l-7-7 7-7"/>`)
	iconTrash        = icon(`<path d="M3 6h18M8 6V4a1 1 0 0 1 1-1h6a1 1 0 0 1 1 1v2M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M10 11v6M14 11v6"/>`)
	iconCheck        = icon(`<path d="M20 6 9 17l-5-5"/>`)
	iconCircle       = icon(`<circle cx="12" cy="12" r="9"/>`)
	iconSliders      = icon(`<path d="M21 4h-7M10 4H3M21 12h-9M8 12H3M21 20h-5M12 20H3M14 2v4M8 10v4M16 18v4"/>`)
	iconFolder       = icon(`<path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>`)
	iconMore         = icon(`<circle cx="5" cy="12" r="1.25" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.25" fill="currentColor" stroke="none"/><circle cx="19" cy="12" r="1.25" fill="currentColor" stroke="none"/>`)
	iconCopy         = icon(`<rect width="14" height="14" x="8" y="8" rx="2" ry="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>`)
	iconRefresh      = icon(`<path d="M21 12a9 9 0 1 1-2.64-6.36L21 8"/><path d="M21 3v5h-5"/>`)
	iconSearch       = icon(`<circle cx="11" cy="11" r="7.5"/><path d="m20.5 20.5-4.3-4.3"/>`)
	iconX            = icon(`<path d="M18 6 6 18M6 6l12 12"/>`)
	iconThemeSystem  = icon(`<rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8M12 17v4"/>`)
	iconThemeLight   = icon(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2m-7.07-14.07 1.41 1.41m11.32 11.32 1.41 1.41M2 12h2m16 0h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/>`)
	iconThemeDark    = icon(`<path d="M20.985 12.486a9 9 0 1 1-9.473-9.472c.405-.022.617.46.402.803a6 6 0 0 0 8.268 8.268c.344-.215.825-.004.803.401"/>`)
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
