package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The six sections share one route. Switching one keeps the rail, header and
// footer mounted, so the rail row keeps the focus instead of the page group
// and the whole settings surface does not cross-dissolve.
func TestSettingsTabsKeepTheRailMounted(t *testing.T) {
	a := newTestApp(t)
	a.ShowSettings()
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	if err := tt.Click("外观与交互"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.router.Path() != "/settings" || a.settingsCtrl.currentSettingsTab() != settingsTabAppearance {
		t.Fatalf("appearance section = %q tab %d", a.router.Path(), a.settingsCtrl.currentSettingsTab())
	}
	if !tt.HasText("明暗外观") {
		t.Fatalf("appearance body is missing: %v", tt.Texts())
	}
	if !tt.Focused("外观与交互") {
		t.Fatalf("the clicked rail row lost the focus")
	}
}

// Canonical settings query links open their section directly.
func TestSettingsDeepLinksStillSelectTheirSection(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace(settingsRoute(settingsTabStorage))
	settlePage(tt)
	if a.settingsCtrl.currentSettingsTab() != settingsTabStorage {
		t.Fatalf("storage deep link selected tab %d", a.settingsCtrl.currentSettingsTab())
	}
	if !tt.HasText("累计消耗") {
		t.Fatalf("storage body is missing: %v", tt.Texts())
	}
}

func TestSettingsNav(t *testing.T) {
	a := newTestApp(t)
	for _, path := range []string{
		"/settings", settingsRoute(settingsTabAppearance), settingsRoute(settingsTabWriting),
		"/materials/skills", "/materials/corpus", "/materials/rules", "/materials/worldbuild",
		"/materials/prompts", settingsRoute(settingsTabArchive), settingsRoute(settingsTabStorage),
		settingsRoute(settingsTabAbout),
	} {
		a.router.Replace(path)
		if !a.navActive("/settings") {
			t.Errorf("navActive(/settings) is false on %s", path)
		}
	}
}
