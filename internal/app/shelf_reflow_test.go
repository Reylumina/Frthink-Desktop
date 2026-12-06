package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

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
		tt.SetSize(width, 820)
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
		for i := 0; i < len(rects); i++ {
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
