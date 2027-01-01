package settingsview

import (
	"math"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

type baselineSwitchCase struct {
	name    string
	initial bool
}

func TestBaselineSwitchStatesAndInput(t *testing.T) {
	cases := []baselineSwitchCase{
		{name: "off", initial: false},
		{name: "on", initial: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testBaselineSwitchCase(t, tc)
		})
	}
}

func testBaselineSwitchCase(t *testing.T, tc baselineSwitchCase) {
	t.Helper()
	on := tc.initial
	changes := 0
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Padding(12)).Children(func() {
			Switch(&on, "自动保存", func() {
				changes++
			})
		})
	}, 320, 120)
	t.Cleanup(tt.Close)
	t.Cleanup(func() { assertBaselineNoUntrackedReads(t, tt) })
	tt.Frame()

	assertBaselineSwitchInitial(t, tt, tc.initial)
	testBaselineSwitchClick(t, tt, &on, &changes, tc.initial)
	testBaselineSwitchSpace(t, tt, &on, &changes, tc.initial)
}

func assertBaselineSwitchInitial(t *testing.T, tt *ui.Tester, initial bool) {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleSwitch, "自动保存")
	if !ok {
		t.Fatalf("switch missing from accessibility tree: %+v", tt.AccessAll())
	}
	if info.Checked != initial {
		t.Fatalf("initial checked = %v, want %v", info.Checked, initial)
	}
	if info.Bounds.H != design.ControlHeightComfort {
		t.Fatalf("switch row height = %v, want %v", info.Bounds.H, design.ControlHeightComfort)
	}
}

func testBaselineSwitchClick(t *testing.T, tt *ui.Tester, on *bool, changes *int, initial bool) {
	t.Helper()
	if err := tt.Click("自动保存"); err != nil {
		t.Fatalf("click switch: %v", err)
	}
	tt.Frame()
	if *on == initial || *changes != 1 || tt.Checked("自动保存") == initial {
		t.Fatalf("after click: value=%v changes=%d checked=%v",
			*on, *changes, tt.Checked("自动保存"))
	}
}

func testBaselineSwitchSpace(t *testing.T, tt *ui.Tester, on *bool, changes *int, initial bool) {
	t.Helper()
	if err := tt.Focus("自动保存"); err != nil {
		t.Fatalf("focus switch: %v", err)
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if *on != initial || *changes != 2 || tt.Checked("自动保存") != initial {
		t.Fatalf("after Space: value=%v changes=%d checked=%v",
			*on, *changes, tt.Checked("自动保存"))
	}
}

func TestBaselineNotchSliderSignalAccessibility(t *testing.T) {
	cases := []struct {
		name         string
		lo, hi, step float64
		initial      float64
	}{
		{name: "body size", lo: 12, hi: 24, step: 1, initial: 17},
		{name: "line height", lo: 1.2, hi: 2.2, step: 0.1, initial: 1.7},
		{name: "centered", lo: -10, hi: 10, step: 5, initial: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sig := ui.NewSignal(tc.initial)
			tt := ui.NewTester(func() {
				ui.Column().Style(style.Width(260), style.Padding(12)).Children(func() {
					NotchSliderSignal(sig, tc.lo, tc.hi, tc.step)
				})
			}, 320, 100)
			t.Cleanup(tt.Close)
			t.Cleanup(func() { assertBaselineNoUntrackedReads(t, tt) })
			tt.Frame()

			info := baselineSlider(t, tt)
			if math.Abs(info.Min-tc.lo) > 1e-9 ||
				math.Abs(info.Max-tc.hi) > 1e-9 ||
				math.Abs(info.Now-tc.initial) > 1e-9 ||
				math.Abs(info.Step-tc.step) > 1e-9 {
				t.Fatalf("slider range = min %v now %v max %v step %v, want min %v now %v max %v step %v",
					info.Min, info.Now, info.Max, info.Step,
					tc.lo, tc.initial, tc.hi, tc.step)
			}
			if info.Bounds.H != 36 {
				t.Fatalf("slider height = %v, want 36", info.Bounds.H)
			}
		})
	}
}

func TestBaselineNotchSliderSignalInteraction(t *testing.T) {
	sig := ui.NewSignal(0.0)
	changes := 0
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(260), style.Padding(12)).Children(func() {
			NotchSliderSignal(sig, 0, 10, 1, func() {
				changes++
			})
		})
	}, 320, 100)
	t.Cleanup(tt.Close)
	t.Cleanup(func() { assertBaselineNoUntrackedReads(t, tt) })
	tt.Frame()

	info := baselineSlider(t, tt)
	tt.ClickAt(info.Bounds.Center())
	tt.Frame()
	if changes != 1 {
		t.Fatalf("click callback count = %d, want 1", changes)
	}

	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	if sig.Peek() != 10 || changes != 2 {
		t.Fatalf("End produced value=%v changes=%d, want 10 and 2", sig.Peek(), changes)
	}
	tt.Key(0, ui.KeyHome)
	tt.Frame()
	if sig.Peek() != 0 || changes != 3 {
		t.Fatalf("Home produced value=%v changes=%d, want 0 and 3", sig.Peek(), changes)
	}

	sig.Set(6)
	tt.Frame()
	if info = baselineSlider(t, tt); info.Now != 6 {
		t.Fatalf("external signal value = %v, want 6", info.Now)
	}
	if changes != 3 {
		t.Fatalf("external signal write fired callback: changes=%d", changes)
	}
}

func baselineSlider(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleSlider {
			return info
		}
	}
	t.Fatalf("slider missing from accessibility tree: %+v", tt.AccessAll())
	return ui.AccessInfo{}
}

func assertBaselineNoUntrackedReads(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Errorf("view body read signals outside bindings: %v", reads)
	}
}
