package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// workbenchBarRow is the single 44 DIP row shared by every workbench header:
	// Space6 horizontal inset, Space3 gap and center alignment.
)

func workbenchBarRow(body func()) {
	ui.Row().Style(
		style.Width(style.Fill),
		style.Height(ControlHeightRow),
		style.Padding(0, Space6),
		style.Align(style.Center),
		style.Gap(Space3),
	).Children(body)
}

// workbenchTopBar frames one workbench bar above the shared hairline. The
// children are scoped to the bar row, so callers cannot attach them to the
// surrounding column by accident.
func workbenchTopBar(body func()) {
	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		workbenchBarRow(body)
		divider()
	})
}

// pageWorkbenchHeader draws the shared compact header used by the shelf, world
// and universe pages: a 44 DIP bar with a title, inline meta and trailing
// capsule actions on one hairline, starting at the same Space6 edge as Writer.
func (a *App) pageWorkbenchHeader(title, meta string, actions func()) {
	workbenchTopBar(func() {
		a.workbenchHeading(title, meta)
		if actions != nil {
			workbenchActions(actions)
		}
	})
}

// workbenchHeading is the one title/meta cluster shared by every workbench
// header: 16 pt semibold title with a 12 pt quiet meta line, aligned on one
// baseline and left edge.
func (a *App) workbenchHeading(title, meta string) {
	c := ui.Current()
	ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(Space3), style.Align(style.Baseline)).Children(func() {
		a.workbenchTitle(title)
		if meta != "" {
			workbenchMeta(c, meta)
		}
	})
}

// workbenchHeadingDynamic is workbenchHeading for a meta line that follows
// application signals, so only the meta text is remade as they change.
func (a *App) workbenchHeadingDynamic(title string, meta func() string) {
	c := ui.Current()
	ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(Space3), style.Align(style.Baseline)).Children(func() {
		a.workbenchTitle(title)
		ui.Dynamic(func() {
			if text := meta(); text != "" {
				workbenchMeta(c, text)
			}
		})
	})
}

func (a *App) workbenchTitle(title string) {
	ui.Text(title).Style(
		style.Font(a.uiFontFamily()),
		style.FontSize(TypeHeadingSize),
		style.FontWeight(600),
		style.MaxLines(1),
		style.NoShrink(true),
	)
}

func workbenchMeta(c *ui.Context, meta string) {
	ui.Text(meta).Style(
		style.FontSize(TypeCaptionSize),
		style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
		style.MaxLines(1),
		style.FontFeatures("tnum"),
	)
}

// workbenchActions is the trailing capsule/icon action cluster shared by every
// workbench header.
func workbenchActions(body func()) {
	ui.Row().Style(style.Gap(Space2), style.Align(style.Center)).Children(body)
}
