package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/readerview"
	"frthink/internal/app/settingsview"
	"frthink/internal/core/models"
	"frthink/internal/design"
)

type appearanceHost interface {
	BodyTypography() readerview.Typography
	AppearanceButton()
	scheduleSettingsSave()
	ApplyTheme()
	invalidateSidebar()
	Invalidate()
}

type appearanceController struct {
	settings    *settingsService
	host        appearanceHost
	previewRev  ui.Signal[uint64]
	themeMode   *ui.Signal[models.AppTheme]
	themeFamily *ui.Signal[design.ThemeName]
}

func newAppearanceController(a *App) *appearanceController {
	return &appearanceController{
		settings:    a.settingsService,
		host:        a,
		themeMode:   ui.NewSignal(models.ThemeSystem),
		themeFamily: ui.NewSignal(design.ThemeEditorial),
	}
}

func (c *appearanceController) preview() {
	settingsview.AppearancePreview(settingsview.AppearancePreviewProps{
		PreviewRev: c.previewSignal(),
		Typography: func() settingsview.AppearanceTypography {
			typography := c.host.BodyTypography()
			return settingsview.AppearanceTypography{
				FontFamily:   typography.FontFamily,
				FontSize:     typography.FontSize,
				LineHeight:   typography.LineHeight,
				ParagraphGap: typography.ParagraphGap,
			}
		},
		Paragraphs: appearanceSampleProse,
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
	settingsview.ShortcutsCard(appShortcuts)
}

// appShortcuts mirrors the bindings registered in App.View. A new shortcut
// belongs here in the same change, or the card starts lying.
var appShortcuts = []settingsview.Shortcut{
	{Keys: "Ctrl + B", Action: "收起或展开侧边栏"},
	{Keys: "Ctrl + Shift + F", Action: "专注模式"},
	{Keys: "Ctrl + K", Action: "命令面板"},
	{Keys: "Ctrl + S", Action: "保存"},
	{Keys: "Ctrl + ,", Action: "设置"},
	{Keys: "Ctrl + 1", Action: "创作"},
	{Keys: "Ctrl + 2", Action: "阅读"},
}

func (c *appearanceController) globalSettings() {
	settings := &c.settings.settings
	settingsview.AppearanceControls(settingsview.AppearanceControlsProps{
		ThemeMode:     c.themeMode,
		ThemeFamily:   c.themeFamily,
		CycleButton:   c.host.AppearanceButton,
		OnSelectTheme: c.selectThemeName,
		UIFont:        &settings.UIFont,
		ReaderFont:    &settings.ReaderFont,
		OnFontChange: func(isUI bool) {
			c.host.scheduleSettingsSave()
			if isUI {
				c.host.ApplyTheme()
				c.host.invalidateSidebar()
			}
			c.host.Invalidate()
		},
		BodyFontSize:     &settings.BodyFontSize,
		ReaderLineHeight: &settings.ReaderLineHeight,
		ParagraphGap:     &settings.ParagraphGap,
		OnTypographyChange: func() {
			c.host.scheduleSettingsSave()
			c.bumpPreview()
		},
	})
}

func (c *appearanceController) selectThemeName(name design.ThemeName) {
	c.settings.settings.ThemeName = string(name)
	c.host.scheduleSettingsSave()
	c.host.ApplyTheme()
}
