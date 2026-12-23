package kit_test

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
)

func TestSwitchSignalAndLegacyWrapper(t *testing.T) {
	sig := ui.NewSignal(false)
	legacy := false
	var changes []bool
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Padding(12), style.Gap(8), style.Align(style.Start)).Children(func() {
			kit.SwitchSignal(sig, "自动保存", func(v bool) { changes = append(changes, v) })
			kit.Switch(&legacy, "旧开关")
		})
	}, 240, 120)
	t.Cleanup(tt.Close)
	tt.Frame()

	info, ok := tt.AccessByRole(ui.RoleSwitch, "自动保存")
	if !ok || info.Checked {
		t.Fatalf("initial switch = %+v, %v", info, ok)
	}
	if err := tt.Click("自动保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !sig.Peek() || len(changes) != 1 || !changes[0] || !tt.Checked("自动保存") {
		t.Fatalf("after click: signal=%v changes=%v checked=%v", sig.Peek(), changes, tt.Checked("自动保存"))
	}

	if err := tt.Focus("自动保存"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if sig.Peek() || len(changes) != 2 || changes[1] || tt.Checked("自动保存") {
		t.Fatalf("after Space: signal=%v changes=%v checked=%v", sig.Peek(), changes, tt.Checked("自动保存"))
	}

	sig.Set(true)
	tt.Frame()
	if len(changes) != 2 || !tt.Checked("自动保存") {
		t.Fatalf("external signal write: changes=%v checked=%v", changes, tt.Checked("自动保存"))
	}

	if err := tt.Click("旧开关"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !legacy || !tt.Checked("旧开关") {
		t.Fatalf("legacy switch = %v, checked=%v", legacy, tt.Checked("旧开关"))
	}
	assertReactiveClean(t, tt)
}

func TestCheckboxSignalAndLegacyWrapper(t *testing.T) {
	sig := ui.NewSignal(true)
	legacy := false
	var changes []bool
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Padding(12), style.Gap(8), style.Align(style.Start)).Children(func() {
			kit.CheckboxSignal(sig, "同意条款", func(v bool) { changes = append(changes, v) })
			kit.Checkbox(&legacy, "旧复选框")
		})
	}, 240, 120)
	t.Cleanup(tt.Close)
	tt.Frame()

	info, ok := tt.AccessByRole(ui.RoleCheckBox, "同意条款")
	if !ok || !info.Checked {
		t.Fatalf("initial checkbox = %+v, %v", info, ok)
	}
	if err := tt.Click("同意条款"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if sig.Peek() || len(changes) != 1 || changes[0] || tt.Checked("同意条款") {
		t.Fatalf("after click: signal=%v changes=%v checked=%v", sig.Peek(), changes, tt.Checked("同意条款"))
	}

	if err := tt.Focus("同意条款"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !sig.Peek() || len(changes) != 2 || !changes[1] || !tt.Checked("同意条款") {
		t.Fatalf("after Enter: signal=%v changes=%v checked=%v", sig.Peek(), changes, tt.Checked("同意条款"))
	}

	sig.Set(false)
	tt.Frame()
	if len(changes) != 2 || tt.Checked("同意条款") {
		t.Fatalf("external signal write: changes=%v checked=%v", changes, tt.Checked("同意条款"))
	}

	if err := tt.Click("旧复选框"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !legacy || !tt.Checked("旧复选框") {
		t.Fatalf("legacy checkbox = %v, checked=%v", legacy, tt.Checked("旧复选框"))
	}
	assertReactiveClean(t, tt)
}
