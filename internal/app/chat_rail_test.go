package app

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
)

// railMessages is a conversation long enough to draw the anchor rail: four
// turns, two of them written by the author.
func railMessages() []models.ChatMessage {
	return []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "第一章，慢一点。"),
		models.NewChatMessage(models.RoleAssistant, "海风从石缝里穿过。"),
		models.NewChatMessage(models.RoleUser, "再写一章。"),
		models.NewChatMessage(models.RoleAssistant, "雨落下来。"),
	}
}

// An anchor node is a few DIP across but its hit area must be a desktop-sized
// target. The dots stay at the edge of the pane while the cells take 32 DIP.
func TestAnchorRailNodesHaveFullHitAreas(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1440, 900)
	newBook(t, tt)
	tt.Frame()
	a.session.Payload.Messages = railMessages()
	a.Invalidate()
	tt.Frame()

	for _, name := range []string{"第一章，慢一点。", "再写一章。"} {
		nodes := accessWithRoleAndName(tt, ui.RoleButton, name)
		if len(nodes) != 1 {
			t.Fatalf("anchor %q drawn %d times: %q", name, len(nodes), tt.Texts())
		}
		b := nodes[0].Bounds
		if b.W < chatRailHitWidth || b.H < chatRailNodeHeight {
			t.Fatalf("anchor %q target is %.0f by %.0f DIP, want at least %.0f by %.0f",
				name, b.W, b.H, chatRailHitWidth, chatRailNodeHeight)
		}
	}
}

// The band grows one 32 DIP slot per turn and stays inside a short pane.
func TestAnchorRailBandSizing(t *testing.T) {
	if got := chatRailBand(2, 900); got != chatRailMinBand {
		t.Fatalf("two turns take %.0f DIP, want %.0f", got, chatRailMinBand)
	}
	if got := chatRailBand(7, 900); got != 7*chatRailNodeHeight {
		t.Fatalf("seven turns take %.0f DIP, want %.0f", got, 7*chatRailNodeHeight)
	}
	if got := chatRailBand(12, 400); math.Abs(float64(got-240)) > 0.01 {
		t.Fatalf("on a 400 DIP pane twelve turns take %.2f DIP, want 240", got)
	}
	if got := chatRailBand(40, 900); got != chatRailMaxBand {
		t.Fatalf("forty turns take %.0f DIP, want the cap %.0f", got, chatRailMaxBand)
	}
}

// Only authored instructions own a node, and a long instruction is truncated
// for the preview rather than stretching it across the page.
func TestAnchorRailTurnsCarryTruncatedPreviews(t *testing.T) {
	s := &Session{}
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleAssistant, "码字机先答。"),
		models.NewChatMessage(models.RoleUser, strings.Repeat("风", 30)),
		models.NewChatMessage(models.RoleUser, "  第二   条  "),
	}
	turns := chatTurns(s)
	if len(turns) != 2 {
		t.Fatalf("the rail shows %d nodes, want 2", len(turns))
	}
	if turns[0].row != 1 || turns[1].row != 2 {
		t.Fatalf("rows are %d and %d, want 1 and 2", turns[0].row, turns[1].row)
	}
	if runes := []rune(turns[0].preview); len(runes) != 21 {
		t.Fatalf("long preview is %d runes, want 20 plus the ellipsis", len(runes))
	}
	if turns[1].preview != "第二 条" {
		t.Fatalf("whitespace-collapsed preview = %q", turns[1].preview)
	}
}

// The first preview waits for the shared delay, and moving to the next node
// switches the preview at once. Long instructions make the truncated preview
// distinct from the prose already drawn in the transcript.
func TestAnchorRailPreviewWaitsThenSwitchesAtOnce(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1440, 900)
	newBook(t, tt)
	tt.Frame()
	first, second := strings.Repeat("风", 30), strings.Repeat("雨", 30)
	a.session.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, first),
		models.NewChatMessage(models.RoleAssistant, "海风从石缝里穿过。"),
		models.NewChatMessage(models.RoleUser, second),
		models.NewChatMessage(models.RoleAssistant, "雨落下来。"),
	}
	a.Invalidate()
	tt.Frame()
	// Clear any tooltip left warm by the book-switcher click in newBook.
	tt.MoveTo(ui.Point{X: 640, Y: 400})
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	firstTip, secondTip := strings.Repeat("风", 20)+"…", strings.Repeat("雨", 20)+"…"

	// The tester exposes a button's accessible label as text too, so one
	// occurrence is the label and a second one is the visible preview.
	countTip := func(s string) int {
		n := 0
		for _, text := range tt.Texts() {
			if text == s {
				n++
			}
		}
		return n
	}
	baseFirst, baseSecond := countTip(firstTip), countTip(secondTip)

	rest := func(name string) {
		nodes := accessWithRoleAndName(tt, ui.RoleButton, name)
		if len(nodes) != 1 {
			t.Fatalf("anchor %q drawn %d times", name, len(nodes))
		}
		b := nodes[0].Bounds
		tt.MoveTo(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
		tt.Frame()
	}

	rest(firstTip)
	// Each Tester step already ends with a frame, which advances the clock by
	// 16 ms; stay below the 300 ms delay after those frames are counted.
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if got := countTip(firstTip); got > baseFirst {
		t.Fatalf("the preview showed before the pointer rested 300 ms: %d occurrences", got)
	}
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if got := countTip(firstTip); got <= baseFirst {
		t.Fatalf("no preview after 300 ms: %d occurrences in %q", got, tt.Texts())
	}

	rest(secondTip)
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if countTip(secondTip) <= baseSecond || countTip(firstTip) > baseFirst {
		t.Fatalf("the adjacent preview did not switch at once: %q", tt.Texts())
	}
}

// A click glides to the turn and then lands exactly on its top. Twelve turns
// with long replies make the estimated offset differ from the measured one, so
// the second phase has real work to do.
func TestAnchorRailClickGlidesToExactTurn(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1440, 900)
	newBook(t, tt)
	tt.Frame()
	const turns = 12
	prose := strings.Repeat("海风穿过石缝，雨落在泥里，灯把两个人的影子拉得很长。", 24)
	messages := make([]models.ChatMessage, 0, turns*2)
	for i := range turns {
		messages = append(messages,
			models.NewChatMessage(models.RoleUser, fmt.Sprintf("第%d回合，慢一点写。", i+1)),
			models.NewChatMessage(models.RoleAssistant, prose))
	}
	a.session.Payload.Messages = messages
	a.Invalidate()
	tt.Frame()

	const target = 14 // eighth author turn
	preview := "第8回合，慢一点写。"
	nodes := accessWithRoleAndName(tt, ui.RoleButton, preview)
	if len(nodes) != 1 {
		t.Fatalf("anchor %q drawn %d times", preview, len(nodes))
	}
	b := nodes[0].Bounds
	tt.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	tt.Frame()
	if a.rail.glide == 0 {
		t.Fatalf("the click did not start a glide: phase %d", a.rail.glide)
	}
	from := a.session.ChatScroll.Y()

	// A jump would land in one frame; a glide moves over several.
	for range 6 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		if a.session.ChatScroll.Y() == from {
			t.Fatal("the transcript did not start moving on the click frame")
		}
		if a.rail.glide == 0 {
			t.Fatal("the glide was canceled before it settled")
		}
	}
	// Let the glide settle, the exact alignment run, and the padding glide
	// finish. Phase 3 is the alignment; the jump returns to idle after it.
	sawAlignment := false
	for range 70 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		if a.rail.glide == 3 {
			sawAlignment = true
		}
	}
	if !sawAlignment {
		t.Fatalf("the exact alignment was never asked: offset %.1f", a.session.ChatScroll.Y())
	}
	landed := a.session.ChatScroll.Y()
	a.session.ChatList.ScrollTo(target, style.Start)
	tt.Frame()
	if math.Abs(float64(a.session.ChatScroll.Y()-landed)) > 1 {
		t.Fatalf("the jump landed at %.1f, but the row's exact top is %.1f",
			landed, a.session.ChatScroll.Y())
	}
}

// The theme owns the one preview delay. MyGo shows the first tip after it and
// the next one at once while the pointer moves along the rail.
func TestAnchorRailPreviewDelayIsOneSharedToken(t *testing.T) {
	if design.TooltipDelay != 300*time.Millisecond {
		t.Fatalf("tooltip delay = %v, want 300 ms", design.TooltipDelay)
	}
	var theme ui.Theme
	design.ApplyTheme(&theme, design.Light())
	if theme.TooltipDelay != design.TooltipDelay {
		t.Fatalf("the installed theme has delay %v, want %v", theme.TooltipDelay, design.TooltipDelay)
	}
}

// Six type steps cover the product, and none of them puts UI text below the
// 12 DIP caption floor.
func TestTypeScaleStartsAtTwelve(t *testing.T) {
	for name, size := range map[string]float32{
		"title": TypeTitleSize, "subtitle": TypeSubtitleSize, "heading": TypeHeadingSize,
		"body": TypeBodySize, "ui": TypeUISize, "small": TypeSmallSize,
		"caption": TypeCaptionSize, "micro": TypeMicroSize,
	} {
		if size < 12 {
			t.Fatalf("%s is %.0f DIP, below the 12 DIP floor", name, size)
		}
	}
	if TypeMicroSize != TypeCaptionSize {
		t.Fatalf("micro is %.0f and caption %.0f; they should be one step", TypeMicroSize, TypeCaptionSize)
	}
}
