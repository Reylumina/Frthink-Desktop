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
	c.SetTheme(&base)
}

// fieldColor is a step recessed from paper: a control is a quiet well.
func fieldColor(t *ui.Theme) ui.Color { return deskPalette(t).Field }

// cardMaterial is the shared card surface: sheet background, 1 px top specular
// rim, crisp hairline border, and light-mode ambient shadow (dark mode omits
// murky drop shadows and relies on hairline edge + specular rim).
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
	if a.cachedEditorTheme != nil {
		return a.cachedEditorTheme
	}
	a.cachedEditorTheme = manuscriptEditorTheme(t)
	return a.cachedEditorTheme
}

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

func readerTitleSize(c *ui.Context) float32 {
	width, _ := c.Size()
	return fluidSize(width, titleCompactWidth, titleWideWidth, 20, 22)
}

func sectionLabel(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(TypeCaptionSize).FontWeight(400).TextColor(c.Theme().TextMuted)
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
		ui.Box(c).FillWidth().Height(1).Background(p.Rule.Alpha(0.75))
	})
}

// underlineTab renders a quiet editorial tab sitting on a baseline rule: active
// tabs carry a 2 px accent bottom border and semibold ink; inactive tabs stay
// muted and brighten on hover.
func underlineTab(c *ui.Context, label string, active bool, fontSize, height, padX float32) ui.Element {
	p := deskPalette(c.Theme())
	tab := clickableBase(c).Label(label).Role(ui.RoleTab).AccessSelected(active).
		Height(height).Padding(0, padX).Radius(0).FocusRing(false).
		Background(ui.Transparent).Transition(motionPress)
	if active {
		tab.BorderWidth(0, 0, 2, 0).BorderColor(p.Accent)
	} else {
		tab.Border(0, ui.Transparent)
	}
	if tab.Pressed() {
		tab.Scale(0.97, 0.97)
	}
	tab.Children(func() {
		color, weight := p.InkMuted, 400
		if active {
			color, weight = p.Ink, 600
		} else if tab.Hovered() || tab.Focused() {
			color = p.Ink
			if tab.Focused() {
				tab.Background(p.Hover)
			}
		}
		ui.Text(c, label).FontSize(fontSize).FontWeight(weight).TextColor(color).MaxLines(1)
	})
	return tab
}

// quietButton is the short secondary action that sits inside a form row, where its
// 32 DIP height matches the text inputs beside it.
func quietButton(c *ui.Context, label string) ui.Element {
	return kit.QuietButton(c, label)
}

// secondaryButton is the soft tonal capsule action at the primary button's height,
// pairing cleanly beside a solid primary capsule in page headers and heroes.
func secondaryButton(c *ui.Context, label string) ui.Element {
	return kit.SecondaryButton(c, label)
}

func primaryButton(c *ui.Context, label string) ui.Element {
	return kit.PrimaryButton(c, label)
}

// primaryButtonHeight is the signature full-pill primary capsule with a subtle
// luminous top rim.
func primaryButtonHeight(c *ui.Context, label string, height float32) ui.Element {
	return kit.PrimaryButtonHeight(c, label, height)
}

func textAction(c *ui.Context, label string) ui.Element {
	return kit.TextAction(c, label)
}

// statusPill labels a state rather than an action, so it does not sit in a row of
// clickable links looking like one more thing to press.
func statusPill(c *ui.Context, label string) {
	statusPillIn(c, label, c.Theme().Success)
}

// statusPillIn is the same pill in a chosen color: an event still in motion reads as
// accent while a settled one reads as done, which is how iOS tints them.
func statusPillIn(c *ui.Context, label string, color ui.Color) {
	kit.StatusPill(c, label, color)
}

// headerIconButton is a 32 DIP ghost control for the page header: a 16 DIP
// line icon on a quiet surface, with its label as tooltip and accessible name,
// keeping utility actions from competing with the book title.
func headerIconButton(c *ui.Context, glyph *ui.SVG, label string) ui.Element {
	return kit.HeaderIconButton(c, glyph, label)
}

func dangerAction(c *ui.Context, label string) ui.Element {
	return kit.DangerAction(c, label)
}

func iconButton(c *ui.Context, icon *ui.SVG, label string) ui.Element {
	return kit.IconButton(c, icon, label)
}

// moreMenuButton is the unified 24 pt three-dot menu trigger shared by chat
// turns, replies, and list rows so every overflow menu looks and behaves alike.
func moreMenuButton(c *ui.Context, label string, build func(*ui.Menu)) ui.Element {
	p := deskPalette(c.Theme())
	button := clickableBase(c).Label(label).Tooltip(label).Size(24, 24).Center().Radius(RadiusTight).
		Background(ui.Transparent).Border(0, ui.Transparent).Transition(motionPress)
	color := p.InkTertiary
	if button.Hovered() {
		button.Background(p.Hover)
		color = p.Ink
	}
	if button.Pressed() {
		button.Scale(0.92, 0.92)
	}
	button.Children(func() {
		ui.Icon(c, iconMore).Size(14, 14).TextColor(color)
	})
	button.Menu(build)
	return button
}

// kbdChip draws a tactile keyboard shortcut keycap matching the warm-paper
// hairline grammar of stringers.io/styles/.
func kbdChip(c *ui.Context, text string) {
	kit.KbdChip(c, text)
}

// divider is the one line the product draws between regions. It takes the same
// color as a panel's edge and the splitter, so a rule inside a sheet and the
// sheet's own hairline read as the same line rather than two weights.
func divider(c *ui.Context) {
	kit.HairlineRule(c)
}

// clickableBase is the app's button base. MyGo's plain button reports the
// arrow cursor, so every row and icon button the app builds from it would
// read as static text under the pointer; the hand is what says a click is
// available. Anything that acts on click goes through here, and a control
// MyGo builds itself, such as a select's trigger, sets the cursor at its own
// call site.
func clickableBase(c *ui.Context) ui.Element {
	return kit.Clickable(c)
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
		Border(1, p.Edge).Radius(RadiusSheet).
		InsetShadow(0, 1, 0, 0, p.Rim).
		Shadow(0, dy, blur, 0, shadow).
		Transition(motionOverlay)
}

// applyDefaultTheme resolves a settings document that names no palette family
// to the default 暖陶纸感 editorial desk.
func (a *App) applyDefaultTheme() {
	if design.KnownTheme(a.settings.ThemeName) {
		return
	}
	a.settings.ThemeName = string(design.ThemeEditorial)
}

// scrollFade softens the top and bottom edges of a scroll container with a
// paint-only linear mask so scrolling rows fade cleanly without blocking hits.
func scrollFade(e ui.Element) ui.Element {
	black := ui.RGB(0, 0, 0)
	return e.MaskLinearGradient(ui.LinearGradient{
		Angle: 180,
		Stops: []ui.GradientStop{
			{Color: ui.Transparent, At: 0},
			{Color: black, At: 0.025},
			{Color: black, At: 0.975},
			{Color: ui.Transparent, At: 1},
		},
	})
}
