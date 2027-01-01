package kit_test

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

type baselinePrimaryButtonCase struct {
	name   string
	label  string
	height float32
}

func TestBaselinePrimaryButtonHeight(t *testing.T) {
	cases := []baselinePrimaryButtonCase{
		{name: "standard", label: "保存", height: 32},
		{name: "large", label: "继续", height: 48},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testBaselinePrimaryButtonCase(t, tc)
		})
	}
}

func testBaselinePrimaryButtonCase(t *testing.T, tc baselinePrimaryButtonCase) {
	t.Helper()
	clicks := 0
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Padding(8)).Children(func() {
			kit.PrimaryButtonHeight(tc.label, tc.height).OnClick(func() {
				clicks++
			})
		})
	}, 220, 100)
	t.Cleanup(tt.Close)
	t.Cleanup(func() { assertBaselineNoUntrackedReads(t, tt) })
	tt.Frame()

	info, ok := tt.AccessByRole(ui.RoleButton, tc.label)
	if !ok {
		t.Fatalf("button %q missing from accessibility tree: %+v", tc.label, tt.AccessAll())
	}
	if info.Bounds.H != tc.height {
		t.Fatalf("button height = %v, want %v", info.Bounds.H, tc.height)
	}
	if info.Disabled {
		t.Fatalf("button %q is disabled", tc.label)
	}
	if err := tt.Click(tc.label); err != nil {
		t.Fatalf("click %q: %v", tc.label, err)
	}
	tt.Frame()
	if clicks != 1 {
		t.Fatalf("click count = %d, want 1", clicks)
	}
}

type baselineStylePopoverCase struct {
	name    string
	width   float32
	padding float32
}

func TestBaselineStylePopoverGeometry(t *testing.T) {
	cases := []baselineStylePopoverCase{
		{name: "compact", width: 180, padding: 6},
		{name: "roomy", width: 260, padding: 16},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testBaselineStylePopoverCase(t, tc)
		})
	}
}

func testBaselineStylePopoverCase(t *testing.T, tc baselineStylePopoverCase) {
	t.Helper()
	tt := ui.NewTester(func() {
		kit.StylePopover(
			ui.Column().Label("弹出面板").Children(func() {
				ui.Box().Label("面板内容").Style(style.Width(20), style.Height(20))
			}),
			tc.width,
			tc.padding,
		)
	}, 320, 180)
	t.Cleanup(tt.Close)
	t.Cleanup(func() { assertBaselineNoUntrackedReads(t, tt) })
	tt.Frame()

	panel, ok := tt.Find("弹出面板")
	if !ok {
		t.Fatalf("popover panel missing: %q", tt.Texts())
	}
	if panel.W != tc.width {
		t.Fatalf("panel width = %v, want %v", panel.W, tc.width)
	}
	content, ok := tt.Find("面板内容")
	if !ok {
		t.Fatalf("popover content missing: %q", tt.Texts())
	}
	if got, want := content.X-panel.X, tc.padding; got != want {
		t.Fatalf("horizontal inset = %v, want %v", got, want)
	}
	if got, want := content.Y-panel.Y, 6+tc.padding; got != want {
		t.Fatalf("vertical inset = %v, want %v", got, want)
	}
}

func assertBaselineNoUntrackedReads(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Errorf("view body read signals outside bindings: %v", reads)
	}
}
