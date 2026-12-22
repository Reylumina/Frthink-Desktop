package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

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
