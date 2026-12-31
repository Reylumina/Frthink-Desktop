package kit_test

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"slices"
	"testing"
	"time"

	style "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

func pageStyle(p design.Palette) style.Attr {
	return style.Of(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(p.Paper),
	)
}

func newHoldConfirmTester(
	t *testing.T,
	label, confirmedLabel string,
	duration time.Duration,
	tone kit.StatusTone,
	confirmed *ui.Signal[bool],
	confirmations *int,
) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func() {
		ui.Box().Style(
			kit.DeskStyle(ui.Current(), pageStyle),
			style.Padding(design.Space4),
		).Children(func() {
			kit.HoldToConfirm(confirmed, label, kit.HoldToConfirmOptions{
				ConfirmedLabel: confirmedLabel,
				Duration:       duration,
				Tone:           tone,
				OnConfirm:      func() { *confirmations++ },
			})
		})
	}, 280, 100)
	t.Cleanup(tt.Close)
	tt.Frame()
	return tt
}

func findCenter(t *testing.T, tt *ui.Tester, label string) ui.Point {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("control %q not found: %q", label, tt.Texts())
	}
	return r.Center()
}

func assertRatio(t *testing.T, got, want float32, why string) {
	t.Helper()
	if math.Abs(float64(got-want)) > 0.001 {
		t.Fatalf("%s: ratio = %v, want %v", why, got, want)
	}
}

func TestSpinnerRendersLightDarkAndReducedMotion(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, variant := range []kit.SpinnerVariant{kit.SpinnerRing, kit.SpinnerSpokes} {
			name := "light"
			pal := design.Light()
			if dark {
				name = "dark"
				pal = design.Dark()
			}
			t.Run(name+"/"+spinnerVariantName(variant), func(t *testing.T) {
				tt := ui.NewTesterWith(func() {
					ui.Box().Style(
						kit.DeskStyle(ui.Current(), pageStyle),
						style.Align(style.Center),
						style.Justify(style.Center),
					).Children(func() {
						kit.Spinner(variant, 40).Label("加载中")
					})
				}, 120, 120, ui.TesterOptions{Dark: dark, ReduceMotion: true})
				t.Cleanup(tt.Close)
				tt.Frame()

				info, ok := tt.AccessByRole(ui.RoleProgress, "加载中")
				if !ok {
					t.Fatalf("spinner missing from accessibility tree: %+v", tt.AccessAll())
				}
				if info.Bounds.W != 40 || info.Bounds.H != 40 {
					t.Fatalf("spinner bounds = %v x %v, want 40 x 40", info.Bounds.W, info.Bounds.H)
				}
				if got := countColor(tt.Image(), asRGBA(pal.Accent)); got < 10 {
					t.Fatalf("spinner painted %d accent pixels, want at least 10", got)
				}

				before := bytes.Clone(tt.Image().Pix)
				tt.Advance(240 * time.Millisecond)
				tt.Frame()
				if !bytes.Equal(before, tt.Image().Pix) {
					t.Fatal("reduced-motion spinner changed between frames")
				}
				assertReactiveClean(t, tt)
			})
		}
	}
}

func TestSpinnerAnimatesWithoutReducedMotion(t *testing.T) {
	for _, variant := range []kit.SpinnerVariant{kit.SpinnerRing, kit.SpinnerSpokes} {
		t.Run(spinnerVariantName(variant), func(t *testing.T) {
			tt := ui.NewTester(func() {
				ui.Box().Style(style.Width(64), style.Height(64)).Children(func() {
					kit.Spinner(variant, 40).Label("加载中")
				})
			}, 64, 64)
			t.Cleanup(tt.Close)
			tt.Frame()
			before := tt.Image()

			tt.Advance(160 * time.Millisecond)
			tt.Frame()
			if diff := changedPixels(before, tt.Image()); diff == 0 {
				t.Fatal("spinner did not animate while motion was allowed")
			}
			assertReactiveClean(t, tt)
		})
	}
}

func spinnerVariantName(v kit.SpinnerVariant) string {
	if v == kit.SpinnerSpokes {
		return "spokes"
	}
	return "ring"
}

func TestCollapsibleClickKeyboardSlotsAndContent(t *testing.T) {
	open := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		ui.Column().Style(
			kit.DeskStyle(ui.Current(), pageStyle),
			style.Padding(design.Space4),
			style.Gap(design.Space2),
		).Children(func() {
			kit.Collapsible("高级设置", open, func() {
				ui.Text("内部选项")
			}, kit.CollapsibleOptions{
				Leading:  func() { ui.Text("前缀") },
				Trailing: func() { ui.Text("3") },
			})
		})
	}, 320, 240)
	t.Cleanup(tt.Close)
	tt.Frame()

	info, ok := tt.AccessByRole(ui.RoleDisclosure, "高级设置")
	if !ok {
		t.Fatalf("collapsible trigger missing: %+v", tt.AccessAll())
	}
	if info.Expanded {
		t.Fatal("collapsible started expanded")
	}
	if tt.HasText("内部选项") {
		t.Fatalf("closed collapsible built panel content: %q", tt.Texts())
	}
	if !tt.HasText("前缀") || !tt.HasText("3") {
		t.Fatalf("collapsible slots missing: %q", tt.Texts())
	}

	if err := tt.Click("高级设置"); err != nil {
		t.Fatalf("click trigger: %v", err)
	}
	tt.Frame()
	if !open.Peek() || !tt.HasText("内部选项") {
		t.Fatalf("click did not open: open=%v texts=%q", open.Peek(), tt.Texts())
	}
	if info, ok = tt.AccessByRole(ui.RoleDisclosure, "高级设置"); !ok || !info.Expanded {
		t.Fatalf("accessible expanded state = %+v, ok=%v", info, ok)
	}

	if trailing, ok := tt.Find("3"); ok {
		tt.ClickAt(trailing.Center())
		tt.Frame()
	}
	if !open.Peek() {
		t.Fatal("clicking trailing slot toggled the disclosure")
	}

	if err := tt.Focus("高级设置"); err != nil {
		t.Fatalf("focus trigger: %v", err)
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if open.Peek() || tt.HasText("内部选项") {
		t.Fatalf("Space did not close: open=%v texts=%q", open.Peek(), tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !open.Peek() || !tt.HasText("内部选项") {
		t.Fatalf("Enter did not reopen: open=%v texts=%q", open.Peek(), tt.Texts())
	}
	assertReactiveClean(t, tt)
}

func TestHoldToConfirmQuickClickDoesNotConfirm(t *testing.T) {
	confirmed := ui.NewSignal(false)
	confirmations := 0
	tt := newHoldConfirmTester(t, "按住删除", "已删除", 500*time.Millisecond, kit.StatusDanger, confirmed, &confirmations)

	if err := tt.Click("按住删除"); err != nil {
		t.Fatalf("click hold button: %v", err)
	}
	tt.Frame()
	if confirmed.Peek() || confirmations != 0 {
		t.Fatalf("quick click confirmed: signal=%v confirmations=%d", confirmed.Peek(), confirmations)
	}
	if tt.HasText("已删除") {
		t.Fatalf("quick click showed done label: %q", tt.Texts())
	}
	if got := countColor(tt.Image(), asRGBA(design.Light().Danger)); got != 0 {
		t.Fatalf("quick click left %d danger fill pixels", got)
	}
	assertReactiveClean(t, tt)
}

func TestHoldToConfirmHoldCompletesDoneStateAndResets(t *testing.T) {
	confirmed := ui.NewSignal(false)
	confirmations := 0
	tt := newHoldConfirmTester(t, "按住发布", "已发布", 500*time.Millisecond, kit.StatusActive, confirmed, &confirmations)
	center := findCenter(t, tt, "按住发布")
	tt.Press(center, 0)
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if confirmed.Peek() || confirmations != 0 {
		t.Fatalf("hold confirmed early: signal=%v confirmations=%d", confirmed.Peek(), confirmations)
	}
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	if !confirmed.Peek() || confirmations != 1 {
		t.Fatalf("hold did not complete: signal=%v confirmations=%d", confirmed.Peek(), confirmations)
	}
	if !tt.HasText("已发布") || tt.HasText("按住发布") {
		t.Fatalf("done state texts = %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "已发布"); !ok {
		t.Fatalf("done state accessible label missing: %+v", tt.AccessAll())
	}
	if !slices.Contains(tt.Announcements(), "已发布") {
		t.Fatalf("done state was not announced: %q", tt.Announcements())
	}
	tt.Release(center)

	confirmed.Set(false)
	tt.Frame()
	if !tt.HasText("按住发布") || tt.HasText("已发布") {
		t.Fatalf("reset did not restore label: %q", tt.Texts())
	}
	tt.Press(center, 0)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if !confirmed.Peek() || confirmations != 2 {
		t.Fatalf("second hold after reset: signal=%v confirmations=%d", confirmed.Peek(), confirmations)
	}
	tt.Release(center)
	assertReactiveClean(t, tt)
}

func TestHoldToConfirmEarlyReleaseRewinds(t *testing.T) {
	confirmed := ui.NewSignal(false)
	confirmations := 0
	tt := newHoldConfirmTester(t, "按住清空", "已清空", 800*time.Millisecond, kit.StatusDanger, confirmed, &confirmations)
	center := findCenter(t, tt, "按住清空")
	danger := asRGBA(design.Light().Danger)
	tt.Press(center, 0)
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	if got := countColor(tt.Image(), danger); got < 10 {
		t.Fatalf("hold fill painted %d danger pixels, want at least 10", got)
	}

	tt.Release(center)
	if confirmed.Peek() {
		t.Fatal("early release confirmed")
	}
	tt.Advance(260 * time.Millisecond)
	tt.Frame()
	if got := countColor(tt.Image(), danger); got != 0 {
		t.Fatalf("rewind left %d danger pixels", got)
	}
	if confirmations != 0 {
		t.Fatalf("early release ran OnConfirm %d times", confirmations)
	}

	tt.Press(center, 0)
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	if !confirmed.Peek() || confirmations != 1 {
		t.Fatalf("hold after rewind did not complete: signal=%v confirmations=%d", confirmed.Peek(), confirmations)
	}
	tt.Release(center)
	assertReactiveClean(t, tt)
}

func TestHoldToConfirmKeyboardSpaceAndEnter(t *testing.T) {
	confirmed := ui.NewSignal(false)
	confirmations := 0
	tt := newHoldConfirmTester(t, "按住重置", "已重置", 400*time.Millisecond, kit.StatusWarning, confirmed, &confirmations)

	if err := tt.Focus("按住重置"); err != nil {
		t.Fatalf("focus hold button: %v", err)
	}
	tt.KeyPress(0, ui.KeySpace)
	tt.Advance(180 * time.Millisecond)
	tt.KeyRelease(0, ui.KeySpace)
	tt.Advance(260 * time.Millisecond)
	if confirmed.Peek() || confirmations != 0 {
		t.Fatalf("early Space release confirmed: signal=%v confirmations=%d", confirmed.Peek(), confirmations)
	}

	tt.KeyPress(0, ui.KeyEnter)
	tt.Advance(500 * time.Millisecond)
	tt.KeyRelease(0, ui.KeyEnter)
	if !confirmed.Peek() || confirmations != 1 {
		t.Fatalf("held Enter did not confirm: signal=%v confirmations=%d", confirmed.Peek(), confirmations)
	}

	confirmed.Set(false)
	tt.Frame()
	if err := tt.Focus("按住重置"); err != nil {
		t.Fatalf("refocus hold button: %v", err)
	}
	tt.KeyPress(0, ui.KeySpace)
	tt.Advance(500 * time.Millisecond)
	tt.KeyRelease(0, ui.KeySpace)
	if !confirmed.Peek() || confirmations != 2 {
		t.Fatalf("held Space did not confirm: signal=%v confirmations=%d", confirmed.Peek(), confirmations)
	}
	assertReactiveClean(t, tt)
}

func TestSplitPaneRendersPanesAndClampsDrag(t *testing.T) {
	ratio := ui.NewSignal(float32(0.3))
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(400), style.Height(200)).Children(func() {
			kit.SplitPane(ratio, func() {
				ui.Text("左侧")
			}, func() {
				ui.Text("右侧")
			}, kit.SplitPaneOptions{
				MinRatio:     0.2,
				MaxRatio:     0.8,
				DividerLabel: "调整左右",
			})
		})
	}, 400, 200)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("左侧") || !tt.HasText("右侧") {
		t.Fatalf("split panes missing: %q", tt.Texts())
	}
	info, ok := tt.AccessByRole(ui.RoleSplitter, "调整左右")
	if !ok {
		t.Fatalf("split divider missing: %+v", tt.AccessAll())
	}
	if math.Abs(info.Now-0.3) > 0.001 ||
		math.Abs(info.Min-0.2) > 0.001 ||
		math.Abs(info.Max-0.8) > 0.001 {
		t.Fatalf("divider range = min %.3f now %.3f max %.3f", info.Min, info.Now, info.Max)
	}

	divider, ok := tt.Find("调整左右")
	if !ok {
		t.Fatal("divider bounds not found")
	}
	beforeHover := tt.Image()
	if err := tt.Hover("调整左右"); err != nil {
		t.Fatalf("hover divider: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if diff := changedPixels(beforeHover, tt.Image()); diff == 0 {
		t.Fatal("divider did not highlight on hover")
	}
	tt.MoveTo(ui.Point{X: 1, Y: 1})
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	tt.Drag(divider.Center(), ui.Point{X: 395, Y: divider.Center().Y})
	assertRatio(t, ratio.Peek(), 0.8, "drag past max")
	divider, _ = tt.Find("调整左右")
	tt.Drag(divider.Center(), ui.Point{X: 0, Y: divider.Center().Y})
	assertRatio(t, ratio.Peek(), 0.2, "drag past min")
	if !tt.HasText("左侧") || !tt.HasText("右侧") {
		t.Fatalf("panes disappeared after drag: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}

func TestSplitPaneVerticalRendersAndClampsKeyboard(t *testing.T) {
	ratio := ui.NewSignal(float32(0.5))
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(200), style.Height(400)).Children(func() {
			kit.SplitPane(ratio, func() {
				ui.Text("上栏")
			}, func() {
				ui.Text("下栏")
			}, kit.SplitPaneOptions{
				Orientation:  kit.SplitVertical,
				MinRatio:     0.25,
				MaxRatio:     0.75,
				DividerLabel: "调整上下",
			})
		})
	}, 200, 400)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("上栏") || !tt.HasText("下栏") {
		t.Fatalf("vertical split panes missing: %q", tt.Texts())
	}
	if err := tt.Focus("调整上下"); err != nil {
		t.Fatalf("focus vertical divider: %v", err)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	assertRatio(t, ratio.Peek(), 0.75, "End")
	tt.Key(0, ui.KeyHome)
	tt.Frame()
	assertRatio(t, ratio.Peek(), 0.25, "Home")
	assertReactiveClean(t, tt)
}

func TestSegmentedTabsSwitchAndExposeCheckedState(t *testing.T) {
	selected := ui.NewSignal("write")
	items := []kit.TabItem[string]{
		{Value: "write", Label: "写作"},
		{Value: "read", Label: "阅读"},
		{Value: "review", Label: "回顾"},
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(
			kit.DeskStyle(ui.Current(), pageStyle),
			style.Padding(design.Space4),
			style.Gap(design.Space3),
		).Children(func() {
			kit.SegmentedTabs(selected, items, "视图")
			ui.Text(selected).Style(style.FontSize(design.TypeUISize))
		})
	}, 360, 120)
	t.Cleanup(tt.Close)
	tt.Frame()

	if _, ok := tt.AccessByRole(ui.RoleRadioGroup, "视图"); !ok {
		t.Fatalf("segmented group missing: %+v", tt.AccessAll())
	}
	assertTabChecked(t, tt, ui.RoleRadio, "写作", true)
	assertTabChecked(t, tt, ui.RoleRadio, "阅读", false)
	if err := tt.Click("阅读"); err != nil {
		t.Fatalf("click segment: %v", err)
	}
	tt.Frame()
	if selected.Peek() != "read" || !tt.HasText("read") {
		t.Fatalf("selected = %q, texts = %q", selected.Peek(), tt.Texts())
	}
	assertTabChecked(t, tt, ui.RoleRadio, "写作", false)
	assertTabChecked(t, tt, ui.RoleRadio, "阅读", true)

	if err := tt.Focus("阅读"); err != nil {
		t.Fatalf("focus segment: %v", err)
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if selected.Peek() != "review" || !tt.Focused("回顾") {
		t.Fatalf("Right: selected=%q focused=%v", selected.Peek(), tt.Focused("回顾"))
	}
	assertTabChecked(t, tt, ui.RoleRadio, "回顾", true)
	assertReactiveClean(t, tt)
}

func TestUnderlineTabsSwitchAndExposeSelectedState(t *testing.T) {
	selected := ui.NewSignal(1)
	items := []kit.TabItem[int]{
		{Value: 1, Label: "概览"},
		{Value: 2, Label: "世界书"},
		{Value: 3, Label: "人物卡"},
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(
			kit.DeskStyle(ui.Current(), pageStyle),
			style.Padding(design.Space4),
			style.Gap(design.Space3),
		).Children(func() {
			kit.UnderlineTabs(selected, items, "世界")
			ui.Textf("%d", selected)
		})
	}, 360, 140)
	t.Cleanup(tt.Close)
	tt.Frame()

	if _, ok := tt.AccessByRole(ui.RoleTabList, "世界"); !ok {
		t.Fatalf("tab list missing: %+v", tt.AccessAll())
	}
	assertTabSelected(t, tt, "概览", true)
	assertTabSelected(t, tt, "世界书", false)
	if got := countColor(tt.Image(), asRGBA(design.Light().Accent)); got < 10 {
		t.Fatalf("active underline painted %d accent pixels, want at least 10", got)
	}
	if err := tt.Click("世界书"); err != nil {
		t.Fatalf("click tab: %v", err)
	}
	tt.Frame()
	if selected.Peek() != 2 || !tt.HasText("2") {
		t.Fatalf("selected = %d, texts = %q", selected.Peek(), tt.Texts())
	}
	assertTabSelected(t, tt, "概览", false)
	assertTabSelected(t, tt, "世界书", true)
	accent := asRGBA(design.Light().Accent)
	oldTab, _ := tt.Find("概览")
	newTab, _ := tt.Find("世界书")
	if got := countRectColor(tt.Image(), oldTab, accent); got != 0 {
		t.Fatalf("old tab kept %d underline pixels", got)
	}
	if got := countRectColor(tt.Image(), newTab, accent); got < 10 {
		t.Fatalf("new tab underline covers %d accent pixels, want at least 10", got)
	}

	if err := tt.Focus("世界书"); err != nil {
		t.Fatalf("focus tab: %v", err)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	if selected.Peek() != 3 || !tt.Focused("人物卡") {
		t.Fatalf("End: selected=%d focused=%v", selected.Peek(), tt.Focused("人物卡"))
	}
	assertTabSelected(t, tt, "人物卡", true)
	assertReactiveClean(t, tt)
}

func assertTabChecked(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string, want bool) {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("role %v %q missing from accessibility tree", role, name)
	}
	if info.Checked != want {
		t.Fatalf("%q checked = %v, want %v", name, info.Checked, want)
	}
}

func assertTabSelected(t *testing.T, tt *ui.Tester, name string, want bool) {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleTab, name)
	if !ok {
		t.Fatalf("tab %q missing from accessibility tree", name)
	}
	if info.Selected != want {
		t.Fatalf("%q selected = %v, want %v", name, info.Selected, want)
	}
}

func countRectColor(img *image.RGBA, r ui.Rect, want color.RGBA) int {
	bounds := img.Bounds()
	x0 := max(int(r.X), bounds.Min.X)
	y0 := max(int(r.Y), bounds.Min.Y)
	x1 := min(int(r.X+r.W), bounds.Max.X)
	y1 := min(int(r.Y+r.H), bounds.Max.Y)
	count := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if img.RGBAAt(x, y) == want {
				count++
			}
		}
	}
	return count
}
