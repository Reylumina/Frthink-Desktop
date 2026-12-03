package app

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// chatRailWidth is the visual gutter the anchor rail owns at the right edge
// of the transcript. The transcript mirrors it on the left so the measure
// stays on the pane's center line.
const chatRailWidth float32 = 14

// chatRailHitWidth is the clickable width of one anchor node. A dot is 3 to
// 6 DIP across, but desktop hit areas are at least 32 DIP, so the cell takes
// the full gutter and the dot stays aligned to the edge.
const chatRailHitWidth float32 = 32

// chatRailNodeHeight gives each node a 32 DIP tall target while the band fits.
const chatRailNodeHeight float32 = 32

// chatRailMinBand keeps two nodes from sitting on top of each other at the
// middle of a tall pane.
const chatRailMinBand float32 = 220

// chatRailMaxBand keeps a long conversation's rail inside a short pane.
const chatRailMaxBand float32 = 420

// chatRailState is the rail's interaction state. It sits beside the code that
// draws and drives the rail instead of adding six fields to App.
type chatRailState struct {
	// scrub is the row the pointer last dragged to, stored as row+1 so the
	// zero value means no drag is in flight.
	scrub int
	// glide is the click jump's phase: 0 idle, 1 gliding toward the estimate,
	// 2 aligning the exact row, 3 alignment asked. target names the row and
	// glideTo the estimate the glide should reach.
	glide   int
	target  int
	glideTo float32
	// stillY and stillAt detect when the reveal glide has settled, so the
	// padding correction waits for it instead of fighting it.
	stillY  float32
	stillAt time.Time
}

// chatTurn is one author instruction on the rail: the row it opens and the
// preview its node shows.
type chatTurn struct {
	row     int
	preview string
}

// chatTurnCount counts author turns without allocating preview strings.
func chatTurnCount(s *Session) int {
	n := 0
	for i := range s.Payload.Messages {
		if s.Payload.Messages[i].Role == models.RoleUser {
			n++
		}
	}
	return n
}

// chatTurns lists the author's turns in order.
func chatTurns(s *Session) []chatTurn {
	turns := make([]chatTurn, 0, len(s.Payload.Messages)/2+1)
	for i := range s.Payload.Messages {
		message := &s.Payload.Messages[i]
		if message.Role != models.RoleUser {
			continue
		}
		preview := strings.Join(strings.Fields(message.Content()), " ")
		if runes := []rune(preview); len(runes) > 20 {
			preview = string(runes[:20]) + "…"
		}
		turns = append(turns, chatTurn{row: i, preview: preview})
	}
	return turns
}

// chatRailBand sizes the node column for n turns in a pane of the given
// height. A short session gets a comfortable band, a longer one gives every
// node 32 DIP until the band reaches the cap, and a short window caps it at
// 60 percent of the pane.
func chatRailBand(n int, height float32) float32 {
	band := float32(n) * chatRailNodeHeight
	if band < chatRailMinBand {
		band = chatRailMinBand
	}
	if band > chatRailMaxBand {
		band = chatRailMaxBand
	}
	if limit := height * 0.6; limit >= chatRailMinBand && band > limit {
		band = limit
	}
	return band
}

// chatRailActive reports the node whose turn the viewport is reading. Visible
// names the first message the list showed in the last frame, so the last turn
// at or before it owns the accent.
func chatRailActive(s *Session, turns []chatTurn) int {
	first, _ := s.ChatList.Visible()
	active := 0
	for i, turn := range turns {
		if turn.row <= first {
			active = i
		}
	}
	return active
}

// chatRailEstimateY maps an author turn to an approximate DIP offset. MyGo
// measures list rows as it builds them, so the exact offset exists only once
// the rows are on screen; the estimate just has to put the glide in the right
// neighborhood before the exact alignment asks reveal() for the row's top.
// A message weighs a fixed bubble plus one line per 36 CJK characters, which
// stays stable while a reply grows as it streams.
func chatRailEstimateY(s *Session, row int, maxY, viewH float32) float32 {
	if maxY <= 0 || len(s.Payload.Messages) == 0 {
		return 0
	}
	total, before := 0.0, 0.0
	for i := range s.Payload.Messages {
		w := 12.0 + float64(len([]rune(s.Payload.Messages[i].Content())))/36.0
		if i < row {
			before += w
		}
		total += w
	}
	if total <= 0 {
		return 0
	}
	y := before / total * float64(maxY+viewH)
	return float32(math.Max(0, math.Min(float64(y), float64(maxY))))
}

// chatRailJumpTo starts a click jump. ListState.ScrollTo has no animation, so
// the transcript glides through its tracked ScrollState and then aligns the
// exact row; ui.Smooth is bypassed at once when the desktop asks for less
// motion. Scrubbing keeps its instant ScrollTo because a held drag must track
// the pointer without lag.
func (a *App) chatRailJumpTo(c *ui.Context, s *Session, row int) {
	_, height := c.Size()
	to := chatRailEstimateY(s, row, s.ChatScroll.MaxY, height)
	a.rail.target = row
	a.rail.glideTo = to
	a.rail.glide = 1
	s.ChatScroll.ScrollTo(0, to, motionScroll)
	a.Invalidate()
}

// chatRailAdvance moves a click jump from its glide to the exact alignment. A
// user scroll ends the glide away from the estimate; canceling then keeps the
// reader where they put the page instead of pulling it back.
func (a *App) chatRailAdvance(c *ui.Context, s *Session) {
	switch a.rail.glide {
	case 1:
		if s.ChatScroll.Scrolling() {
			return
		}
		if math.Abs(float64(s.ChatScroll.Y-a.rail.glideTo)) > 32 {
			a.rail.glide = 0
			return
		}
		a.rail.glide = 2
	case 3:
		// reveal() drives a wheel glide, which ScrollState.Scrolling does not
		// report. Once the offset holds still for two frames, give the row
		// back the list's Space3 top padding: ScrollStart lines it up with
		// the container edge and would otherwise clip its first line under
		// the scroll fade.
		now := c.Now()
		if math.Abs(float64(s.ChatScroll.Y-a.rail.stillY)) >= 0.5 {
			a.rail.stillY = s.ChatScroll.Y
			a.rail.stillAt = now
			return
		}
		if now.Sub(a.rail.stillAt) < railSettle {
			return
		}
		s.ChatScroll.ScrollTo(0, s.ChatScroll.Y-chatTranscriptTopInset, motionScroll)
		a.rail.glide = 0
	}
}

// chatRail is the prompt anchor rail: one faint node per author instruction,
// packed into a short band at the pane's middle. The turn being read takes the
// accent, a hovered node grows and names its instruction, and a click or a
// held drag scrolls the transcript to that turn.
func (a *App) chatRail(c *ui.Context, s *Session, p palette) {
	turns := chatTurns(s)
	if len(turns) < 2 {
		a.rail.scrub = 0
		a.rail.glide = 0
		return
	}
	active := chatRailActive(s, turns)
	_, height := c.Size()
	band := chatRailBand(len(turns), height)
	node := band / float32(len(turns))

	rail := ui.Column(c).Width(chatRailHitWidth).FillHeight().Justify(ui.Center)
	dragging := false
	rail.Children(func() {
		ui.Column(c).Width(chatRailHitWidth).Height(band).Children(func() {
			ui.Box(c).Absolute().Top(Space1).Bottom(Space1).Right(Space1 + 2).
				Width(1).Background(p.Rule)
			for i := range turns {
				if a.chatRailNode(c, s, p, turns, i, active, node) {
					dragging = true
				}
			}
		})
	})
	if !dragging {
		a.rail.scrub = 0
	}
}

// chatRailNode draws one anchor and owns its interaction. It reports whether
// the pointer is dragging this node, so the rail can clear the scrub state
// once the press ends. MyGo delivers a held pointer's moves to the element the
// press started on, wherever the pointer goes, which is what makes scrubbing
// across sibling nodes possible.
func (a *App) chatRailNode(c *ui.Context, s *Session, p palette, turns []chatTurn,
	i, active int, node float32,
) bool {
	turn := turns[i]
	cell := clickableBase(c).Label(turn.preview).FillWidth().Grow(1).
		MinWidth(chatRailHitWidth).Justify(ui.Center).AlignItems(ui.End).
		Padding(0, Space1).
		Background(ui.Transparent).Border(0, ui.Transparent)

	radius := float32(1.5)
	color := p.InkTertiary.Alpha(0.4)
	if i == active {
		radius, color = 2.5, p.Accent
	}
	if cell.Hovered() {
		radius, color = 3, p.Ink
	}
	cell.Children(func() {
		ui.Box(c).Size(2*radius, 2*radius).Radius(radius).
			Background(color).Transition(motionHover)
	})

	// The theme's 300 ms delay applies to the first preview; MyGo then shows
	// the next tip at once while the pointer moves along the rail.
	cell.Tooltip(turn.preview)

	dragging := false
	if _, _, held := cell.Dragged(); held {
		dragging = true
		_, y, _ := cell.PointerPosition()
		index := int((float32(i)*node + y) / node)
		if index < 0 {
			index = 0
		}
		if index >= len(turns) {
			index = len(turns) - 1
		}
		a.chatRailScrubTo(s, turns[index].row)
	}
	if cell.Clicked() {
		row := turn.row
		// A drag may have carried the pointer off this node. The last row the
		// scrub reached is where the author was looking when they let go.
		if a.rail.scrub != 0 {
			row = a.rail.scrub - 1
		}
		a.chatRailJumpTo(c, s, row)
	}
	return dragging
}

// chatRailScrubTo scrolls once per node while the pointer is held. The row is
// stored as row+1 so the zero value means no scrub is in flight.
func (a *App) chatRailScrubTo(s *Session, row int) {
	if a.rail.scrub == row+1 {
		return
	}
	a.rail.scrub = row + 1
	s.ChatList.ScrollTo(row, ui.Start)
}
