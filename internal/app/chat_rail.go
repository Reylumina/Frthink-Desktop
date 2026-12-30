package app

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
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

// chatRailState is the rail's drag and click-jump state, kept beside the rail code.
type chatRailState struct {
	// scrub is the row the pointer last dragged to, stored as row+1 so the
	// zero value means no drag is in flight.
	scrub int
	// glide is the click jump's phase: 0 idle, 1 gliding toward the estimate,
	// 2 aligning the exact row, 3 settling on it. target names the row and
	// glideTo the estimate the glide should reach.
	glide        int
	target       int
	glideTo      float32
	glideFrom    float32
	awaitRebuild bool
	// loop advances the jump frame by frame while it runs; MyGo does not
	// re-run the view on its own while a scroll animates.
	loop *ui.FrameLoop
	// stillY and stillAt detect when the exact alignment has settled, so the
	// rail keeps its destination lock until the row stops moving.
	stillY  float32
	stillAt time.Time
}

// chatTurn is one author instruction on the rail: the row it opens and the
// preview its node shows.
type chatTurn struct {
	row     int
	preview string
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
var railAnchorMotion = style.Of(ui.Animate(&ui.Transition{
	Animation: springSheet,
	Match:     chatRailActiveMatch{},
	Colors:    true,
	Position:  true,
	Size:      true,
}))

// chatRailActive reports the node whose turn the viewport is reading. While an
// anchor jump is in flight, it locks onto the destination turn so the active
// capsule glides straight to the target instead of flickering across midway turns.
func (a *App) chatRailActive(s *Session, turns []chatTurn) int {
	if a.rail.glide > 0 {
		if index := slices.IndexFunc(turns, func(turn chatTurn) bool {
			return turn.row == a.rail.target
		}); index >= 0 {
			return index
		}
	}
	if s.ChatList == nil {
		return 0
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
func (a *App) chatRailJumpTo(s *Session, row int) {
	c := ui.Current()
	if s.ChatList == nil {
		return
	}
	first, last := s.ChatList.Visible()
	a.rail.target = row
	a.rail.awaitRebuild = true
	a.startRailLoop(s)
	if last >= first && row >= first && row <= last {
		a.rail.glide = 2
		bumpRevSignal(a, &a.writerRailRev)
		return
	}
	height := c.Size().Get().Height
	to := a.chatRailEstimateY(s, row, s.ChatScroll.MaxY(), height)
	a.rail.glideTo = to
	a.rail.glideFrom = s.ChatScroll.Y()
	a.rail.glide = 1
	s.ChatScroll.ScrollTo(0, to, motionScroll)
	bumpRevSignal(a, &a.writerRailRev)
}

// startRailLoop runs chatRailAdvance on each frame while a click jump is in
// flight. The loop keeps the window asking for frames, so the jump advances
// even when no other state is changing.
func (a *App) startRailLoop(s *Session) {
	if a.rail.loop != nil {
		a.rail.loop.Start()
		return
	}
	a.rail.loop = ui.OnFrame(func(ui.Frame) bool {
		if a.session != s || s.ChatList == nil || a.rail.glide == 0 {
			return false
		}
		if a.rail.awaitRebuild {
			a.rail.awaitRebuild = false
			return true
		}
		if a.chatRailAdvance(s) {
			bumpRevSignal(a, &a.writerRailRev)
		}
		return a.rail.glide != 0
	})
}

// chatRailAdvance moves a click jump from its glide to the exact alignment. A
// user scroll ends the glide away from the estimate; canceling then keeps the
// reader where they put the page instead of pulling it back. Once the target
// row enters the visible window, it hands off immediately so the running spring
// retargets straight to the row without overshooting into the next turn.
func (a *App) chatRailAdvance(s *Session) bool {
	c := ui.Current()
	if s.ChatList == nil {
		return false
	}
	switch a.rail.glide {
	case 1:
		first, last := s.ChatList.Visible()
		if last >= first && a.rail.target >= first && a.rail.target <= last {
			a.rail.glide = 2
			return false
		}
		if s.ChatScroll.Scrolling() {
			return false
		}
		y := s.ChatScroll.Y()
		if math.Abs(float64(y-a.rail.glideTo)) <= 48 {
			a.rail.glide = 2
			return false
		}
		if y != a.rail.glideFrom {
			// The offset moved away from the estimate: the user took over.
			a.rail.glide = 0
			return true
		}
	case 2:
		// MyGo's List.ScrollTo glides from where the estimate left off and
		// lands the exact row at the content start, measurements included.
		s.ChatList.ScrollTo(a.rail.target, style.Start, motionScroll)
		a.rail.stillY = s.ChatScroll.Y()
		a.rail.stillAt = c.Now()
		a.rail.glide = 3
		return false
	case 3:
		now := c.Now()
		if s.ChatScroll.Scrolling() || math.Abs(float64(s.ChatScroll.Y()-a.rail.stillY)) >= 0.5 {
			a.rail.stillY = s.ChatScroll.Y()
			a.rail.stillAt = now
			return false
		}
		if now.Sub(a.rail.stillAt) < railSettle {
			return false
		}
		a.rail.glide = 0
		return false
	}
	return false
}

// chatRail is the prompt anchor rail: one faint node per author instruction,
// packed into a short band at the pane's middle. The turn being read takes the
// accent, a hovered node grows and names its instruction, and a click or a
// held drag scrolls the transcript to that turn.
func (a *App) chatRail(s *Session) {
	c := ui.Current()
	turns := chatTurns(s)
	if len(turns) < 2 {
		a.rail.scrub = 0
		a.rail.glide = 0
		return
	}
	active := a.chatRailActive(s, turns)
	activeRow := turns[active].row
	type railItem struct {
		chatTurn
		active bool
	}
	items := make([]railItem, len(turns))
	for i, turn := range turns {
		items[i] = railItem{chatTurn: turn, active: turn.row == activeRow}
	}

	rail := ui.Column().Style(
		style.Position(style.Absolute),
		style.Top(0),
		style.Bottom(0),
		style.Right(Space1),
		style.Width(chatRailHitWidth),
		style.Justify(style.Center),
	)
	rail.Children(func() {
		ui.Column().Style(
			style.Width(chatRailHitWidth),
			sizeStyle(c, func(size ui.Size) style.Attr {
				return style.Height(chatRailBand(len(turns), size.Height))
			}),
		).Children(func() {
			ui.For(items, func(item railItem) int { return item.row }, func(item railItem) {
				a.chatRailNode(s, item.chatTurn, item.active)
			})
		})
	})
}

// chatRailNode draws one anchor and owns its interaction. It reports whether
// the pointer is dragging this node, so the rail can clear the scrub state
// once the press ends. MyGo delivers a held pointer's moves to the element the
// press started on, wherever the pointer goes, which is what makes scrubbing
// across sibling nodes possible.
func (a *App) chatRailNode(s *Session, turn chatTurn, active bool) {
	c := ui.Current()
	cell := clickableBase().Key("rail-node:"+strconv.Itoa(turn.row)).Label(turn.preview).Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinWidth(chatRailHitWidth),
		style.Justify(style.Center),
		style.Align(style.End),
		style.Padding(0, Space1),
		style.Background(style.Transparent),
		style.BorderWidth(0),
		style.BorderColor(style.Transparent),
	)

	isActive := active
	cell.Children(func() {
		if isActive {
			ui.Box().Key("rail-active-pill").Style(
				style.Width(4),
				style.Height(16),
				style.Radius(2),
				railAnchorMotion,
				deskStyle(c, func(p palette) style.Attr {
					return style.Of(
						style.Background(p.Accent),
						style.GroupHover(style.Background(p.AccentHover)),
						style.GroupPressed(style.Scale(0.88)),
					)
				}),
			)
			return
		}
		ui.Box().Style(
			style.Width(4),
			style.Height(4),
			style.Radius(2),
			motionPress,
			deskStyle(c, func(p palette) style.Attr {
				return style.Of(
					style.Background(p.InkTertiary.Alpha(0.38)),
					style.GroupHover(style.Background(p.Ink), style.Scale(1.45)),
					style.GroupPressed(style.Scale(0.85)),
				)
			}),
		)
	})

	// The theme's 300 ms delay applies to the first preview; MyGo then shows
	// the next tip at once while the pointer moves along the rail.
	cell.Tooltip(turn.preview)

	cell.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerMove:
			if ev.Button != 0 {
				return
			}
			turns := chatTurns(s)
			i := slices.IndexFunc(turns, func(candidate chatTurn) bool {
				return candidate.row == turn.row
			})
			if i < 0 || len(turns) == 0 {
				return
			}
			node := chatRailBand(len(turns), c.Size().Peek().Height) / float32(len(turns))
			index := max(int((float32(i)*node+ev.Y)/node), 0)
			if index >= len(turns) {
				index = len(turns) - 1
			}
			a.chatRailScrubTo(s, turns[index].row)
		case ui.PointerRelease, ui.PointerCancel:
			if a.rail.scrub != 0 && ev.Kind == ui.PointerCancel {
				a.rail.scrub = 0
			}
		}
	})
	cell.OnClick(func() {
		row := turn.row
		// A drag may have carried the pointer off this node. The last row the
		// scrub reached is where the author was looking when they let go.
		if a.rail.scrub != 0 {
			row = a.rail.scrub - 1
		}
		a.chatRailJumpTo(s, row)
		a.rail.scrub = 0
	})
}

// chatRailScrubTo scrolls once per node while the pointer is held. The row is
// stored as row+1 so the zero value means no scrub is in flight.
func (a *App) chatRailScrubTo(s *Session, row int) {
	if a.rail.scrub == row+1 {
		return
	}
	a.rail.scrub = row + 1
	s.ChatList.ScrollTo(row, style.Start)
}
