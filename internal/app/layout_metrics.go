package app

import "github.com/egoist/mygo/ui"

func (a *App) indexWidth() float32 {
	if isNarrow() {
		return 160
	}
	return 270
}

// detailWidth is the room the detail pane gets beside the index. It is measured
// from the content band the world page draws in, not from the window: the band is
// capped, so a wider window must not widen the fields past it.
func (a *App) detailWidth() float32 {
	value := a.contentWidth() - a.indexWidth() - Space5
	if value < 220 {
		value = 220
	}
	if value > 820 {
		value = 820
	}
	return value
}

func (a *App) contentWidth() float32 {
	value := a.pageWidth() - 48
	if value > 1120 {
		value = 1120
	}
	if value < 240 {
		value = 240
	}
	return value
}

// pageWidth is the room a routed page gets beside the rail. The rail has one
// fixed width; with it hidden the page owns the whole window.
func (a *App) pageWidth() float32 {
	c := ui.Current()
	width := c.Size().Peek().Width
	if isNarrow() {
		return width - SidebarWidthNarrow
	}
	if a.railHidden.Peek() {
		return width
	}
	return width - SidebarWidthWide
}
