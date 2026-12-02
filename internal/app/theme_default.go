package app

import "frthink/internal/design"

// applyDefaultTheme resolves a settings document that names no palette family.
// An archive written before the families existed has none, and a fresh install
// gets its settings from NewSettings, which names none either. Both resolve to
// 暖陶纸感: it is the desk the product is drawn for, so an author starts on the
// intended palette instead of a neutral one.
func (a *App) applyDefaultTheme() {
	if design.KnownTheme(a.settings.ThemeName) {
		return
	}
	// New() runs before the window loop, so the debounced save cannot be armed
	// here; the resolved family is written the next time settings are saved, and
	// this rule re-resolves it on every launch until then.
	a.settings.ThemeName = string(design.ThemeEditorial)
}
