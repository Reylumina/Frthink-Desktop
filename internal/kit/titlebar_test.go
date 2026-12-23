package kit

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func assertReactiveClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
	if s := tt.StaticEffects(); len(s) > 0 {
		t.Fatalf("static effects: %v", s)
	}
}

func differentPixels(a, b *image.RGBA) int {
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

func titleBarTester(maximized *bool, minimize, toggle, onClose func()) *ui.Tester {
	return ui.NewTester(func() {
		WindowTitleBar(TitleBarOptions{
			Mark:             "F",
			Title:            "Frthink",
			Subtitle:         "安装程序",
			IsMaximized:      func() bool { return *maximized },
			OnMinimize:       minimize,
			OnToggleMaximize: toggle,
			OnClose:          onClose,
		})
	}, 720, WindowTitleBarHeight)
}

func TestWindowTitleBarCentersControlsOnTheRight(t *testing.T) {
	tt := titleBarTester(new(false), func() {}, func() {}, func() {})
	tt.Frame()

	controls := make([]ui.AccessInfo, 0, 3)
	for _, label := range []string{"最小化", "最大化", "关闭"} {
		info, ok := tt.AccessNamed(label)
		if !ok {
			t.Fatalf("%s control missing", label)
		}
		controls = append(controls, info)
		if info.Bounds.W != titleButtonWidth || info.Bounds.H != titleButtonHeight {
			t.Fatalf("%s bounds = %+v", label, info.Bounds)
		}
		if center := info.Bounds.Y + info.Bounds.H/2; center != WindowTitleBarHeight/2 {
			t.Fatalf("%s center y = %.1f, want %.1f", label, center, WindowTitleBarHeight/2)
		}
	}
	if got, want := controls[2].Bounds.X+controls[2].Bounds.W, float32(720-8); got != want {
		t.Fatalf("close right edge = %.1f, want %.1f", got, want)
	}
	for i := 1; i < len(controls); i++ {
		prevRight := controls[i-1].Bounds.X + controls[i-1].Bounds.W
		if got := controls[i].Bounds.X - prevRight; got != titleButtonGap {
			t.Fatalf("gap before %s = %.1f, want %.1f", []string{"", "最大化", "关闭"}[i], got, titleButtonGap)
		}
	}
	assertReactiveClean(t, tt)
}

func TestWindowTitleBarControlsInvokeWindowActions(t *testing.T) {
	maximized := false
	minimized, toggled, closed := 0, 0, 0
	tt := titleBarTester(&maximized,
		func() { minimized++ },
		func() { maximized = !maximized; toggled++ },
		func() { closed++ },
	)
	tt.Frame()
	if err := tt.Click("最小化"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("最大化"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	if minimized != 1 || toggled != 1 || closed != 1 || !maximized {
		t.Fatalf("actions minimized=%d toggled=%d closed=%d maximized=%v", minimized, toggled, closed, maximized)
	}

	restored := 0
	restoreTester := titleBarTester(new(true), func() {}, func() { restored++ }, func() {})
	restoreTester.Frame()
	if _, ok := restoreTester.AccessNamed("还原"); !ok {
		t.Fatalf("maximized title bar did not show 还原; texts = %q", restoreTester.Texts())
	}
	if err := restoreTester.Click("还原"); err != nil {
		t.Fatal(err)
	}
	if restored != 1 {
		t.Fatalf("restore actions = %d", restored)
	}
	assertReactiveClean(t, tt)
	assertReactiveClean(t, restoreTester)
}

func TestWindowTitleBarControlsAreNotInTheTabOrder(t *testing.T) {
	tt := titleBarTester(new(false), func() {}, func() {}, func() {})
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	for _, label := range []string{"最小化", "最大化", "关闭"} {
		if tt.Focused(label) {
			t.Fatalf("Tab focused the %s window control", label)
		}
	}
	assertReactiveClean(t, tt)
}

func TestWindowTitleBarGlyphsShareOneOpticalSize(t *testing.T) {
	tt := titleBarTester(new(false), func() {}, func() {}, func() {})
	tt.Frame()
	img := tt.Image()
	background := img.RGBAAt(0, 0)
	type glyphBox struct{ left, top, right, bottom int }
	glyphBounds := func(bounds ui.Rect) glyphBox {
		left, top, right, bottom := 1<<20, 1<<20, -1, -1
		for y := int(bounds.Y); y < int(bounds.Y+bounds.H); y++ {
			for x := int(bounds.X); x < int(bounds.X+bounds.W); x++ {
				if img.RGBAAt(x, y) != background {
					left, top = min(left, x), min(top, y)
					right, bottom = max(right, x), max(bottom, y)
				}
			}
		}
		if right < left || bottom < top {
			t.Fatal("title control drew no glyph")
		}
		return glyphBox{left: left, top: top, right: right, bottom: bottom}
	}
	var minBox, maxBox, closeBox glyphBox
	for _, label := range []string{"最小化", "最大化", "关闭"} {
		info, ok := tt.AccessNamed(label)
		if !ok {
			t.Fatalf("%s control missing", label)
		}
		box := glyphBounds(info.Bounds)
		switch label {
		case "最小化":
			minBox = box
		case "最大化":
			maxBox = box
		case "关闭":
			closeBox = box
		}
		width := box.right - box.left + 1
		if absInt(width-int(titleGlyphSize)) > 1 {
			t.Fatalf("%s glyph width = %d, want about %d", label, width, int(titleGlyphSize))
		}
		glyphCenterX := float32(box.left+box.right+1) / 2
		glyphCenterY := float32(box.top+box.bottom+1) / 2
		buttonCenterX := info.Bounds.X + info.Bounds.W/2
		buttonCenterY := info.Bounds.Y + info.Bounds.H/2
		if absFloat(glyphCenterX-buttonCenterX) > 1 || absFloat(glyphCenterY-buttonCenterY) > 1 {
			t.Fatalf("%s glyph center = (%.1f, %.1f), button center = (%.1f, %.1f)",
				label, glyphCenterX, glyphCenterY, buttonCenterX, buttonCenterY)
		}
	}
	minWidth := minBox.right - minBox.left + 1
	maxWidth := maxBox.right - maxBox.left + 1
	closeWidth := closeBox.right - closeBox.left + 1
	if absInt(minWidth-maxWidth) > 1 || absInt(maxWidth-closeWidth) > 1 {
		t.Fatalf("glyph widths differ: min=%d max=%d close=%d", minWidth, maxWidth, closeWidth)
	}
	maxHeight := maxBox.bottom - maxBox.top + 1
	closeHeight := closeBox.bottom - closeBox.top + 1
	if absInt(maxHeight-closeHeight) > 1 {
		t.Fatalf("maximize/close glyph heights differ: max=%d close=%d", maxHeight, closeHeight)
	}
	assertReactiveClean(t, tt)
}

// TestWindowTitleBarFollowsThemeWithoutRebuildingTheView pins the reactive
// palette bindings: switching the window's appearance must repaint the title
// bar through its styles without running the view body again or remaking any
// subtree.
func TestWindowTitleBarFollowsThemeWithoutRebuildingTheView(t *testing.T) {
	maximized := false
	builds := 0
	tt := ui.NewTester(func() {
		builds++
		WindowTitleBar(TitleBarOptions{
			Mark:             "F",
			Title:            "Frthink",
			Subtitle:         "安装程序",
			IsMaximized:      func() bool { return maximized },
			OnMinimize:       func() {},
			OnToggleMaximize: func() {},
			OnClose:          func() {},
		})
	}, 720, WindowTitleBarHeight)
	tt.SetDark(false)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	light := tt.Image()

	tt.SetDark(true)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	dark := tt.Image()

	if builds != 1 {
		t.Fatalf("theme switch rebuilt the view %d times", builds)
	}
	if remakes := tt.Remakes(); len(remakes) != 0 {
		t.Fatalf("theme switch remade %d subtrees", len(remakes))
	}
	if diff := differentPixels(light, dark); diff == 0 {
		t.Fatal("the title bar styles did not follow the theme switch")
	}
	assertReactiveClean(t, tt)
}

func TestWindowTitleBarSubtitleFuncUpdatesReactively(t *testing.T) {
	subtitle := ui.NewSignal("书架")
	builds := 0
	tt := ui.NewTester(func() {
		builds++
		WindowTitleBar(TitleBarOptions{
			Mark:         "F",
			Title:        "Frthink",
			Subtitle:     "静态",
			SubtitleFunc: func() string { return subtitle.Get() },
		})
	}, 720, WindowTitleBarHeight)
	tt.Frame()
	if !tt.HasExactText("书架") || tt.HasExactText("静态") {
		t.Fatalf("initial subtitle texts = %q", tt.Texts())
	}

	remakes := len(tt.Remakes())
	subtitle.Set("设置")
	tt.Frame()
	if !tt.HasExactText("设置") || tt.HasExactText("书架") {
		t.Fatalf("updated subtitle texts = %q", tt.Texts())
	}
	if builds != 1 || len(tt.Remakes()) != remakes {
		t.Fatalf("subtitle change rebuilt %d times, remade %d times", builds, len(tt.Remakes())-remakes)
	}

	subtitle.Set("")
	tt.Frame()
	if tt.HasExactText("·") {
		t.Fatal("empty subtitle kept its separator")
	}
	subtitle.Set("正文")
	tt.Frame()
	if !tt.HasExactText("正文") || !tt.HasExactText("·") {
		t.Fatalf("restored subtitle texts = %q", tt.Texts())
	}
	if builds != 1 {
		t.Fatalf("subtitle changes rebuilt the view %d times", builds)
	}
	assertReactiveClean(t, tt)
}

func TestWindowTitleBarMaximizeStateUpdatesReactively(t *testing.T) {
	maximized := false
	builds := 0
	tt := ui.NewTester(func() {
		builds++
		WindowTitleBar(TitleBarOptions{
			Mark:             "F",
			Title:            "Frthink",
			IsMaximized:      func() bool { return maximized },
			OnToggleMaximize: func() { maximized = !maximized },
		})
	}, 720, WindowTitleBarHeight)
	tt.Frame()
	before := tt.Image()
	if _, ok := tt.AccessNamed("最大化"); !ok {
		t.Fatalf("maximize control missing; texts = %q", tt.Texts())
	}

	if err := tt.Click("最大化"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	after := tt.Image()
	if _, ok := tt.AccessNamed("还原"); !ok {
		t.Fatalf("restore control missing after maximizing; texts = %q", tt.Texts())
	}
	if _, ok := tt.AccessNamed("最大化"); ok {
		t.Fatal("maximize control stayed after maximizing")
	}
	if builds != 1 || len(tt.Remakes()) != 0 {
		t.Fatalf("maximize changed rebuilt %d times, remade %d trees", builds, len(tt.Remakes()))
	}
	if diff := differentPixels(before, after); diff == 0 {
		t.Fatal("maximize glyph did not change to restore")
	}

	if err := tt.Click("还原"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.AccessNamed("最大化"); !ok {
		t.Fatalf("maximize control did not return; texts = %q", tt.Texts())
	}
	if builds != 1 || len(tt.Remakes()) != 0 {
		t.Fatalf("restore changed rebuilt %d times, remade %d trees", builds, len(tt.Remakes()))
	}

	maximized = true
	tt.Resize(1000, 700)
	if _, ok := tt.AccessNamed("还原"); !ok {
		t.Fatalf("window maximize state change did not update the control; texts = %q", tt.Texts())
	}
	if builds != 1 || len(tt.Remakes()) != 0 {
		t.Fatalf("window state change rebuilt %d times, remade %d trees", builds, len(tt.Remakes()))
	}
	assertReactiveClean(t, tt)
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func absFloat(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
