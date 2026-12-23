package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Choosing a distillation backend persists the choice and refreshes the note
// that explains the offline fallback, without a post-render side effect.
func TestPCCoreBackendSelectUpdatesSetting(t *testing.T) {
	previous := settingsSaveDelay
	settingsSaveDelay = time.Millisecond
	t.Cleanup(func() { settingsSaveDelay = previous })

	a := newTestApp(t)
	a.router.Replace("/settings")
	// The providers settings page is long; a tall window keeps the PC Core
	// card on screen so the dropdown is clickable.
	tt := ui.NewTester(a.View, 1280, 2200)
	t.Cleanup(tt.Close)
	settlePage(tt)

	if err := tt.Click("在线蒸馏（当前模型）"); err != nil {
		t.Fatal(err)
	}
	settlePage(tt)
	if err := tt.Click("本地 PC Core 服务"); err != nil {
		t.Fatal(err)
	}
	settlePage(tt)

	if got := a.settings.HeavyDistillationBackend; got != "pc_core" {
		t.Fatalf("HeavyDistillationBackend = %q, want pc_core", got)
	}
	if !tt.HasText("本地服务未运行，重型蒸馏将回退在线模式。") {
		t.Fatalf("fallback note missing after selecting pc_core: %q", tt.Texts())
	}
	waitFor(t, "the backend choice to persist", func() bool {
		tt.Frame()
		settings, err := a.store.LoadSettings()
		return err == nil && settings.HeavyDistillationBackend == "pc_core"
	})

	if err := tt.Click("本地 PC Core 服务"); err != nil {
		t.Fatal(err)
	}
	settlePage(tt)
	if err := tt.Click("在线蒸馏（当前模型）"); err != nil {
		t.Fatal(err)
	}
	settlePage(tt)
	if got := a.settings.HeavyDistillationBackend; got != "online" {
		t.Fatalf("HeavyDistillationBackend = %q, want online", got)
	}
	if tt.HasText("本地服务未运行，重型蒸馏将回退在线模式。") {
		t.Fatalf("fallback note stayed after selecting online: %q", tt.Texts())
	}
}

// Choosing a retention window persists the interval through the select's
// change callback instead of a read-back after render.
func TestTrashRetentionSelectUpdatesSetting(t *testing.T) {
	previous := settingsSaveDelay
	settingsSaveDelay = time.Millisecond
	t.Cleanup(func() { settingsSaveDelay = previous })

	a := newTestApp(t)
	a.applySettingsTab(settingsTabArchive)
	a.router.Replace("/settings")
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	settlePage(tt)

	trigger := ""
	for _, option := range trashRetentionChoices {
		if option.days == a.settings.TrashRetentionDays {
			trigger = option.label
		}
	}
	if trigger == "" {
		t.Fatalf("no retention label for %d days", a.settings.TrashRetentionDays)
	}
	if err := tt.Click(trigger); err != nil {
		t.Fatal(err)
	}
	settlePage(tt)
	if err := tt.Click("保留 7 天"); err != nil {
		t.Fatal(err)
	}
	settlePage(tt)

	if got := a.settings.TrashRetentionDays; got != 7 {
		t.Fatalf("TrashRetentionDays = %d, want 7", got)
	}
	if !tt.HasText("保留 7 天") {
		t.Fatalf("retention trigger did not follow the choice: %q", tt.Texts())
	}
	waitFor(t, "the retention window to persist", func() bool {
		tt.Frame()
		settings, err := a.store.LoadSettings()
		return err == nil && settings.TrashRetentionDays == 7
	})
}
