package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/readerview"
)

func (s *appLifecycleState) indexWidth() float32 {
	if isNarrow() {
		return 160
	}
	return 270
}

// detailWidth is the room the detail pane gets beside the index. It is measured
// from the content band the world page draws in, not from the window: the band is
// capped, so a wider window must not widen the fields past it.
func (s *appLifecycleState) detailWidth() float32 {
	value := s.contentWidth() - s.indexWidth() - Space5
	if value < 220 {
		value = 220
	}
	if value > 820 {
		value = 820
	}
	return value
}

func (s *appLifecycleState) contentWidth() float32 {
	value := s.pageWidth() - 48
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
func (s *appLifecycleState) pageWidth() float32 {
	c := ui.Current()
	width := c.Size().Peek().Width
	if isNarrow() {
		return width - SidebarWidthNarrow
	}
	if s.railHidden.Peek() {
		return width
	}
	return width - SidebarWidthWide
}

// TextWidth returns the reader's current prose measure.
func (r *appRuntime) TextWidth() float32 {
	narrow := isNarrow() || r.pageWidth() < 760
	return readerview.TextWidth(r.pageWidth(), narrow, r.BodyTypography().FontSize)
}
