package app

import (
	"github.com/egoist/mygo/ui"
)

// The writing conversation's geometry. The manuscript and reader use paper;
// this plane stays flat and derives its measure from the available pane so the
// inspector cannot squeeze prose past its boundary.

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

// writerProseLeadBonus opens up the leading of conversation prose above the
// manuscript's band. Reading a finished reply wants more air than editing a
// long draft, and the reader keeps its own 1.4 to 1.6 band.
const (
	writerProseLeadBonus = 0.3
	writerProseLeadMax   = 1.85
)

// writerPaperWidth is the flat plane's width for the current pane. It leaves a
// 16 DIP margin on each side and stops at the width a full 780 DIP measure
// needs, so a maximized window gets a readable column rather than a banner.
func (a *App) writerPaperWidth(c *ui.Context) float32 {
	width := a.writerPaneWidth(c) - Space4*2
	if limit := chatMeasure + writerPaperGutter + writerPaperInset*2; width > limit {
		width = limit
	}
	return width
}

// writerProseLineHeight keeps the reading setting live but adds the extra
// leading a finished paragraph needs. Stored line heights outside the body
// band are normalized by the settings loader, so this never leaves the scale.
func (a *App) writerProseLineHeight() float32 {
	line := float32(a.settings.ReaderLineHeight) + writerProseLeadBonus
	if line < TypeBodyLine {
		line = TypeBodyLine
	}
	if line > writerProseLeadMax {
		line = writerProseLeadMax
	}
	return line
}

// writerPaper is the conversation's flat work plane. Paper language belongs to
// the manuscript and reader; the writing desk needs only a readable measure and
// generous turn spacing, not a second framed object inside the window.
func writerPaper(c *ui.Context) ui.Element {
	return ui.Column(c)
}

// writerSheetRule is the hairline that divides a chapter head from its prose
// and the composer from the transcript. It uses the semantic Rule color so
// all six desks keep the same contrast.
func writerSheetRule(c *ui.Context) {
	ui.Box(c).FillWidth().Height(1).Background(deskPalette(c.Theme()).Rule)
}

// writerSendButton is the one solid primary action on the page. MyGo's stock
// primary button is only filled while the window is emphasized, so the accent
// is set explicitly; a background window otherwise shows an outlined button.
func writerSendButton(c *ui.Context, label string, height float32) ui.Element {
	p := deskPalette(c.Theme())
	button := clickableBase(c).Label(label).Height(height).
		Padding(0, Space5).Radius(RadiusPill).
		Background(p.Accent).Border(0, ui.Transparent).
		InsetShadow(0, 1, 0, 0, p.OnAccent.Alpha(0.22)).
		TextColor(p.OnAccent).Transition(motionPress)
	if button.Hovered() {
		button.Background(p.AccentHover)
	}
	if button.Pressed() {
		button.Background(p.AccentPressed).Scale(0.96, 0.96)
	}
	button.Children(func() {
		ui.Text(c, label).FontSize(TypeUISize).FontWeight(600).TextColor(p.OnAccent)
	})
	return button
}
