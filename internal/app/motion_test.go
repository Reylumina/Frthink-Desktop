package app

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// differingPixels reports how many pixels two frames disagree on.
func differingPixels(a, b *image.RGBA) int {
	bounds := a.Bounds()
	count := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				count++
			}
		}
	}
	return count
}

// switcherBounds is the book switcher's box in the last frame. Its text changes with the
// open book, so the test reads the control's bounds rather than a label.
func switcherBounds(tt *ui.Tester) (ui.Rect, bool) {
	info, ok := tt.AccessByRole(ui.RoleMenuButton, bookSwitcherName)
	return info.Bounds, ok
}

// A hover is a change of color, not of size. MyGo's Transition interpolates the box as well
// as the paint, so a page that animated its padding on hover would re-lay-out the row on
// every frame and push its neighbors around. This hovers a control, steps through the
// animation, and checks that the looking changed while the box did not.
func TestHoverAnimatesWithoutResizingTheControl(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("悬停")
	a.router.Replace("/library")
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	rest, ok := switcherBounds(tt)
	if !ok {
		t.Fatalf("the switcher is not rendered: %q", tt.Texts())
	}
	before := tt.Image()

	tt.Move(rest.X+rest.W/2, rest.Y+rest.H/2)
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	mid, ok := switcherBounds(tt)
	if !ok {
		t.Fatalf("the switcher vanished while hovering")
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	settled, ok := switcherBounds(tt)
	if !ok {
		t.Fatalf("the switcher vanished after hovering")
	}

	for _, item := range []struct {
		when string
		rect ui.Rect
	}{{"mid-animation", mid}, {"settled", settled}} {
		if item.rect.W != rest.W || item.rect.H != rest.H {
			t.Fatalf("%s: the control is %.1fx%.1f against %.1fx%.1f at rest",
				item.when, item.rect.W, item.rect.H, rest.W, rest.H)
		}
	}

	// The hover has to have drawn something, or the test would pass on a page that
	// ignores the pointer entirely.
	if got := differingPixels(before, tt.Image()); got < 50 {
		t.Fatalf("hovering changed %d pixels", got)
	}

	// A press shows the same rule: the control compresses through a paint transform and
	// a color change, and its box stays where the layout put it.
	centreX, centreY := rest.X+rest.W/2, rest.Y+rest.H/2
	tt.Press(centreX, centreY)
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	pressed, ok := switcherBounds(tt)
	if !ok {
		t.Fatalf("the switcher vanished while pressed")
	}
	if pressed.W != rest.W || pressed.H != rest.H {
		t.Fatalf("the pressed control is %.1fx%.1f against %.1fx%.1f at rest",
			pressed.W, pressed.H, rest.W, rest.H)
	}
	tt.Release(centreX, centreY)
	tt.Frame()
}

// TestActiveNavRowKeepsLabelVisibleAbovePill verifies that the matched-geometry
// highlight pill behind an active sidebar destination never paints over its icon
// or label.
func TestActiveNavRowKeepsLabelVisibleAbovePill(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("测试书")
	a.router.Replace("/library")
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	if err := tt.Click("创作"); err != nil {
		t.Fatalf("click 创作: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()

	info, ok := tt.AccessByRole(ui.RoleButton, "创作")
	if !ok {
		t.Fatalf("active nav button 创作 not found")
	}
	img := tt.Image()
	b := info.Bounds
	x0, y0 := int(b.X)+2, int(b.Y)+2
	x1, y1 := int(b.X+b.W)-2, int(b.Y+b.H)-2
	bg := img.RGBAAt(x1-4, y0+4)
	inkPixels := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			dr := int(c.R) - int(bg.R)
			dg := int(c.G) - int(bg.G)
			db := int(c.B) - int(bg.B)
			if dr*dr+dg*dg+db*db > 900 {
				inkPixels++
			}
		}
	}
	if inkPixels < 40 {
		t.Fatalf("active nav row 创作 has only %d contrasting pixels (pill covered icon/label)", inkPixels)
	}
}
