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

	tt.MoveTo(ui.Point{X: rest.X + rest.W/2, Y: rest.Y + rest.H/2})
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
	tt.PressButton(ui.Point{X: centreX, Y: centreY}, 0, 1)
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
	tt.ReleaseButton(ui.Point{X: centreX, Y: centreY}, 0)
	tt.Frame()
}

// Navigation has one rule for direction: a pushed page arrives from the right, a
// popped page from the left, and a section switch arrives in place.
func TestPageMotionsFollowNavigationDirection(t *testing.T) {
	for _, tc := range []struct {
		name string
		move pageMove
		x    float32
	}{
		{"push", pageForward, pageSlide},
		{"pop", pageBack, -pageSlide},
		{"section", pageSwitch, 0},
	} {
		got := pageMotionX(tc.move)
		if got != tc.x {
			t.Fatalf("%s enters at X=%.0f, want X=%.0f", tc.name, got, tc.x)
		}
	}
}

// Pressing a destination already shown must not leave its direction waiting
// for the next real navigation.
func TestNavigationOnTheCurrentPageIsForgotten(t *testing.T) {
	a := newTestApp(t)
	a.router.Replace("/library")
	a.pushPage("/library")
	if a.pendingMove != pageSwitch {
		t.Fatalf("a push to the current page left pending move %d", a.pendingMove)
	}
	a.pushPage("/settings")
	if a.pendingMove != pageForward {
		t.Fatalf("a push left pending move %d, want forward", a.pendingMove)
	}
	a.switchPage("/universe")
	if a.pendingMove != pageSwitch {
		t.Fatalf("a section switch left pending move %d", a.pendingMove)
	}
}

// The reader cache has to survive the page slide back to the reader, then go;
// a reader reopened inside the delay keeps it.
func TestReaderCacheFollowsTheReaderRoute(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("测试书")
	s := a.session
	if s == nil {
		t.Fatal("the new project did not install a session")
	}

	s.reader.ReaderPrepared = true
	a.router.Replace("/library")
	a.readerLeftAt = time.Now().Add(-readerCacheDelay - time.Millisecond)
	a.releaseReaderCache()
	if s.reader.ReaderPrepared {
		t.Fatal("the cache survived the full delay")
	}

	s.reader.ReaderPrepared = true
	a.router.Replace("/read/" + s.Project.ID)
	a.readerLeftAt = time.Now().Add(-readerCacheDelay - time.Millisecond)
	a.releaseReaderCache()
	if !s.reader.ReaderPrepared {
		t.Fatal("reopening the reader released its cache")
	}
}

// TestActiveNavRowKeepsLabelVisible checks that the active destination's
// highlight is a background: its icon and label stay drawn above it.
func TestActiveNavRowKeepsLabelVisible(t *testing.T) {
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

// Back and forward keys are MyGo Router's own; the app has to record the
// direction before Router acts so the page still slides the right way.
func TestRouterBackKeyKeepsThePopDirection(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("测试书")
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	a.pushPage("/manuscript/" + a.session.Project.ID)
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if a.router.Path() != "/manuscript/"+a.session.Project.ID {
		t.Fatalf("the manuscript page did not open: %s", a.router.Path())
	}

	tt.Key(ui.Alt, ui.KeyLeft)
	tt.Frame()
	if a.router.Path() != "/write/"+a.session.Project.ID {
		t.Fatalf("Alt+Left left the router at %s", a.router.Path())
	}
	if a.pageMove != pageBack {
		t.Fatalf("Alt+Left entered the previous page as %d, want pageBack", a.pageMove)
	}
}

// Forward restores the direction too: the page comes back from the right.
func TestRouterForwardKeyKeepsThePushDirection(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("测试书")
	a.router.Replace("/library")
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	a.pushPage("/settings")
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()

	tt.Key(ui.Alt, ui.KeyLeft)
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if a.router.Path() != "/library" {
		t.Fatalf("the back key left the router at %s", a.router.Path())
	}

	tt.Key(ui.Alt, ui.KeyRight)
	tt.Frame()
	if a.router.Path() != "/settings" {
		t.Fatalf("Alt+Right left the router at %s", a.router.Path())
	}
	if a.pageMove != pageForward {
		t.Fatalf("Alt+Right entered the page as %d, want pageForward", a.pageMove)
	}
}

// A page opened from the shelf leaves the focus on the page the Router shows,
// and the Router takes the back key itself; the page still has to slide left.
func TestRouterBackFromAFreshPageKeepsThePopDirection(t *testing.T) {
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
	tt.Advance(500 * time.Millisecond)
	tt.Frame()

	tt.Key(ui.Alt, ui.KeyLeft)
	tt.Frame()
	first := tt.Image()
	if a.router.Path() != "/library" {
		t.Fatalf("the back key left the router at %s", a.router.Path())
	}
	if a.pageMove != pageBack {
		t.Fatalf("the back key entered the page as %d, want pageBack", a.pageMove)
	}
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	if diff := differingPixels(first, tt.Image()); diff < 10000 {
		t.Fatalf("the returning page did not slide: %d pixels changed", diff)
	}
}
