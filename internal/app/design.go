package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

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

// primaryButtonHeight is the signature full-pill primary capsule at a custom height.
func primaryButtonHeight(c *ui.Context, label string, height float32) ui.Element {
	return kit.PrimaryButtonHeight(c, label, height)
}

func textAction(c *ui.Context, label string) ui.Element {
	return kit.TextAction(c, label)
}

// statusPill labels a state rather than an action, so it does not sit in a row of
// clickable links looking like one more thing to press.
func statusPill(c *ui.Context, label string) {
	statusPillIn(c, label, deskPalette(c.Theme()).Accent)
}

// statusPillIn is the same pill in a chosen color: an event still in motion reads as
// accent while a settled one reads as done, which is how iOS tints them.
func statusPillIn(c *ui.Context, label string, color ui.Color) {
	kit.StatusPill(c, label, color)
}

// emptyState draws the shared quiet empty state: a recessed circular icon well,
// a concise title, an optional hint and an optional primary action.
func emptyState(c *ui.Context, glyph *ui.SVG, title, hint, actionLabel string, onAction func()) {
	kit.EmptyState(c, glyph, title, hint, actionLabel, onAction)
}

// skeletonBar is one recessed pill strip for loading placeholders.
func skeletonBar(c *ui.Context) ui.Element {
	return kit.SkeletonBar(c)
}

// errorCallout is the shared soft danger-bordered surface for an inline error
// with optional detail and retry action.
func errorCallout(c *ui.Context, message, detail, retryLabel string, onRetry func()) {
	kit.ErrorCallout(c, message, detail, retryLabel, onRetry)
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

// checkBox is the app's shared custom-drawn check box.
func checkBox(c *ui.Context, value *bool, label string) ui.Element {
	return kit.Checkbox(c, value, label)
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
