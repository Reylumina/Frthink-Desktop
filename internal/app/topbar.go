package app

import (
	"frthink/internal/kit"
)

// workbenchHeading is the one title/meta cluster shared by every workbench
// header: 16 pt semibold title with a 12 pt quiet meta line, aligned on one
// baseline and left edge.
func (c *writerController) workbenchHeading(title, meta string) {
	kit.WorkbenchHeading(c.app.uiFontSignal(), title, meta)
}

// workbenchHeadingDynamic is workbenchHeading for a meta line that follows
// application signals, so only the meta text is remade as they change.
func (c *writerController) workbenchHeadingDynamic(title string, meta func() string) {
	kit.WorkbenchHeadingDynamic(c.app.uiFontSignal(), title, meta)
}
