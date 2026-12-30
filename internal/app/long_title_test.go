package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A title the author typed can be far longer than any layout expects. The shelf card
// caps it at two lines; without the cap the raw string would wrap into a paragraph and
// push the rows below it out of the window. The label fills its column, so the height
// is what tells a capped title from an uncapped one.
func TestLongTitlesStayInsideTheirRow(t *testing.T) {
	a := newTestApp(t)
	long := strings.Repeat("雨夜某城里的第十七个不眠之夜", 8)
	a.NewProject(long)
	a.router.Replace("/library")
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	rect, ok := tt.Find(long)
	if !ok {
		t.Fatalf("the title is not rendered: %q", tt.Texts())
	}
	// Two capped lines at 16 DIP with normal body leading are roughly 50 DIP. The
	// raw string would need about eight lines, so anything above 72 means the cap
	// is gone.
	if rect.H > 72 {
		t.Fatalf("a long title occupies %0.1f DIP of height", rect.H)
	}
	if rect.H <= 0 {
		t.Fatalf("the title has no height, so the measurement is meaningless")
	}

	// The writing desk header keeps it to one line so the header actions stay in
	// place; a second line would push them below the fold on a narrow window.
	a.shelf.OpenProject(a.session.Project)
	tt.Frame()
	if header, ok := tt.Find(long); ok && header.H > 32 {
		t.Fatalf("the header title wraps to %0.1f DIP", header.H)
	}
}
