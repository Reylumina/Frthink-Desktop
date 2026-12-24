package kit_test

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

type moreMenuHarness struct {
	overflow     *ui.Signal[string]
	rev          *ui.Signal[int]
	chosen       []string
	seenOverflow []string
	remake       bool
	onChosen     func()
	onPress      func()
}

func newMoreMenuHarness(remakeOnOverflow bool) *moreMenuHarness {
	return &moreMenuHarness{
		overflow: ui.NewSignal(""),
		rev:      ui.NewSignal(0),
		remake:   remakeOnOverflow,
	}
}

func (h *moreMenuHarness) view() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Gap(10), style.Align(style.Start)).Children(func() {
		ui.Dynamic(func() {
			if h.remake {
				_ = h.overflow.Get()
			}
			_ = h.rev.Get()
			h.buttons()
		})
	})
}

func (h *moreMenuHarness) buttons() {
	ui.Row().Style(style.Width(240), style.Height(40), style.Gap(10)).Children(func() {
		for _, k := range []string{"a", "b"} {
			key := k
			ui.Box().Style(style.Width(40), style.Height(32)).Children(func() {
				trigger := kit.MoreMenuButton(h.overflow, key, "menu-"+key, func(m *kit.PopMenu) {
					m.Item("item-"+key, func() {
						h.chosen = append(h.chosen, key)
						h.seenOverflow = append(h.seenOverflow, h.overflow.Peek())
						if h.onChosen != nil {
							h.onChosen()
						}
					})
				})
				if h.onPress != nil {
					trigger.OnPointer(func(ev ui.PointerEvent) {
						if ev.Kind == ui.PointerPress {
							h.onPress()
						}
					})
				}
			})
		}
	})
}

func TestMoreMenuSwitchBetweenSiblings(t *testing.T) {
	h := newMoreMenuHarness(true)
	tt := ui.NewTester(h.view, 400, 300)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("menu-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("item-a") || tt.HasText("item-b") {
		t.Fatalf("open a: texts %q", tt.Texts())
	}

	if err := tt.Click("menu-b"); err != nil {
		t.Fatalf("switch to b: %v", err)
	}
	tt.Frame()
	if tt.HasText("item-a") || !tt.HasText("item-b") {
		t.Fatalf("switch to b left texts %q (overflow %q)", tt.Texts(), h.overflow.Peek())
	}
	if got := h.overflow.Peek(); got != "b" {
		t.Fatalf("overflow after switch = %q, want b", got)
	}

	if err := tt.Click("menu-a"); err != nil {
		t.Fatalf("switch back to a: %v", err)
	}
	tt.Frame()
	if !tt.HasText("item-a") || tt.HasText("item-b") {
		t.Fatalf("switch back to a: texts %q overflow %q", tt.Texts(), h.overflow.Peek())
	}
	if err := tt.Click("menu-a"); err != nil {
		t.Fatalf("close a from its trigger: %v", err)
	}
	tt.Frame()
	if tt.HasText("item-a") || h.overflow.Peek() != "" {
		t.Fatalf("second press on a: texts %q overflow %q", tt.Texts(), h.overflow.Peek())
	}
	assertReactiveClean(t, tt)
}

func TestMoreMenuClosesOnItem(t *testing.T) {
	h := newMoreMenuHarness(true)
	tt := ui.NewTester(h.view, 400, 300)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("menu-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("item-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("item-a") || h.overflow.Peek() != "" {
		t.Fatalf("after item click: texts %q overflow %q", tt.Texts(), h.overflow.Peek())
	}
	if !slices.Equal(h.chosen, []string{"a"}) {
		t.Fatalf("chosen = %q", h.chosen)
	}
	if !slices.Equal(h.seenOverflow, []string{""}) {
		t.Fatalf("overflow seen by the item callback = %q, want empty", h.seenOverflow)
	}
}

func TestMoreMenuStaysClosedWhenParentRebuildsInSameBatch(t *testing.T) {
	h := newMoreMenuHarness(false)
	h.onChosen = func() { h.rev.Set(h.rev.Peek() + 1) }
	tt := ui.NewTester(h.view, 400, 300)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("menu-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("item-a") {
		t.Fatalf("menu did not open: %q", tt.Texts())
	}
	if err := tt.Click("item-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if tt.HasText("item-a") || h.overflow.Peek() != "" {
		t.Fatalf("parent rebuild reopened menu: texts %q overflow %q", tt.Texts(), h.overflow.Peek())
	}
}

func TestMoreMenuOpenSurvivesSameBatchParentRebuild(t *testing.T) {
	h := newMoreMenuHarness(false)
	h.onPress = func() { h.rev.Set(h.rev.Peek() + 1) }
	tt := ui.NewTester(h.view, 400, 300)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("menu-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("item-a") || h.overflow.Peek() != "a" {
		t.Fatalf("open a with rebuild: texts %q overflow %q", tt.Texts(), h.overflow.Peek())
	}
}

func TestMoreMenuSwitchSurvivesSameBatchParentRebuild(t *testing.T) {
	h := newMoreMenuHarness(false)
	tt := ui.NewTester(h.view, 400, 300)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("menu-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("item-a") {
		t.Fatalf("menu a did not open: %q", tt.Texts())
	}
	h.onPress = func() { h.rev.Set(h.rev.Peek() + 1) }
	if err := tt.Click("menu-b"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("item-a") || !tt.HasText("item-b") {
		t.Fatalf("switch to b with rebuild: texts %q overflow %q", tt.Texts(), h.overflow.Peek())
	}
	if got := h.overflow.Peek(); got != "b" {
		t.Fatalf("overflow after guarded switch = %q, want b", got)
	}
}

func TestMoreMenuClosesOnEscapeAndOutside(t *testing.T) {
	for _, mode := range []string{"escape", "outside"} {
		t.Run(mode, func(t *testing.T) {
			h := newMoreMenuHarness(true)
			tt := ui.NewTester(h.view, 400, 300)
			t.Cleanup(tt.Close)
			tt.Frame()

			if err := tt.Click("menu-a"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if !tt.HasText("item-a") {
				t.Fatalf("menu did not open: %q", tt.Texts())
			}
			if mode == "escape" {
				tt.Key(0, ui.KeyEscape)
			} else {
				tt.ClickAt(ui.Point{X: 380, Y: 280})
			}
			tt.Frame()
			if tt.HasText("item-a") || h.overflow.Peek() != "" {
				t.Fatalf("after %s: texts %q overflow %q", mode, tt.Texts(), h.overflow.Peek())
			}
		})
	}
}

func TestMoreMenuSurvivesParentRebuild(t *testing.T) {
	h := newMoreMenuHarness(false)
	tt := ui.NewTester(h.view, 400, 300)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("menu-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("item-a") {
		t.Fatalf("menu did not open: %q", tt.Texts())
	}
	h.rev.Set(1)
	tt.Frame()
	if !tt.HasText("item-a") || h.overflow.Peek() != "a" {
		t.Fatalf("rebuild while open: texts %q overflow %q", tt.Texts(), h.overflow.Peek())
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	h.rev.Set(2)
	tt.Frame()
	if tt.HasText("item-a") || h.overflow.Peek() != "" {
		t.Fatalf("rebuild after close reopened: texts %q overflow %q", tt.Texts(), h.overflow.Peek())
	}
}

func TestMoreMenuClosesWhenOverflowKeyIsClearedExternally(t *testing.T) {
	h := newMoreMenuHarness(false)
	tt := ui.NewTester(h.view, 400, 300)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("menu-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("item-a") {
		t.Fatalf("menu did not open: %q", tt.Texts())
	}
	h.overflow.Set("")
	tt.Frame()
	if tt.HasText("item-a") {
		t.Fatalf("menu stayed open after overflow key cleared: %q", tt.Texts())
	}
}

func TestMoreMenuUnmountClearsOverflowKey(t *testing.T) {
	overflow := ui.NewSignal("")
	shown := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Show(shown, func() {
			ui.Box().Style(style.Width(40), style.Height(32)).Children(func() {
				kit.MoreMenuButton(overflow, "a", "menu-a", func(m *kit.PopMenu) {
					m.Item("item-a", func() {})
				})
			})
		})
	}, 400, 300)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("menu-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("item-a") || overflow.Peek() != "a" {
		t.Fatalf("open menu: texts %q overflow %q", tt.Texts(), overflow.Peek())
	}
	shown.Set(false)
	tt.Frame()
	tt.Frame()
	if tt.HasText("item-a") || overflow.Peek() != "" {
		t.Fatalf("unmounted menu: texts %q overflow %q", tt.Texts(), overflow.Peek())
	}
}

func TestStylePopoverKeepsSymmetricGapWhenFlipped(t *testing.T) {
	for _, flipped := range []bool{false, true} {
		name := "below"
		if flipped {
			name = "above"
		}
		t.Run(name, func(t *testing.T) {
			open := ui.NewSignal(false)
			tt := ui.NewTester(func() {
				ui.Column().Style(
					style.Width(style.Fill),
					style.Height(style.Fill),
					style.Padding(20),
					style.Justify(style.Start),
				).Children(func() {
					if flipped {
						ui.Spacer().Style(style.Grow(1))
					}
					anchor := ui.Button("anchor").Style(style.Width(60), style.Height(24))
					kit.PopoverBase(anchor, open, func(panel ui.Element) {
						kit.StylePopover(panel, 132, 8).Children(func() {
							ui.Text("菜单项")
						})
					})
				})
			}, 400, 300)
			t.Cleanup(tt.Close)
			tt.Frame()
			open.Set(true)
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			tt.Frame()

			anchor, ok := tt.Find("anchor")
			if !ok {
				t.Fatalf("anchor not found: %q", tt.Texts())
			}
			content, ok := tt.Find("菜单项")
			if !ok {
				t.Fatalf("popover content not found: %q", tt.Texts())
			}
			var gap float32
			if flipped {
				if content.Y+content.H+8 > anchor.Y-6 {
					t.Fatalf("popover did not flip above: anchor %+v content %+v", anchor, content)
				}
				gap = anchor.Y - (content.Y + content.H + 8)
			} else {
				if content.Y-8 < anchor.Y+anchor.H {
					t.Fatalf("popover did not open below: anchor %+v content %+v", anchor, content)
				}
				gap = content.Y - 8 - (anchor.Y + anchor.H)
			}
			if gap != 6 {
				t.Fatalf("%s gap = %.1f DIP, want 6 DIP of symmetric margin", name, gap)
			}
			img := tt.Image()
			faceY := int(content.Y + content.H/2)
			gapY := int(anchor.Y + anchor.H + 3)
			if flipped {
				gapY = int(anchor.Y - 3)
			}
			if img.RGBAAt(100, gapY) == img.RGBAAt(100, faceY) {
				t.Fatalf("%s gap pixel at y=%d matches the sheet at y=%d; the face fills the clearance", name, gapY, faceY)
			}
			assertReactiveClean(t, tt)
		})
	}
}
