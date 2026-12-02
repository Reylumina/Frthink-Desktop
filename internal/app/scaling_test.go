package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A window on a 200% display gets the same layout in DIP: the scale only changes how many
// pixels a DIP is, never how big a control is. This renders the same page at three scales
// and compares a control's rectangle, which is reported in the window's DIPs.
func TestScalingDoesNotChangeTheLayout(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("缩放")
	a.router.Replace("/write/" + a.session.Project.ID)
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	a.session.Editor.Set("雨落在铁皮屋顶上。")
	tt.Frame()

	measure := func(scale float32) ui.Rect {
		tt.SetScale(scale)
		tt.Frame()
		rect, ok := tt.Find("发送")
		if !ok {
			t.Fatalf("the send action is not rendered at scale %.1f: %q", scale, tt.Texts())
		}
		return rect
	}
	one := measure(1)
	two := measure(2)
	three := measure(3)
	for _, item := range []struct {
		scale float32
		rect  ui.Rect
	}{{2, two}, {3, three}} {
		if diff := item.rect.Y - one.Y; diff > 0.5 || diff < -0.5 {
			t.Fatalf("scale %.0f moved the text from y=%.1f to y=%.1f", item.scale, one.Y, item.rect.Y)
		}
		if diff := item.rect.H - one.H; diff > 0.5 || diff < -0.5 {
			t.Fatalf("scale %.0f changed the text height from %.1f to %.1f", item.scale, one.H, item.rect.H)
		}
	}

	// The image is where the scale has to show: twice the pixels, same DIP layout.
	tt.SetScale(1)
	tt.Frame()
	small := tt.Image().Bounds()
	tt.SetScale(2)
	tt.Frame()
	large := tt.Image().Bounds()
	if large.Dx() != small.Dx()*2 || large.Dy() != small.Dy()*2 {
		t.Fatalf("a 2x window rendered %dx%d from %dx%d", large.Dx(), large.Dy(), small.Dx(), small.Dy())
	}
}

// The layout is written in DIP, so a second zoom on top of the display scale would make a
// control bigger on a denser display for no reason. No page may set one.
func TestNoPageAppliesASecondZoom(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	offenders := make([]string, 0)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		source, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(source), ".SetZoom(") {
			offenders = append(offenders, name)
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("pages applying a second zoom: %v", offenders)
	}
}
