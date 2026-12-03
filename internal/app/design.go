package app

import (
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/models"
	"frthink/internal/design"
)

// designSans is the platform UI family, kept as the package-local name the
// surfaces use.
const designSans = design.FontFamily

func (a *App) readerFontFamily() string {
	return fontFamilyFor(a.settings.ReaderFont)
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
	base := *c.Theme()
	dark := base.Dark
	switch a.settings.Theme {
	case models.ThemeDark:
		dark = true
	case models.ThemeLight:
		dark = false
	}
	if a.cachedTheme != nil && a.cachedThemeDark == dark && a.cachedThemeName == a.settings.ThemeName {
		c.SetTheme(a.cachedTheme)
		return
	}
	base.Dark = dark
	design.SetActiveTheme(design.ThemeName(a.settings.ThemeName))
	p := deskPalette(&base)
	design.ApplyTheme(&base, p)
	a.cachedTheme = &base
	a.cachedThemeDark = dark
	a.cachedThemeName = a.settings.ThemeName
	c.SetTheme(&base)
}

// fieldColor is deliberately a step darker than a sheet: a control is a well,
// not another white rectangle floating on the page.
func fieldColor(t *ui.Theme) ui.Color { return deskPalette(t).Field }

// railColor separates the shelf from the page without a second material.
func railColor(t *ui.Theme) ui.Color { return deskPalette(t).Rail }

// card is the one raised surface used by the shelf and settings. It has no
// decorative gradient; the sheet face, a 1 pt rule and the resting shadow of
// the elevation ladder are the material.
func card(c *ui.Context) ui.Element {
	return cardMaterial(c).Transition(motionSurface)
}

// cardMaterial is the raised sheet without the motion: a sheet face, one step
// above the page, separated by its shadow and its radius alone. The hairline
// that used to draw its edge is gone; on a page that already carries rules,
// a second line around every card read as a box rather than a surface.
func cardMaterial(c *ui.Context) ui.Element {
	p := deskPalette(c.Theme())
	_, _, shadow := elevation(p, 1)
	return ui.Column(c).Background(p.Sheet).Radius(RadiusSheet).
		Border(1, p.Rule.Alpha(0.7)).Shadow(0, 1, 4, 0, shadow.Alpha(0.55))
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
	return cardMaterial(c).MinHeight(0).Padding(Space4).Children(func() {
		ui.Column(c).FillWidth().Grow(1).MinHeight(0).Gap(Space3).Children(func() {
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
			ui.Text(c, head.Title).FontSize(TypeHeadingSize).FontWeight(600)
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
// palette, leaving a plain page with an ink caret.
func manuscriptEditorTheme(t *ui.Theme) *editor.Theme {
	et := editor.DefaultTheme(t)
	// The manuscript is a white sheet; the page around it is the same white,
	// so the text sits on paper rather than on a tinted band.
	et.Background = deskPalette(t).Sheet
	et.Text = t.Text
	et.ActiveLine = ui.Transparent
	et.LineNumber = t.TextMuted.Alpha(0.55)
	et.Selection = t.Selection
	et.InactiveSelection = t.Selection.Alpha(0.45)
	et.Cursor = t.Accent
	return et
}

// pageHeader gives every page the same quiet masthead: the title, an optional
// subtitle and the page's actions on one baseline. The first parameter is kept so
// callers that pass an eyebrow still compile; pages start with their title.
func pageHeader(c *ui.Context, _, title, subtitle string, actions func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.End).Gap(Space4).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(Space1).Children(func() {
			pageTitle(c, title)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(TypeCaptionSize).TextColor(t.TextMuted).LineHeight(TypeBodyLine)
			}
		})
		if actions != nil {
			ui.Row(c).Gap(Space2).AlignItems(ui.Center).Children(actions)
		}
	})
}

// Title sizes follow the Windows Fluent ramp at wide widths: Title is 28 pt
// and Subtitle is 20 to 22 pt. A hard step at one DIP width lands on a common
// Windows laptop size (1920 by 1080 at 150% is 1280 DIPs), where dragging the
// window by one pixel would move the title by four points. The compact and
// wide endpoints are therefore joined by a short linear band and rounded to
// half a point; no window width has a visible seam.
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

// pageTitle draws the one heading every page shares. The size steps down with the window
// in pageTitleSize, while the weight and the leading stay put, which is what makes the
// pages read as one product.
func pageTitle(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(pageTitleSize(c)).FontWeight(600).LineHeight(TypeTitleLine).LetterSpacing(-0.5)
}

func pageTitleSize(c *ui.Context) float32 {
	width, _ := c.Size()
	return fluidSize(width, titleCompactWidth, titleWideWidth, 24, 28)
}

func workspaceTitleSize(c *ui.Context) float32 {
	width, _ := c.Size()
	return fluidSize(width, titleCompactWidth, titleWideWidth, 20, 22)
}

func readerTitleSize(c *ui.Context) float32 {
	width, _ := c.Size()
	return fluidSize(width, titleCompactWidth, titleWideWidth, 20, 22)
}

func sectionLabel(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(TypeCaptionSize).FontWeight(400).TextColor(c.Theme().TextMuted)
}

// quietButton is the short secondary action that sits inside a form row, where its
// 32 DIP height matches the text inputs beside it.
func quietButton(c *ui.Context, label string) ui.Element {
	t := c.Theme()
	button := ui.Button(c, label).Cursor(ui.CursorPointer).Height(ControlHeight).Padding(0, Space3).Radius(RadiusControl).
		Background(ui.Transparent).Border(1, t.Border).
		TextColor(t.Text).FontSize(TypeCaptionSize).Transition(motionPress)
	if button.Hovered() {
		button.Background(t.SurfaceHover).BorderColor(t.Text.Alpha(0.22))
	}
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

// secondaryButton is the same outlined action at the primary button's height, for a
// page header or a card header where the two share one row. A 32 DIP control beside
// a 36 DIP primary leaves a four-point step that reads as a mistake.
func secondaryButton(c *ui.Context, label string) ui.Element {
	t := c.Theme()
	button := ui.Button(c, label).Cursor(ui.CursorPointer).Height(ControlHeightLarge).Padding(0, Space3).Radius(RadiusControl).
		Background(ui.Transparent).Border(1, t.Border).
		TextColor(t.Text).FontSize(TypeSmallSize).FontWeight(400).Transition(motionPress)
	if button.Hovered() {
		button.Background(t.SurfaceHover).BorderColor(t.Text.Alpha(0.22))
	}
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

func primaryButton(c *ui.Context, label string) ui.Element {
	return primaryButtonHeight(c, label, ControlHeightLarge)
}

// primaryButtonHeight is the same primary at another height, for a control
// row that holds every control at that height, as the composer's footer does.
func primaryButtonHeight(c *ui.Context, label string, height float32) ui.Element {
	button := ui.PrimaryButton(c, label).Cursor(ui.CursorPointer).Height(height).Radius(RadiusControl).Padding(0, Space4).
		FontSize(TypeUISize).FontWeight(600).Transition(motionPress)
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

func textAction(c *ui.Context, label string) ui.Element {
	t := c.Theme()
	button := ui.Button(c, label).Cursor(ui.CursorPointer).Height(ControlHeightSmall).Padding(0, Space2).Radius(RadiusTight).
		Background(ui.Transparent).Border(0, ui.Transparent).TextColor(t.TextMuted).FontSize(TypeCaptionSize).
		Justify(ui.Start).Transition(motionPress)
	if button.Hovered() {
		button.Background(t.SurfaceHover).TextColor(t.Accent)
	}
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

// statusPill labels a state rather than an action, so it does not sit in a row of
// clickable links looking like one more thing to press.
func statusPill(c *ui.Context, label string) {
	statusPillIn(c, label, c.Theme().Success)
}

// statusPillIn is the same pill in a chosen color: an event still in motion reads as
// accent while a settled one reads as done, which is how iOS tints them.
func statusPillIn(c *ui.Context, label string, color ui.Color) {
	t := c.Theme()
	ui.Box(c).Height(24).Padding(0, Space3).Radius(RadiusPill).Background(t.Surface).
		Border(1, t.Border).Transition(motionSurface).Center().Children(func() {
		ui.Text(c, label).FontSize(TypeCaptionSize).TextColor(color).FontFeatures("tnum")
	})
}

// headerIconButton is a 32 DIP ghost control for the page header: a 16 DIP
// line icon on a quiet surface, with its label as tooltip and accessible name.
// Quiet.md and shadcn use this shape so six text links do not compete with the
// book title.
func headerIconButton(c *ui.Context, glyph *ui.SVG, label string) ui.Element {
	t := c.Theme()
	button := clickableBase(c).Label(label).Size(ControlHeight, ControlHeight).Center().
		Radius(RadiusControl).Background(ui.Transparent).Transition(motionPress).Tooltip(label)
	if button.Hovered() {
		button.Background(t.SurfaceHover)
	}
	if button.Pressed() {
		button.Scale(0.95, 0.95)
	}
	button.Children(func() {
		ui.Icon(c, glyph).Size(16, 16).TextColor(t.TextMuted.Alpha(0.75))
	})
	return button
}

// headerTextButton pairs the icon with the value it controls, for the header
// actions whose current state matters: the manuscript and the POV.
func headerTextButton(c *ui.Context, glyph *ui.SVG, label, text string) ui.Element {
	t := c.Theme()
	button := clickableBase(c).Label(label).Height(ControlHeight).Padding(0, Space2).
		Gap(Space1).AlignItems(ui.Center).Radius(RadiusControl).
		Background(ui.Transparent).Transition(motionPress).Tooltip(label)
	if button.Hovered() {
		button.Background(t.SurfaceHover)
	}
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	button.Children(func() {
		ui.Icon(c, glyph).Size(16, 16).TextColor(t.TextMuted.Alpha(0.75))
		ui.Text(c, text).FontSize(TypeCaptionSize).TextColor(t.TextMuted.Alpha(0.75)).MaxLines(1)
	})
	return button
}

func dangerAction(c *ui.Context, label string) ui.Element {
	t := c.Theme()
	button := ui.Button(c, label).Cursor(ui.CursorPointer).Height(28).Padding(0, Space2).Radius(RadiusTight).
		Background(ui.Transparent).Border(0, ui.Transparent).TextColor(t.Danger).FontSize(TypeCaptionSize).
		Transition(motionPress)
	if button.Hovered() {
		button.Background(t.Danger.Alpha(0.10)).TextColor(t.Danger)
	}
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	return button
}

func iconButton(c *ui.Context, icon *ui.SVG, label string) ui.Element {
	t := c.Theme()
	button := clickableBase(c).Label(label).Size(ControlHeightSmall, ControlHeightSmall).Center().Radius(RadiusTight).
		Background(ui.Transparent).Transition(motionPress)
	button.Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(t.TextMuted)
	})
	if button.Hovered() {
		button.Background(t.SurfaceHover)
	}
	if button.Pressed() {
		button.Scale(0.94, 0.94)
	}
	return button
}

// divider is the one line the product draws between regions. It takes the same
// color as a panel's edge and the splitter, so a rule inside a sheet and the
// sheet's own hairline read as the same line rather than two weights.
func divider(c *ui.Context) {
	t := c.Theme()
	ui.Box(c).FillWidth().Height(1).Background(t.Border)
}

// clickableBase is the app's button base. MyGo's plain button reports the
// arrow cursor, so every row and icon button the app builds from it would
// read as static text under the pointer; the hand is what says a click is
// available. Anything that acts on click goes through here, and a control
// MyGo builds itself, such as a select's trigger, sets the cursor at its own
// call site.
func clickableBase(c *ui.Context) ui.Element {
	return ui.ButtonBase(c).Cursor(ui.CursorPointer)
}

// checkBox is the app's check box, for the same reason: the native one keeps
// the arrow cursor even though a click toggles it.
func checkBox(c *ui.Context, value *bool, label string) ui.Element {
	return ui.Checkbox(c, value, label).Cursor(ui.CursorPointer).Transition(motionSwitch)
}

// keepOneLine holds a variable-length label to one line, so the controls
// beside it keep their place however long a book title, entity name or model
// name gets. The label ends in an ellipsis once it is cut, and offers its full
// text as a tooltip only when that happens. The truncation flag describes the
// previous frame, which is why the check runs right after the text is built.
func keepOneLine(label ui.Element, text string) {
	label.SingleLine()
	if label.Truncated() {
		label.Tooltip(text)
	}
}

// actionRule separates two clusters of header actions: reading and point of
// view on one side, editing on the other, the next step last.
func actionRule(c *ui.Context) {
	ui.Box(c).Width(1).Height(16).Background(deskPalette(c.Theme()).Rule)
}

// libraryEntry describes one row in a library index. Title and Detail are the
// two lines; Trailing adds a control at the end, usually the row's switch.
type libraryEntry struct {
	Label    string
	Title    string
	Detail   string
	Warning  bool
	Selected bool
	Trailing func()
}

// libraryRow draws one selectable row of a library index. Selection is a
// neutral fill instead of an accent edge, so the accent in a library view stays
// with the primary action. The universe, skill and prompt indexes all use it, so
// a row looks the same wherever it appears.
//
// The row is a plain Row around a label button, not one button wrapping the
// trailing control: a switch nested inside a button disappears from the
// accessibility tree and cannot take focus, which left the enable switch on the
// universe and skill rows reachable only by pointer.
func libraryRow(c *ui.Context, entry libraryEntry) ui.Element {
	p := deskPalette(c.Theme())
	outer := ui.Row(c).FillWidth().Padding(Space2, Space2).Gap(Space2).AlignItems(ui.Center).
		Radius(RadiusControl).Transition(motionHover)
	if entry.Selected {
		outer.Background(p.Selected)
	} else if outer.Hovered() {
		outer.Background(p.Hover)
	}
	var button ui.Element
	outer.Children(func() {
		button = clickableBase(c).Label(entry.Label).Grow(1).MinWidth(0).Padding(0).
			AlignItems(ui.Center).Radius(RadiusTight).Transition(motionSurface).
			AccessSelected(entry.Selected)
		button.Children(func() {
			ui.Column(c).FillWidth().MinWidth(0).Gap(Space1).Children(func() {
				ui.Text(c, entry.Title).FontSize(TypeUISize).FontWeight(600).MaxLines(1)
				if entry.Detail != "" {
					color := p.InkMuted
					if entry.Warning {
						color = p.Warning
					}
					ui.Text(c, entry.Detail).FontSize(TypeCaptionSize).TextColor(color).MaxLines(1).FontFeatures("tnum")
				}
			})
		})
		if entry.Trailing != nil {
			entry.Trailing()
		}
	})
	if button.Pressed() {
		outer.Scale(0.99, 0.99)
	}
	return button
}

// stylePopover gives a popover panel the floating surface: the sheet face, a
// 1 pt rule, the overlay step of the elevation ladder and the overlay motion.
// Every popover in the app builds on it so they cannot drift apart.
func stylePopover(c *ui.Context, panel ui.Element, width, padding float32) ui.Element {
	p := deskPalette(c.Theme())
	dy, blur, shadow := elevation(p, 2)
	return panel.Width(width).Padding(padding).
		Background(p.Sheet).
		Border(1, p.Edge).Radius(RadiusSheet).Shadow(0, dy, blur, 0, shadow).
		Transition(motionOverlay)
}

func icon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	iconBook         = icon(`<path d="M4 5.5A2.5 2.5 0 0 1 6.5 3H20v16H6.5A2.5 2.5 0 0 0 4 21.5z"/><path d="M4 5.5v16M8 7h8M8 11h6"/>`)
	iconBookBand     = icon(`<path d="M5 5a2 2 0 0 1 2-2h12a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2z"/><path d="M9 3v18"/>`)
	iconBookPages    = icon(`<path d="M4 6a3 3 0 0 1 3-3h13v15H7a3 3 0 0 0-3 3z"/><path d="M4 6v15M9 7h7M9 11h7M9 15h4"/>`)
	iconBookShelf    = icon(`<path d="M3 4h4v16H3z"/><path d="M8.5 4h4v16h-4z"/><path d="m14.8 5.2 3.8-1 3.4 15.2-3.8 1z"/>`)
	iconPen          = icon(`<path d="m4 20 4.5-1L20 7.5 16.5 4 5 15.5z"/><path d="m14.5 6 3.5 3.5"/>`)
	iconRead         = icon(`<path d="M3 5.5A2.5 2.5 0 0 1 5.5 3H12v17H5.5A2.5 2.5 0 0 0 3 22.5z"/><path d="M21 5.5A2.5 2.5 0 0 0 18.5 3H12v17h6.5A2.5 2.5 0 0 1 21 22.5z"/>`)
	iconGlobe        = icon(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a15 15 0 0 1 0 18M12 3a15 15 0 0 0 0 18"/>`)
	iconSpark        = icon(`<path d="m12 3 1.6 5.4L19 10l-5.4 1.6L12 17l-1.6-5.4L5 10l5.4-1.6z"/><path d="m19 16 .8 2.2L22 19l-2.2.8L19 22l-.8-2.2L16 19l2.2-.8z"/>`)
	iconModel        = icon(`<path d="m12 4 8 4.5-8 4.5-8-4.5z"/><path d="m4 13 8 4.5 8-4.5"/>`)
	iconGear         = icon(`<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.9l.1.1-2.8 2.8-.1-.1a1.7 1.7 0 0 0-1.9-.3 1.7 1.7 0 0 0-1 1.5V21h-4v-.1a1.7 1.7 0 0 0-1-1.5 1.7 1.7 0 0 0-1.9.3l-.1.1L4.2 17l.1-.1a1.7 1.7 0 0 0 .3-1.9 1.7 1.7 0 0 0-1.5-1H3v-4h.1a1.7 1.7 0 0 0 1.5-1 1.7 1.7 0 0 0-.3-1.9L4.2 7 7 4.2l.1.1a1.7 1.7 0 0 0 1.9.3 1.7 1.7 0 0 0 1-1.5V3h4v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.9-.3l.1-.1L19.8 7l-.1.1a1.7 1.7 0 0 0-.3 1.9 1.7 1.7 0 0 0 1.5 1h.1v4h-.1a1.7 1.7 0 0 0-1.5 1z"/>`)
	iconArchive      = icon(`<path d="M4 7h16v13H4z"/><path d="M3 3h18v4H3zM9 11h6"/>`)
	iconUniverse     = icon(`<path d="M12 3 20 7.5v9L12 21 4 16.5v-9z"/><path d="M12 3v18M4 7.5l8 4.5 8-4.5"/>`)
	iconPlanet       = icon(`<circle cx="12" cy="12" r="5.5"/><path d="M3.5 14.5c4.6 3.4 12.4 1.2 16.4-4.6M20.5 9.5C15.9 6.1 8.1 8.3 4.1 14.1"/><circle cx="9.5" cy="10" r="1.2" fill="currentColor" stroke="none"/>`)
	iconPlus         = icon(`<path d="M12 5v14M5 12h14"/>`)
	iconChevron      = icon(`<path d="m6 9 6 6 6-6"/>`)
	iconChevronRight = icon(`<path d="m9 6 6 6-6 6"/>`)
	iconArrow        = icon(`<path d="M19 12H5M11 18l-6-6 6-6"/>`)
	iconTrash        = icon(`<path d="M4 7h16M9 7V4h6v3M7 7l1 13h8l1-13M10 11v5M14 11v5"/>`)
	iconCheck        = icon(`<path d="m5 12.5 4.5 4.5L19 7"/>`)
	iconCircle       = icon(`<circle cx="12" cy="12" r="8"/>`)
	iconSliders      = icon(`<path d="M4 7h9M17 7h3M4 17h3M11 17h9"/><circle cx="15" cy="7" r="2"/><circle cx="9" cy="17" r="2"/>`)
	iconFolder       = icon(`<rect x="4" y="4" width="13" height="16" rx="2"/><path d="M8 9h5M8 13h5M17 8h1.5A1.5 1.5 0 0 1 20 9.5v9A1.5 1.5 0 0 1 18.5 20H9"/>`)
	iconMore         = icon(`<circle cx="5" cy="12" r="1.4" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.4" fill="currentColor" stroke="none"/><circle cx="19" cy="12" r="1.4" fill="currentColor" stroke="none"/>`)
	iconCopy         = icon(`<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h3"/>`)
	iconRefresh      = icon(`<path d="M20 11a8 8 0 1 0-2.3 5.7"/><path d="M20 4v7h-7"/>`)
	iconSearch       = icon(`<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>`)
	iconX            = icon(`<path d="M6 6l12 12M18 6 6 18"/>`)
)
