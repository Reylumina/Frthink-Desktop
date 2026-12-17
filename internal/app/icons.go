package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// icon builds a refined editorial hairline SVG glyph (1.4 pt stroke, round caps
// and joins) aligned to a 24x24 optical frame.
func icon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	iconBook         = icon(`<path d="M4.5 5.5A2.5 2.5 0 0 1 7 3h12.5v16H7a2.5 2.5 0 0 0-2.5 2.5z"/><path d="M4.5 5.5v16M8.5 7.5h7M8.5 11.5h5"/>`)
	iconBookPages    = icon(`<path d="M5 6a2.5 2.5 0 0 1 2.5-2.5H19v15H7.5A2.5 2.5 0 0 0 5 21z"/><path d="M5 6v15M9 8h6.5M9 11.5h6.5M9 15h4"/>`)
	iconCoverBook    = icon(`<rect x="5" y="3.5" width="14" height="17" rx="3"/><path d="M9 8.5h6M9 12h6M9 15.5h3.5"/>`)
	iconBookShelf    = icon(`<path d="M3 20h18"/><rect x="4.5" y="5" width="3.5" height="15" rx="0.8"/><rect x="9.5" y="7" width="3.5" height="13" rx="0.8"/><path d="m14.8 6.4 3.4-.9 2.3 13.7-3.4.8z"/>`)
	iconPen          = icon(`<path d="M16.8 3.8a2.1 2.1 0 0 1 3 3L8.2 18.4 4 19.6l1.2-4.2z"/><path d="m14.5 6.1 3.4 3.4M12 20h8"/>`)
	iconRead         = icon(`<path d="M2.5 6a2.5 2.5 0 0 1 2.5-2.5h4.5A2.5 2.5 0 0 1 12 6v14.5a2 2 0 0 0-2-2H4.5a2 2 0 0 1-2-2z"/><path d="M21.5 6A2.5 2.5 0 0 0 19 3.5h-4.5A2.5 2.5 0 0 0 12 6v14.5a2 2 0 0 1 2-2h5.5a2 2 0 0 0 2-2z"/>`)
	iconGlobe        = icon(`<circle cx="12" cy="12" r="8.5"/><path d="M3.5 12h17M12 3.5a13.5 13.5 0 0 1 0 17M12 3.5a13.5 13.5 0 0 0 0 17"/>`)
	iconTranslate    = icon(`<path d="m4.5 7.5 6.5 0M7.75 5.5v2M5.5 7.5c.3 2.5 1.8 4.4 4.2 5.4M10 7.5c-.4 2.2-1.8 4-4.2 5.2"/><path d="m13 18.5 3.2-8 3.3 8M14 16h4.5"/>`)
	iconSpark        = icon(`<path d="M12 3.5c.8 4.2 2.3 5.7 6.5 6.5-4.2.8-5.7 2.3-6.5 6.5-.8-4.2-2.3-5.7-6.5-6.5 4.2-.8 5.7-2.3 6.5-6.5z"/><path d="M18.8 15.5c.3 1.4.8 1.9 2.2 2.2-1.4.3-1.9.8-2.2 2.2-.3-1.4-.8-1.9-2.2-2.2 1.4-.3 1.9-.8 2.2-2.2z"/>`)
	iconModel        = icon(`<path d="m12 4 7.5 4.2L12 12.4 4.5 8.2z"/><path d="m4.5 12.2 7.5 4.2 7.5-4.2M4.5 16.2 12 20.4l7.5-4.2"/>`)
	iconGear         = icon(`<circle cx="12" cy="12" r="3"/><circle cx="12" cy="12" r="7.5" stroke-dasharray="3.2 2.7"/><path d="M12 2.5v2M12 19.5v2M2.5 12h2M19.5 12h2"/>`)
	iconArchive      = icon(`<rect x="3.5" y="4" width="17" height="3.5" rx="1"/><path d="M5 7.5v11A1.5 1.5 0 0 0 6.5 20h11a1.5 1.5 0 0 0 1.5-1.5v-11M9.5 12h5"/>`)
	iconUniverse     = icon(`<circle cx="12" cy="12" r="8.5"/><path d="M3.5 12h17M12 3.5a13.5 13.5 0 0 1 0 17M12 3.5a13.5 13.5 0 0 0 0 17"/>`)
	iconPlanet       = icon(`<circle cx="12" cy="12" r="5.5"/><path d="M16.2 8.2c2.8-.9 4.9-.8 5.4.3.7 1.4-2.5 4.2-7.3 6.4s-9.2 2.9-9.9 1.5c-.5-1.1.8-2.8 3.2-4.4"/><circle cx="18.5" cy="5.5" r="1" fill="currentColor" stroke="none"/>`)
	iconPrompt       = icon(`<rect x="5" y="3.5" width="14" height="17" rx="2"/><path d="M8.5 8.5h7M8.5 12h7M8.5 15.5h4.5"/>`)
	iconStorage      = icon(`<ellipse cx="12" cy="6.5" rx="7" ry="2.8"/><path d="M5 6.5v11c0 1.5 3.1 2.8 7 2.8s7-1.3 7-2.8v-11"/><path d="M5 12c0 1.5 3.1 2.8 7 2.8s7-1.3 7-2.8"/>`)
	iconPalette      = icon(`<path d="M12 3.5a8.5 8.5 0 0 0 0 17c1.2 0 2-.8 2-1.8 0-.5-.2-.9-.5-1.3-.3-.3-.4-.7-.4-1.1 0-.9.7-1.6 1.6-1.6H17a3.5 3.5 0 0 0 3.5-3.5C20.5 6.8 16.7 3.5 12 3.5z"/><circle cx="8" cy="10" r="1" fill="currentColor" stroke="none"/><circle cx="11.5" cy="7.8" r="1" fill="currentColor" stroke="none"/><circle cx="15.5" cy="9.8" r="1" fill="currentColor" stroke="none"/>`)
	iconInfo         = icon(`<circle cx="12" cy="12" r="8.5"/><path d="M12 11v5"/><circle cx="12" cy="8" r="0.9" fill="currentColor" stroke="none"/>`)
	iconPlus         = icon(`<path d="M12 5.5v13M5.5 12h13"/>`)
	iconChevron      = icon(`<path d="m6.5 9.5 5.5 5.5 5.5-5.5"/>`)
	iconChevronRight = icon(`<path d="m9.5 6.5 5.5 5.5-5.5 5.5"/>`)
	iconArrow        = icon(`<path d="M19 12H5M11 18l-6-6 6-6"/>`)
	iconTrash        = icon(`<path d="M4.5 7h15M9.5 7V4.5h5V7M7 7l1 12.5a1.5 1.5 0 0 0 1.5 1.5h5a1.5 1.5 0 0 0 1.5-1.5L17 7M10.5 11v5M13.5 11v5"/>`)
	iconCheck        = icon(`<path d="m5.5 12.5 4.2 4.2L18.5 7.5"/>`)
	iconCircle       = icon(`<circle cx="12" cy="12" r="7.5"/>`)
	iconSliders      = icon(`<path d="M4 7.5h8.5M16.5 7.5H20M4 16.5h3.5M11.5 16.5H20"/><circle cx="14.5" cy="7.5" r="2"/><circle cx="9.5" cy="16.5" r="2"/>`)
	iconFolder       = icon(`<rect x="4" y="4.5" width="12.5" height="15" rx="2"/><path d="M7.5 9.5h5.5M7.5 13h4M16.5 8.5h1.5a2 2 0 0 1 2 2v7.5a2 2 0 0 1-2 2H9"/>`)
	iconMore         = icon(`<circle cx="5.5" cy="12" r="1.2" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.2" fill="currentColor" stroke="none"/><circle cx="18.5" cy="12" r="1.2" fill="currentColor" stroke="none"/>`)
	iconCopy         = icon(`<rect x="8.5" y="8.5" width="11" height="11" rx="2"/><path d="M15.5 8.5v-2a2 2 0 0 0-2-2h-7a2 2 0 0 0-2 2v7a2 2 0 0 0 2 2h2"/>`)
	iconRefresh      = icon(`<path d="M19.5 11.5a7.5 7.5 0 1 0-2.1 5.3"/><path d="M19.5 4.5v6.5H13"/>`)
	iconSearch       = icon(`<circle cx="11" cy="11" r="6.8"/><path d="m19.5 19.5-3.4-3.4"/>`)
	iconX            = icon(`<path d="M6.5 6.5 17.5 17.5M17.5 6.5 6.5 17.5"/>`)
	iconThemeSystem  = icon(`<rect x="3.5" y="4.5" width="17" height="11.5" rx="2"/><path d="M8.5 19.5h7M12 16v3.5"/>`)
	iconThemeLight   = icon(`<circle cx="12" cy="12" r="3.8"/><path d="M12 3v1.8M12 19.2V21M5.6 5.6l1.3 1.3M17.1 17.1l1.3 1.3M3 12h1.8M19.2 12H21M5.6 18.4l1.3-1.3M17.1 6.9l1.3-1.3"/>`)
	iconThemeDark    = icon(`<path d="M19.8 14.4A8 8 0 1 1 9.6 4.2a6.4 6.4 0 0 0 10.2 10.2z"/>`)
)

// appearanceCycleButton is the 3-in-1 System / Light / Dark cycling icon.
func (a *App) appearanceCycleButton(c *ui.Context) {
	p := deskPalette(c.Theme())
	glyph := iconThemeSystem
	tip := "外观：跟随系统（点击切换浅色）"
	next := models.ThemeLight
	switch a.settings.Theme {
	case models.ThemeLight:
		glyph = iconThemeLight
		tip = "外观：浅色（点击切换深色）"
		next = models.ThemeDark
	case models.ThemeDark:
		glyph = iconThemeDark
		tip = "外观：深色（点击切换跟随系统）"
		next = models.ThemeSystem
	}
	btn := clickableBase(c).Label("切换外观").Size(34, 34).Center().
		Radius(RadiusControl).Background(ui.Transparent).
		Transition(motionPress).Tooltip(tip)
	if btn.Hovered() {
		btn.Background(p.Hover)
	}
	if btn.Pressed() {
		btn.Scale(0.95, 0.95)
	}
	btn.Children(func() {
		ui.Icon(c, glyph).Size(16, 16).TextColor(p.InkMuted)
	})
	if btn.Clicked() {
		a.settings.Theme = next
		a.scheduleSettingsSave()
		if a.window != nil {
			a.ApplyTheme()
		}
		a.Invalidate()
	}
}
