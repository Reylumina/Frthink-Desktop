package app

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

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

// chatTurnPreview collapses whitespace and keeps at most 20 runes without
// splitting or converting the whole message into a rune slice.
func chatTurnPreview(text string) string {
	var b strings.Builder
	b.Grow(64)
	runes := 0
	inSpace := true
	truncated := false
	for _, r := range text {
		if unicode.IsSpace(r) {
			if !inSpace && b.Len() > 0 {
				if runes >= 20 {
					truncated = true
					break
				}
				b.WriteByte(' ')
				runes++
				inSpace = true
			}
			continue
		}
		if runes >= 20 {
			truncated = true
			break
		}
		b.WriteRune(r)
		runes++
		inSpace = false
	}
	out := strings.TrimRight(b.String(), " ")
	if truncated {
		return out + "…"
	}
	return out
}

// chatTurns lists the author's turns in order, cached on the session across
// frames when the message slice shape has not changed.
func chatTurns(s *Session) []chatTurn {
	msgs := s.Payload.Messages
	n := len(msgs)
	var firstID, lastID string
	if n > 0 {
		firstID = msgs[0].ID
		lastID = msgs[n-1].ID
	}
	if s.chatTurnsCache != nil && s.chatTurnsMsgCount == n && s.chatTurnsFirstID == firstID && s.chatTurnsLastID == lastID {
		return s.chatTurnsCache
	}
	turns := make([]chatTurn, 0, n/2+1)
	for i := range msgs {
		message := &msgs[i]
		if message.Role != models.RoleUser {
			continue
		}
		turns = append(turns, chatTurn{row: i, preview: chatTurnPreview(message.Content())})
	}
	s.chatTurnsCache = turns
	s.chatTurnsMsgCount = n
	s.chatTurnsFirstID = firstID
	s.chatTurnsLastID = lastID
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

// chatRailActiveMatch is the matched-geometry identity that lets the active
// accent capsule glide smoothly along the rail between turns.
type chatRailActiveMatch struct{}

// railAnchorMotion glides the capsule between turns: Position and Size take
// part because it is matched geometry, travelling and resizing to the row it
// marks.
var railAnchorMotion = ui.ElementTransition{
	Animation: &springSheet,
	Match:     chatRailActiveMatch{},
	Colors:    true,
	Position:  true,
	Size:      true,
}

// chatRailActive reports the node whose turn the viewport is reading. While an
// anchor jump is in flight, it locks onto the destination turn so the active
// capsule glides straight to the target instead of flickering across midway turns.
func (a *App) chatRailActive(s *Session, turns []chatTurn) int {
	if a.rail.glide > 0 {
		for i, turn := range turns {
			if turn.row == a.rail.target {
				return i
			}
		}
	}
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
// the rows are on screen; the estimate accounts for collapsed assistant replies
// (fixed compact height) vs expanded prose so the glide lands in the right
// neighborhood before the exact alignment asks reveal() for the row's top.
func (a *App) chatRailEstimateY(s *Session, row int, maxY, viewH float32) float32 {
	if maxY <= 0 || len(s.Payload.Messages) == 0 {
		return 0
	}
	total, before := 0.0, 0.0
	for i := range s.Payload.Messages {
		msg := &s.Payload.Messages[i]
		runes := float64(utf8.RuneCountInString(msg.Content()))
		var h float64
		switch {
		case msg.Role == models.RoleUser:
			h = 64.0 + math.Ceil(runes/28.0)*22.0
		case !a.chatReplyOpen[msg.ID] && (!s.Streaming || s.StreamingMessageID != msg.ID):
			// Collapsed assistant cards have a compact, bounded height.
			h = 108.0
		default:
			h = 96.0 + math.Ceil(runes/32.0)*26.0
		}
		if i < row {
			before += h
		}
		total += h
	}
	if total <= 0 {
		return 0
	}
	y := before / total * float64(maxY+viewH)
	if y > float64(chatTranscriptTopInset) {
		y -= float64(chatTranscriptTopInset)
	}
	return float32(math.Max(0, math.Min(y, float64(maxY))))
}

// chatRailJumpTo starts a click jump. If the target turn is already mounted in
// the virtualized list, it aligns directly without an estimate glide; otherwise
// it glides toward the estimate and hands off to exact alignment the instant
// the target enters the viewport, preventing overshoot and bounce-back.
func (a *App) chatRailJumpTo(c *ui.Context, s *Session, row int) {
	first, last := s.ChatList.Visible()
	if last >= first && row >= first && row <= last {
		a.rail.target = row
		a.rail.glide = 2
		a.Invalidate()
		return
	}
	_, height := c.Size()
	to := a.chatRailEstimateY(s, row, s.ChatScroll.MaxY, height)
	a.rail.target = row
	a.rail.glideTo = to
	a.rail.glide = 1
	s.ChatScroll.ScrollTo(0, to, motionScroll)
	a.Invalidate()
}

// chatRailAdvance moves a click jump from its glide to the exact alignment. A
// user scroll ends the glide away from the estimate; canceling then keeps the
// reader where they put the page instead of pulling it back. Once the target
// row enters the visible window, it hands off immediately so the running spring
// retargets straight to the row without overshooting into the next turn.
func (a *App) chatRailAdvance(c *ui.Context, s *Session) {
	switch a.rail.glide {
	case 1:
		first, last := s.ChatList.Visible()
		if last >= first && a.rail.target >= first && a.rail.target <= last {
			a.rail.glide = 2
			return
		}
		if s.ChatScroll.Scrolling() {
			return
		}
		if math.Abs(float64(s.ChatScroll.Y-a.rail.glideTo)) > 48 {
			a.rail.glide = 0
			return
		}
		a.rail.glide = 2
	case 2:
		first, last := s.ChatList.Visible()
		if last >= first && (a.rail.target < first || a.rail.target > last) {
			s.ChatList.ScrollTo(a.rail.target, ui.Start)
			a.Invalidate()
		}
	case 3:
		// reveal() drives a wheel glide, which ScrollState.Scrolling does not
		// report. Once the offset holds still for two frames, give the row
		// back the list's top padding: ScrollStart lines it up with the
		// container edge and would otherwise clip its first line.
		now := c.Now()
		if math.Abs(float64(s.ChatScroll.Y-a.rail.stillY)) >= 0.5 {
			a.rail.stillY = s.ChatScroll.Y
			a.rail.stillAt = now
			a.Invalidate()
			return
		}
		if now.Sub(a.rail.stillAt) < railSettle {
			a.Invalidate()
			return
		}
		if s.ChatScroll.Y > chatTranscriptTopInset {
			s.ChatScroll.ScrollTo(0, s.ChatScroll.Y-chatTranscriptTopInset, motionScroll)
		}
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
	active := a.chatRailActive(s, turns)
	_, height := c.Size()
	band := chatRailBand(len(turns), height)
	node := band / float32(len(turns))

	rail := ui.Column(c).Absolute().Top(0).Bottom(0).Right(Space1).
		Width(chatRailHitWidth).Justify(ui.Center)
	dragging := false
	rail.Children(func() {
		ui.Column(c).Width(chatRailHitWidth).Height(band).Children(func() {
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
	cell := clickableBase(c).Key("rail-node:"+strconv.Itoa(turn.row)).
		Label(turn.preview).FillWidth().Grow(1).
		MinWidth(chatRailHitWidth).Justify(ui.Center).AlignItems(ui.End).
		Padding(0, Space1).
		Background(ui.Transparent).Border(0, ui.Transparent)

	isActive := i == active
	hovered := cell.Hovered()
	pressed := cell.Pressed()
	cell.Children(func() {
		if isActive {
			color := p.Accent
			if hovered {
				color = p.AccentHover
			}
			pill := ui.Box(c).Key("rail-active-pill").Size(4, 16).Radius(2).
				Background(color).Transition(railAnchorMotion)
			if pressed {
				pill.Scale(0.88, 0.88)
			}
			return
		}
		color := p.InkTertiary.Alpha(0.38)
		if hovered {
			color = p.Ink
		}
		dot := ui.Box(c).Size(4, 4).Radius(2).
			Background(color).Transition(motionPress)
		if pressed {
			dot.Scale(0.85, 0.85)
		} else if hovered {
			dot.Scale(1.45, 1.45)
		}
	})

	// The theme's 300 ms delay applies to the first preview; MyGo then shows
	// the next tip at once while the pointer moves along the rail.
	cell.Tooltip(turn.preview)

	dragging := false
	if _, _, held := cell.Dragged(); held {
		dragging = true
		_, y, _ := cell.PointerPosition()
		index := max(int((float32(i)*node+y)/node), 0)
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
