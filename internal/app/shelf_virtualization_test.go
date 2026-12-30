package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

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
