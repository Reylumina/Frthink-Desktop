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
	if a.router.Path() != "/settings" || a.settingsTabSignal().Peek() != settingsTabAppearance {
		t.Fatalf("appearance section = %q tab %d", a.router.Path(), a.settingsTabSignal().Peek())
	}
	if !tt.HasText("明暗外观") {
		t.Fatalf("appearance body is missing: %v", tt.Texts())
	}
	if !tt.Focused("外观与交互") {
		t.Fatalf("the clicked rail row lost the focus")
	}
}

// The legacy deep links still open their section through the path fallback.
func TestSettingsDeepLinksStillSelectTheirSection(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/storage")
	settlePage(tt)
	if a.currentSettingsTab() != settingsTabStorage {
		t.Fatalf("storage deep link selected tab %d", a.currentSettingsTab())
	}
	if !tt.HasText("累计消耗") {
		t.Fatalf("storage body is missing: %v", tt.Texts())
	}
}
