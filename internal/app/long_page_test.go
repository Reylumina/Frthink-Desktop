package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// clickOnLongPage clicks a control on a page taller than the window. A card layout moves
// as sections grow, so a fixed scroll offset is a guess; this walks down in steps until the
// click lands on the control itself, and fails only when the control is nowhere.
func clickOnLongPage(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click(name); err == nil {
		tt.Frame()
		return
	}
	for step := 0; step < 12; step++ {
		tt.Scroll(640, 500, 0, 160)
		tt.Frame()
		if err := tt.Click(name); err == nil {
			tt.Frame()
			return
		}
	}
	t.Fatalf("no control shows %q after scrolling: %v", name, tt.Texts())
}
