package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A card is a button, and a button lays its children out in a row. The cover therefore
// took almost the whole card and the title beside it was squeezed to a sliver a few
// DIP wide. The fix stacks the cover over the text; this measures that the text really
// has its own row under the cover. The title is printed on the cover now, so only the
// size-and-date line sits below: one caption row plus the card padding, not two rows.
func TestAShelfCardStacksItsTextUnderTheCover(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("测量用书")
	a.router.Replace("/library")
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	var card *ui.AccessInfo
	for _, info := range tt.AccessAll() {
		if info.Name != "测量用书" || info.Role != ui.RoleButton {
			continue
		}
		if width := info.Bounds.W; width >= shelfCardWidth-1 && width <= shelfCardWidth+1 {
			found := info
			card = &found
		}
	}
	if card == nil {
		t.Fatalf("no shelf card was drawn: %v", tt.Texts())
	}
	taller := card.Bounds.H - shelfCoverHeight
	if taller < 32 {
		t.Fatalf("the card is %0.1f DIP tall, so the text has %0.1f DIP under the %0.0f-DIP cover",
			card.Bounds.H, taller, shelfCoverHeight)
	}
}

// One click opens a book from the shelf: the card is a button, so the whole card
// is the target rather than a title or an action row underneath it.
func TestOneClickOpensABookFromTheShelf(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("示例书乙")
	a.router.Replace("/library")
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	info, ok := shelfCardAccess(tt, "示例书乙")
	if !ok {
		t.Fatalf("the card is not on the shelf: %q", tt.Texts())
	}
	rect := info.Bounds
	tt.ClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
	tt.Frame()

	if got := a.router.Path(); !strings.HasPrefix(got, "/write/") {
		t.Fatalf("a click on the card left the app at %q", got)
	}
	if a.session == nil || a.session.Project.Title != "示例书乙" {
		t.Fatalf("the click opened %v", a.session)
	}
}

// shelfCardRects collects the card rectangles on the shelf, one per book, by the
// accessible name the card carries.
func shelfCardRects(t *testing.T, tt *ui.Tester, titles []string) []ui.Rect {
	t.Helper()
	rects := make([]ui.Rect, 0, len(titles))
	for _, title := range titles {
		info, ok := shelfCardAccess(tt, title)
		if !ok {
			t.Fatalf("the card %q is not on the shelf at this width: %q", title, tt.Texts())
		}
		rects = append(rects, info.Bounds)
	}
	return rects
}

// The shelf has to reflow with the window: a card inside the page, no two cards on
// top of each other, and more of them per row as the window grows.
func TestTheShelfReflowsWithTheWindow(t *testing.T) {
	a := newTestApp(t)
	titles := []string{"第一本", "第二本", "第三本", "第四本", "第五本", "第六本"}
	for _, title := range titles {
		a.NewProject(title)
	}
	a.router.Replace("/library")
	tt := ui.NewTester(a.View, 900, 820)

	perRow := func(width int) int {
		tt.Resize(float32(width), 820)
		tt.Frame()
		rects := shelfCardRects(t, tt, titles)
		rows := map[float32]int{}
		for _, rect := range rects {
			if rect.X < SidebarWidthWide {
				t.Fatalf("a card starts at %.1f, left of the page at %d", rect.X, width)
			}
			if rect.X+rect.W > float32(width)+0.5 {
				t.Fatalf("a card ends at %.1f past the window's %d", rect.X+rect.W, width)
			}
			rows[rect.Y]++
		}
		for i := range rects {
			for j := i + 1; j < len(rects); j++ {
				if overlaps(rects[i], rects[j]) {
					t.Fatalf("at %d the cards %q and %q overlap", width, titles[i], titles[j])
				}
			}
		}
		most := 0
		for _, count := range rows {
			if count > most {
				most = count
			}
		}
		return most
	}

	narrow := perRow(900)
	wide := perRow(1700)
	if narrow < 2 {
		t.Fatalf("a 900-wide window holds %d cards in a row", narrow)
	}
	if wide <= narrow {
		t.Fatalf("a 1700-wide window holds %d against %d at 900", wide, narrow)
	}
}

func overlaps(left, right ui.Rect) bool {
	return left.X < right.X+right.W && right.X < left.X+left.W &&
		left.Y < right.Y+right.H && right.Y < left.Y+left.H
}

// Tab has to reach the shelf's controls and draw a ring where the focus is, or a
// keyboard user cannot tell what Enter would press.
func TestTabDrawsAFocusRingOnTheShelf(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("雨夜手记")
	a.router.Replace("/library")
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	rest := tt.Image()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !tt.Focused(bookSwitcherName) {
		t.Fatalf("Tab did not reach the first control: %q", tt.Texts())
	}
	focused := tt.Image()
	if got := differingPixels(rest, focused); got < 40 {
		t.Fatalf("the focus ring changed %d pixels", got)
	}

	// The next Tab reaches the shelf's recycle-bin button, and that has to show a ring as
	// well, the way every focusable control does.
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	card := tt.Image()
	if got := differingPixels(focused, card); got < 40 {
		t.Fatalf("moving the focus to a card changed %d pixels", got)
	}
}

// A resize inside one shell breakpoint must relayout the shelf, not rebuild
// the active page.
func TestShelfResizeDoesNotRemakePage(t *testing.T) {
	a := newTestApp(t)
	for _, title := range []string{"一", "二", "三", "四", "五", "六"} {
		a.NewProject(title)
	}
	a.router.Replace("/library")
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	settlePage(tt)
	if !tt.HasText("一") {
		t.Fatalf("shelf cards are missing: %q", tt.Texts())
	}

	from := len(tt.Remakes())
	tt.Resize(1290, 830)
	if got := remakesSince(tt, from); len(got) != 0 {
		t.Fatalf("an in-breakpoint resize remade %d regions (%v)", len(got), remakeLocations(got))
	}
	if !tt.HasText("一") {
		t.Fatalf("shelf cards disappeared after resize: %q", tt.Texts())
	}
}

// Scrolling inside one virtual row must not rebuild the visible shelf cards;
// crossing into another row window rebuilds only the shelf grid boundary.
func TestShelfScrollOnlyRemakesWhenTheRowWindowChanges(t *testing.T) {
	a := newTestApp(t)
	for i := range 30 {
		a.NewProject(fmt.Sprintf("书 %02d", i))
	}
	a.router.Replace("/library")
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	settlePage(tt)
	if !tt.HasText("书 29") {
		t.Fatalf("first shelf card is missing: %q", tt.Texts())
	}

	point := ui.Point{X: 900, Y: 650}
	from := len(tt.Remakes())
	tt.Scroll(point, 0, 30)
	tt.Frame()
	if y := a.shelf.shelfScroll.Y(); y <= 0 || y >= shelfRowHeight {
		t.Fatalf("small scroll offset = %.1f, want within (0, %.1f)", y, shelfRowHeight)
	}
	if got := remakesSince(tt, from); len(got) != 0 {
		t.Fatalf("a small scroll remade %d regions (%v)", len(got), remakeLocations(got))
	}

	from = len(tt.Remakes())
	tt.Scroll(point, 0, 700)
	tt.Frame()
	if y := a.shelf.shelfScroll.Y(); y <= shelfRowHeight {
		t.Fatalf("large scroll offset = %.1f, want past one row", y)
	}
	remakes := remakesSince(tt, from)
	if len(remakes) != 1 {
		t.Fatalf("crossing a row window remade %d regions (%v), want the shelf grid only", len(remakes), remakeLocations(remakes))
	}
	if remakes[0].Made == 0 {
		t.Fatal("the shelf grid boundary made no rows")
	}
}
