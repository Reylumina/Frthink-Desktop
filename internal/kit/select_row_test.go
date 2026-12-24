package kit

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestOptionRowWeightFollowsSelection(t *testing.T) {
	selected := ui.NewSignal("b")
	tt := ui.NewTester(func() {
		c := ui.Current()
		ui.Column().Style(s.Padding(8)).Children(func() {
			selectOptionRow(c, ui.Box(), "Alpha", selected, "a", 0)
		})
	}, 160, 48)
	t.Cleanup(tt.Close)
	tt.Frame()
	before, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("option row text missing")
	}

	remakes := len(tt.Remakes())
	selected.Set("a")
	tt.Frame()
	after, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("option row text missing after selection")
	}
	if after.W <= before.W {
		t.Fatalf("selected option width = %.1f, unselected = %.1f; weight did not follow", after.W, before.W)
	}
	if len(tt.Remakes()) != remakes {
		t.Fatalf("selection remade %d trees", len(tt.Remakes())-remakes)
	}
	assertReactiveClean(t, tt)
}
