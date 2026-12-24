package kit_test

import (
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	style "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

func asRGBA(c style.Color) color.RGBA {
	return color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}

// dipToPixel maps a DIP point to the pixel that contains it at scale 1.
func dipToPixel(x, y float32) image.Point {
	return image.Point{X: int(math.Floor(float64(x))), Y: int(math.Floor(float64(y)))}
}

func countColor(img *image.RGBA, want color.RGBA) int {
	bounds := img.Bounds()
	count := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if img.RGBAAt(x, y) == want {
				count++
			}
		}
	}
	return count
}

func TestStatusBadgePaintsToneDotAndTintedSurface(t *testing.T) {
	light := design.Light()
	cases := []struct {
		label string
		tone  kit.StatusTone
		dot   style.Color
	}{
		{"中立", kit.StatusNeutral, light.InkTertiary},
		{"处理中", kit.StatusActive, light.Accent},
		{"成功", kit.StatusSuccess, light.Success},
		{"注意", kit.StatusWarning, light.Warning},
		{"失败", kit.StatusDanger, light.Danger},
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(
			style.Width(220),
			style.Height(210),
			style.Padding(design.Space3),
			style.Gap(design.Space2),
			style.Align(style.Start),
			style.Background(light.Paper),
		).Children(func() {
			for _, tc := range cases {
				kit.StatusBadge(tc.label, tc.tone)
			}
		})
	}, 220, 210)
	t.Cleanup(tt.Close)
	tt.Frame()

	img := tt.Image()
	for _, tc := range cases {
		info, ok := tt.AccessByRole(ui.RoleStatus, tc.label)
		if !ok {
			t.Fatalf("badge %q missing from accessibility tree: %q", tc.label, tt.Texts())
		}
		if info.Bounds.H < 23 || info.Bounds.H > 25 {
			t.Fatalf("badge %q height = %v, want 24", tc.label, info.Bounds.H)
		}
		center := dipToPixel(info.Bounds.X+14, info.Bounds.Y+info.Bounds.H/2)
		if got := img.RGBAAt(center.X, center.Y); got != asRGBA(tc.dot) {
			t.Fatalf("%s dot = %v, want %v", tc.label, got, asRGBA(tc.dot))
		}
		surface := dipToPixel(info.Bounds.X+info.Bounds.W-4, info.Bounds.Y+info.Bounds.H/2)
		if got := img.RGBAAt(surface.X, surface.Y); got == asRGBA(light.Paper) {
			t.Fatalf("%s badge has no tinted surface", tc.label)
		}
		halo := dipToPixel(info.Bounds.X+10, info.Bounds.Y+info.Bounds.H/2)
		if tc.tone == kit.StatusActive {
			if img.RGBAAt(halo.X, halo.Y) == img.RGBAAt(surface.X, surface.Y) {
				t.Fatal("active badge dot has no halo")
			}
		} else if img.RGBAAt(halo.X, halo.Y) != img.RGBAAt(surface.X, surface.Y) {
			t.Fatalf("inactive %s badge painted a halo", tc.label)
		}
	}
	assertReactiveClean(t, tt)
}

func TestStatusBadgeFollowsThemeSwitch(t *testing.T) {
	builds := 0
	tt := ui.NewTester(func() {
		builds++
		c := ui.Current()
		ui.Column().Style(
			style.Width(180),
			style.Height(72),
			style.Padding(design.Space3),
			style.Align(style.Start),
			kit.DeskStyle(c, func(p design.Palette) style.Attr {
				return style.Background(p.Paper)
			}),
		).Children(func() {
			kit.StatusBadge("需要处理", kit.StatusWarning)
		})
	}, 180, 72)
	t.Cleanup(tt.Close)
	tt.SetDark(false)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()

	info, ok := tt.AccessByRole(ui.RoleStatus, "需要处理")
	if !ok {
		t.Fatalf("badge missing: %q", tt.Texts())
	}
	center := dipToPixel(info.Bounds.X+14, info.Bounds.Y+info.Bounds.H/2)
	if got := tt.Image().RGBAAt(center.X, center.Y); got != asRGBA(design.Light().Warning) {
		t.Fatalf("light warning dot = %v, want %v", got, asRGBA(design.Light().Warning))
	}

	tt.SetDark(true)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	info, ok = tt.AccessByRole(ui.RoleStatus, "需要处理")
	if !ok {
		t.Fatalf("badge missing after theme switch: %q", tt.Texts())
	}
	center = dipToPixel(info.Bounds.X+14, info.Bounds.Y+info.Bounds.H/2)
	if got := tt.Image().RGBAAt(center.X, center.Y); got != asRGBA(design.Dark().Warning) {
		t.Fatalf("dark warning dot = %v, want %v", got, asRGBA(design.Dark().Warning))
	}
	if builds != 1 {
		t.Fatalf("theme switch rebuilt the view %d times", builds)
	}
	if remakes := tt.Remakes(); len(remakes) != 0 {
		t.Fatalf("theme switch remade %d subtrees", len(remakes))
	}
	assertReactiveClean(t, tt)
}

func TestStatusPillKeepsCapsuleGeometryAndLabel(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Row().Style(
			style.Width(200),
			style.Padding(design.Space3),
			style.Background(design.Light().Paper),
		).Children(func() {
			kit.StatusPill("已翻译", design.Light().Success)
		})
	}, 200, 64)
	t.Cleanup(tt.Close)
	tt.Frame()

	info, ok := tt.AccessByRole(ui.RoleStatus, "已翻译")
	if !ok {
		t.Fatalf("status pill missing from accessibility tree: %q", tt.Texts())
	}
	if info.Bounds.H < 23 || info.Bounds.H > 25 {
		t.Fatalf("status pill height = %v, want 24", info.Bounds.H)
	}
	assertReactiveClean(t, tt)
}

func TestProgressReadoutShowsDeterminatePercentAndBar(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Style(
			style.Width(320),
			style.Height(120),
			style.Padding(design.Space4),
			style.Background(design.Light().Sheet),
		).Children(func() {
			kit.ProgressReadout("下载进度", "1.0 / 4.0 MB", 0.25)
		})
	}, 320, 120)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"下载进度", "1.0 / 4.0 MB", "25%"} {
		if !tt.HasText(want) {
			t.Fatalf("progress readout missing %q: %q", want, tt.Texts())
		}
	}
	info, ok := tt.AccessByRole(ui.RoleProgress, "下载进度")
	if !ok {
		t.Fatalf("progress bar missing from accessibility tree: %+v", tt.AccessAll())
	}
	if math.Abs(info.Now-0.25) > 0.001 {
		t.Fatalf("progress value = %v, want 0.25", info.Now)
	}

	light := design.Light()
	img := tt.Image()
	y := info.Bounds.Y + info.Bounds.H/2
	filled := dipToPixel(info.Bounds.X+info.Bounds.W*0.1, y)
	tail := dipToPixel(info.Bounds.X+info.Bounds.W*0.9, y)
	if got := img.RGBAAt(filled.X, filled.Y); got != asRGBA(light.Accent) {
		t.Fatalf("filled track = %v, want %v", got, asRGBA(light.Accent))
	}
	if got := img.RGBAAt(tail.X, tail.Y); got != asRGBA(light.Rule) {
		t.Fatalf("resting track = %v, want %v", got, asRGBA(light.Rule))
	}
	assertReactiveClean(t, tt)
}

func TestProgressReadoutClampsOverfullFractions(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Style(
			style.Width(240),
			style.Height(96),
			style.Padding(design.Space4),
			style.Background(design.Light().Sheet),
		).Children(func() {
			kit.ProgressReadout("安装进度", "", 1.5)
		})
	}, 240, 96)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("100%") {
		t.Fatalf("overfull fraction did not clamp to 100%%: %q", tt.Texts())
	}
	info, ok := tt.AccessByRole(ui.RoleProgress, "安装进度")
	if !ok || math.Abs(info.Now-1) > 0.001 {
		t.Fatalf("clamped progress = %+v (ok=%v), want 1", info, ok)
	}
	assertReactiveClean(t, tt)
}

func TestProgressReadoutHandlesUnknownTotal(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Style(
			style.Width(320),
			style.Height(120),
			style.Padding(design.Space4),
			style.Background(design.Light().Sheet),
		).Children(func() {
			kit.ProgressReadout("下载进度", "1.2 MB", -1)
		})
	}, 320, 120)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("下载进度") || !tt.HasText("1.2 MB") {
		t.Fatalf("indeterminate readout texts = %q", tt.Texts())
	}
	if tt.HasText("%") {
		t.Fatalf("indeterminate readout showed a percentage: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleProgress, "下载进度"); !ok {
		t.Fatal("indeterminate progress bar missing from accessibility tree")
	}
	first := tt.Image()
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	if diff := changedPixels(first, tt.Image()); diff == 0 {
		t.Fatal("indeterminate progress bar did not animate")
	}
	assertReactiveClean(t, tt)
}

func TestErrorCalloutDrawsAccentBarTitleDetailAndRetry(t *testing.T) {
	clicked := false
	tt := ui.NewTester(func() {
		ui.Column().Style(
			style.Width(360),
			style.Height(160),
			style.Padding(design.Space4),
			style.Background(design.Light().Sheet),
		).Children(func() {
			kit.ErrorCallout("更新失败", "网络不可用", "重试", func() { clicked = true })
		})
	}, 360, 160)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"更新失败", "网络不可用", "重试"} {
		if !tt.HasText(want) {
			t.Fatalf("error callout missing %q: %q", want, tt.Texts())
		}
	}
	if count := countColor(tt.Image(), asRGBA(design.Light().Danger)); count < 40 {
		t.Fatalf("error callout accent bar covers %d pixels, want at least 40", count)
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatalf("click 重试: %v", err)
	}
	if !clicked {
		t.Fatal("retry action did not run")
	}
	assertReactiveClean(t, tt)
}
