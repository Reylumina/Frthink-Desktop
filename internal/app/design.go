package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// themeCacheState caches the theme pairs and per-surface themes built for the
// current appearance settings.
type themeCacheState struct {
	cachedThemeDark       bool
	cachedThemeName       string
	cachedUIFont          models.ReaderFontChoice
	cachedTheme           *ui.Theme
	cachedLightTheme      *ui.Theme
	cachedDarkTheme       *ui.Theme
	cachedThemePair       designThemeKey
	cachedReaderDarkKey   readerDarkThemeKey
	cachedReaderDarkTheme *ui.Theme
	cachedEditorThemeKey  editorThemeKey
	cachedEditorTheme     *editor.Theme
	cachedMDKey           markdownThemeKey
	cachedMDTheme         *markdown.Theme
}

// deskStyle builds attributes from the active palette and rebuilds them when
// the window's theme changes.
func deskStyle(c *ui.Context, build func(design.Palette) style.Attr) style.Attr {
	return style.Dynamic(func() style.Attr {
		return build(design.For(c.Theme()))
	})
}

// themeStyle builds attributes from the active theme and palette, for the few
// controls whose appearance also depends on light or dark mode.
func themeStyle(c *ui.Context, build func(*ui.Theme, design.Palette) style.Attr) style.Attr {
	return style.Dynamic(func() style.Attr {
		t := c.Theme()
		return build(t, design.For(t))
	})
}

// sizeStyle builds attributes from the current window size and rebuilds them
// when the window resizes or zooms.
func sizeStyle(c *ui.Context, build func(ui.Size) style.Attr) style.Attr {
	return style.Dynamic(func() style.Attr {
		return build(c.Size().Get())
	})
}

// deskColor returns a reactive color selected from the active palette.
func deskColor(c *ui.Context, pick func(design.Palette) style.Color) func() style.Color {
	return func() style.Color {
		return pick(design.For(c.Theme()))
	}
}

// deskCardStyle paints a raised sheet with the same light-mode dual micro
// shadow and dark-mode tonal separation as kit.CardMaterial.
func deskCardStyle(c *ui.Context) style.Attr {
	return themeStyle(c, func(t *ui.Theme, p design.Palette) style.Attr {
		attrs := style.Of(
			style.Background(p.Sheet),
			style.BorderWidth(1),
			style.BorderColor(p.Rule),
		)
		if t.Dark {
			return attrs
		}
		return style.Of(
			attrs,
			style.Shadow(
				style.BoxShadow{X: 0, Y: 1, Blur: 2, Color: p.ShadowFaint},
				style.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: -2, Color: p.ShadowRaised},
			),
		)
	})
}

// deskFloatingStyle gives a popover or floating pill its sheet face, hairline
// rim and shared elevation step.
func deskFloatingStyle(c *ui.Context, level int) style.Attr {
	return deskStyle(c, func(p design.Palette) style.Attr {
		dy, blur, color := design.Elevation(p, level)
		return style.Of(
			style.Background(p.Sheet),
			style.BorderWidth(1),
			style.BorderColor(p.Rule),
			style.Shadow(style.BoxShadow{X: 0, Y: dy, Blur: blur, Color: color}),
		)
	})
}

// centerFillStyle centers content in the full parent box; empty, loading and
// placeholder pages share it so they sit on one optical axis.
var centerFillStyle = style.Of(
	style.Width(style.Fill),
	style.Height(style.Fill),
	style.Align(style.Center),
	style.Justify(style.Center),
)

// fillAreaStyle stretches a surface to fill the parent box.
var fillAreaStyle = style.Of(
	style.Width(style.Fill),
	style.Height(style.Fill),
)

// fillScrollStyle fills a scrollable pane: full width and height, allowed to
// shrink below its content so the inner list owns the overflow.
var fillScrollStyle = style.Of(
	style.Width(style.Fill),
	style.Height(style.Fill),
	style.MinHeight(0),
)

// absoluteFillStyle pins a surface to all four edges of its positioned
// parent, for rounding over a chart or under a gradient veil.
var absoluteFillStyle = style.Of(
	style.Position(style.Absolute),
	style.Top(0),
	style.Left(0),
	style.Right(0),
	style.Bottom(0),
)

// formRowStyle lays out one row of a settings form: full width, tall enough
// for a control, with the shared row gap and centered alignment.
var formRowStyle = style.Of(
	style.Width(style.Fill),
	style.MinHeight(ControlHeightRow),
	style.Gap(Space3),
	style.Align(style.Center),
)

// underlineTab renders a quiet editorial tab sitting on a baseline rule: active
// tabs carry a 2 px accent bottom border and semibold ink; inactive tabs stay
// muted and brighten on hover.
func underlineTab(label string, active bool, fontSize, height, padX float32) ui.Element {
	return underlineTabWith(label, func() bool { return active }, fontSize, height, padX)
}

// underlineTabReactive is underlineTab with a selection owned by a reactive
// caller, so only the tab whose active state changes updates its appearance.
func underlineTabReactive(label string, active func() bool, fontSize, height, padX float32) ui.Element {
	return underlineTabWith(label, active, fontSize, height, padX)
}

func underlineTabWith(label string, active func() bool, fontSize, height, padX float32) ui.Element {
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
	tab := clickableBase().Label(label).Role(ui.RoleTab).AccessSelected(active).Style(attrs...).FocusRing(false)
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

// quietButton is the short secondary action that sits inside a form row, where its
// 32 DIP height matches the text inputs beside it.
func quietButton(label string) ui.Element {
	return kit.QuietButton(label)
}

// secondaryButton is the soft tonal capsule action at the primary button's height,
// pairing cleanly beside a solid primary capsule in page headers and heroes.
func secondaryButton(label string) ui.Element {
	return kit.SecondaryButton(label)
}

func primaryButton(label string) ui.Element {
	return kit.PrimaryButton(label)
}

// primaryButtonHeight is the signature full-pill primary capsule at a custom height.
func primaryButtonHeight(label string, height float32) ui.Element {
	return kit.PrimaryButtonHeight(label, height)
}

func textAction(label string) ui.Element {
	return kit.TextAction(label)
}

// statusPill labels a state rather than an action, so it does not sit in a row of
// clickable links looking like one more thing to press.
func statusPill(label string) {
	c := ui.Current()
	statusPillIn(label, deskColor(c, func(p design.Palette) style.Color { return p.Accent }))
}

// statusPillIn is the same pill in a chosen color: an event still in motion reads as
// accent while a settled one reads as done, which is how iOS tints them.
func statusPillIn[V style.ColorValue](label string, color V) {
	kit.StatusPill(label, color)
}

// emptyState draws the shared quiet empty state: a recessed circular icon well,
// a concise title, an optional hint and an optional primary action.
func emptyState(glyph *ui.SVG, title, hint, actionLabel string, onAction func()) {
	kit.EmptyState(glyph, title, hint, actionLabel, onAction)
}

// skeletonBar is one recessed pill strip for loading placeholders.
func skeletonBar() ui.Element {
	return kit.SkeletonBar()
}

// errorCallout is the shared soft danger-bordered surface for an inline error
// with optional detail and retry action.
func errorCallout(message, detail, retryLabel string, onRetry func()) {
	kit.ErrorCallout(message, detail, retryLabel, onRetry)
}

// headerIconButton is a 32 DIP ghost control for the page header: a 16 DIP
// line icon on a quiet surface, with its label as tooltip and accessible name,
// keeping utility actions from competing with the book title.
func headerIconButton(glyph *ui.SVG, label string) ui.Element {
	return kit.HeaderIconButton(glyph, label)
}

func dangerAction(label string) ui.Element {
	return kit.DangerAction(label)
}

func iconButton(icon *ui.SVG, label string) ui.Element {
	return kit.IconButton(icon, label)
}

// kbdChip draws a tactile keyboard shortcut keycap matching the warm-paper
// hairline grammar of stringers.io/styles/.
func kbdChip(text string) {
	kit.KbdChip(text)
}

// divider is the one line the product draws between regions. It takes the same
// color as a panel's edge and the splitter, so a rule inside a sheet and the
// sheet's own hairline read as the same line rather than two weights.
func divider() {
	kit.HairlineRule()
}

// clickableBase is the app's button base. MyGo's plain button reports the
// arrow cursor, so every row and icon button the app builds from it would
// read as static text under the pointer; the hand is what says a click is
// available. Anything that acts on click goes through here, and a control
// MyGo builds itself, such as a select's trigger, sets the cursor at its own
// call site.
func clickableBase() ui.Element {
	return kit.Clickable()
}

// checkBox is the app's shared custom-drawn check box.
func checkBox(value *bool, label string) ui.Element {
	return kit.Checkbox(value, label)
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
		style.Background(deskColor(c, func(p design.Palette) style.Color { return p.Rule })),
	)
}

// libraryEntry describes one row in a library index. Title and Detail are the
// two lines; Trailing adds a control at the end, usually the row's switch.
type libraryEntry struct {
	Label        string
	Title        string
	Detail       string
	Warning      bool
	Selected     bool
	SelectedFunc func() bool
	Trailing     func()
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
func libraryRow(entry libraryEntry) ui.Element {
	c := ui.Current()
	selected := func() bool { return entry.Selected }
	if entry.SelectedFunc != nil {
		selected = entry.SelectedFunc
	}
	rowStyle := []style.Attr{
		style.Width(style.Fill),
		style.Padding(Space2, Space2),
		style.Gap(Space2),
		style.Align(style.Center),
		style.Radius(RadiusControl),
		motionHover,
	}
	rowStyle = append(rowStyle, style.Dynamic(func() style.Attr {
		p := design.For(c.Theme())
		if selected() {
			return style.Background(p.Selected)
		}
		return style.Hover(style.Background(p.Hover))
	}))
	outer := ui.Row().Style(rowStyle...)
	var button ui.Element
	outer.Children(func() {
		button = clickableBase().Label(entry.Label).Style(
			style.Grow(1),
			style.MinWidth(0),
			style.Padding(0),
			style.Align(style.Center),
			style.Radius(RadiusTight),
			style.Pressed(style.Scale(0.99)),
			motionSurface,
		).AccessSelected(selected)
		button.Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(Space1)).Children(func() {
				ui.Text(entry.Title).Style(style.FontSize(TypeUISize), style.FontWeight(600), style.MaxLines(1))
				if entry.Detail != "" {
					ui.Text(entry.Detail).Style(
						style.FontSize(TypeCaptionSize),
						style.MaxLines(1),
						style.FontFeatures("tnum"),
						deskStyle(c, func(p design.Palette) style.Attr {
							color := p.InkMuted
							if entry.Warning {
								color = p.Warning
							}
							return style.TextColor(color)
						}),
					)
				}
			})
		})
		if entry.Trailing != nil {
			entry.Trailing()
		}
	})
	return button
}
