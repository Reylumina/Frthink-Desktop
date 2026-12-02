package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The masthead used to be drawn in a band 48 DIP wider than the sections, and the
// sections added their own 32-DIP inset, so the title, the tabs and the fields each
// started on a different edge. This holds the title and the first field to one edge.
func TestTheWorldMastheadLinesUpWithItsFields(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("对齐的书")
	a.router.Replace("/world/" + a.session.Project.ID)
	a.worldSection = "剧情线"

	tt := ui.NewTester(a.View, 1440, 900)
	tt.Frame()

	title, ok := leftEdgeOf(tt, "世界")
	if !ok {
		t.Fatalf("no masthead title: %v", tt.Texts())
	}
	// Every module is a card now, so the shared edge is the one inside the cards: their
	// text starts the same 16 DIP of padding in, plus the card's own 1 DIP border.
	for _, name := range []string{"写作规则", "从正文续记", "词条与事实", "伏笔"} {
		field, ok := leftEdgeOf(tt, name)
		if !ok {
			t.Fatalf("no section title %q: %v", name, tt.Texts())
		}
		if drift := field - title; drift < Space4 || drift > Space5+1 {
			t.Fatalf("%q starts %.1f DIP from the masthead, want the card padding", name, drift)
		}
	}
}

// leftEdgeOf returns the left edge of the first element showing this text outside the
// sidebar, which carries a nav row for every page name.
func leftEdgeOf(tt *ui.Tester, text string) (float32, bool) {
	for _, info := range tt.AccessAll() {
		if info.Name == text && info.Bounds.W > 0 && info.Bounds.X > SidebarWidthWide+1 {
			return info.Bounds.X, true
		}
	}
	return 0, false
}
