package app

import "github.com/egoist/mygo/ui"

// workbenchBarRow is the single 44 DIP row shared by every workbench header:
// Space6 horizontal inset, Space3 gap and center alignment.
func workbenchBarRow(c *ui.Context, body func()) {
	ui.Row(c).FillWidth().Height(ControlHeightRow).Padding(0, Space6).
		AlignItems(ui.Center).Gap(Space3).Children(body)
}

// workbenchTopBar frames one workbench bar above the shared hairline. The
// children are scoped to the bar row, so callers cannot attach them to the
// surrounding column by accident.
func workbenchTopBar(c *ui.Context, body func()) {
	ui.Column(c).FillWidth().Children(func() {
		workbenchBarRow(c, body)
		divider(c)
	})
}

// pageWorkbenchHeader draws the shared compact header used by the shelf, world
// and universe pages: a 44 DIP bar with a title, inline meta and trailing
// capsule actions on one hairline, starting at the same Space6 edge as Writer.
func (a *App) pageWorkbenchHeader(c *ui.Context, title, meta string, actions func()) {
	workbenchTopBar(c, func() {
		a.workbenchHeading(c, title, meta)
		if actions != nil {
			workbenchActions(c, actions)
		}
	})
}

// workbenchHeading is the one title/meta cluster shared by every workbench
// header: 16 pt semibold title with a 12 pt quiet meta line, aligned on one
// baseline and left edge.
func (a *App) workbenchHeading(c *ui.Context, title, meta string) {
	p := deskPalette(c.Theme())
	ui.Row(c).Grow(1).MinWidth(0).Gap(Space3).AlignItems(ui.Baseline).Children(func() {
		ui.Text(c, title).Font(a.uiFontFamily()).FontSize(TypeHeadingSize).FontWeight(600).
			MaxLines(1).Shrink(0)
		if meta != "" {
			ui.Text(c, meta).FontSize(TypeCaptionSize).TextColor(p.InkTertiary).
				MaxLines(1).FontFeatures("tnum")
		}
	})
}

// workbenchActions is the trailing capsule/icon action cluster shared by every
// workbench header.
func workbenchActions(c *ui.Context, body func()) {
	ui.Row(c).Gap(Space2).AlignItems(ui.Center).Children(body)
}
