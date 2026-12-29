package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

// The writing conversation's geometry. The manuscript and reader use paper;
// this plane stays flat and derives its measure from the available pane so the
// manuscript divider cannot squeeze prose past its boundary.

// writerPaperInset reserves horizontal room around the text measure. It is a
// typographic margin on the flat plane, not the inset of a raised sheet.
const writerPaperInset = Space6

// writerPaperGutter is the width the anchor rail and its mirrored spacer take.
// The centered plane is exactly as wide as its content plus two margins.
const writerPaperGutter = chatRailWidth + Space1 + chatRailHitWidth + Space1

// chatTranscriptTopInset is the room above the first line in the transcript.
// The anchor jump restores exactly this much after ScrollIntoView lines the
// target row up with the container edge.
const chatTranscriptTopInset = Space6

// writerPaperWidth is the flat plane's width for the current pane. It leaves a
// 16 DIP margin on each side and stops at the width a full 780 DIP measure
// needs, so a maximized window gets a readable column rather than a banner.
func (a *App) writerPaperWidth() float32 {
	width := max(a.writerLayout.chatPaneWidth.Get()-Space4*2, 0)
	if limit := chatMeasure + writerPaperGutter + writerPaperInset*2; width > limit {
		width = limit
	}
	return width
}

// writerPaper is the conversation's flat work plane. Paper language belongs to
// the manuscript and reader; the writing desk needs only a readable measure and
// generous turn spacing, not a second framed object inside the window.
func writerPaper() ui.Element {
	return ui.Column()
}

// writerSheetRule is the hairline that divides a chapter head from its prose
// and the composer from the transcript. It uses the semantic Rule color so
// all six desks keep the same contrast.
func writerSheetRule() {
	c := ui.Current()
	ui.Box().Style(
		style.Width(style.Fill),
		style.Height(1),
		style.Background(deskColor(c, func(p palette) style.Color { return p.Rule })),
	)
}

// writerSendButton is the one solid primary action on the page. MyGo's stock
// primary button is only filled while the window is emphasized, so the accent
// is set explicitly; a background window otherwise shows an outlined button.
func writerSendButton(label string, height float32) ui.Element {
	return kit.PrimaryButtonHeight(label, height)
}
