package app

import (
	"frthink/internal/kit"
)

// workbenchBarRow is the single 44 DIP row shared by every workbench header:
// Space6 horizontal inset, Space3 gap and center alignment.
func workbenchBarRow(body func()) {
	kit.WorkbenchBarRow(body)
}

// workbenchTopBar frames one workbench bar above the shared hairline. The
// children are scoped to the bar row, so callers cannot attach them to the
// surrounding column by accident.
func workbenchTopBar(body func()) {
	kit.WorkbenchTopBar(body)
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
	kit.WorkbenchHeading(a.uiFontFamily(), title, meta)
}

// workbenchHeadingDynamic is workbenchHeading for a meta line that follows
// application signals, so only the meta text is remade as they change.
func (a *App) workbenchHeadingDynamic(title string, meta func() string) {
	kit.WorkbenchHeadingDynamic(a.uiFontFamily(), title, meta)
}

// workbenchActions is the trailing capsule/icon action cluster shared by every
// workbench header.
func workbenchActions(body func()) {
	kit.WorkbenchActions(body)
}
