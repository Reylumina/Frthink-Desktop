package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestCustomProviderPickersAndNarrativeSyncAction(t *testing.T) {
	a := newTestApp(t)
	custom := models.NewProviderSetting(models.ProviderOpenAICompatible)
	a.settings.Providers = append(a.settings.Providers, custom)
	a.settingsProvider = len(a.settings.Providers) - 1

	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/settings")
	settlePage(tt)

	for _, want := range []string{"服务端点", "接口协议", "设为世界同步"} {
		if !tt.HasText(want) {
			t.Fatalf("settings page is missing %q: %q", want, tt.Texts())
		}
	}

	if err := tt.Click("设为世界同步"); err != nil {
		t.Fatal(err)
	}
	settlePage(tt)
	if a.settings.NarrativeSyncProviderID != custom.ID {
		t.Fatalf("NarrativeSyncProviderID = %q, want %q", a.settings.NarrativeSyncProviderID, custom.ID)
	}
	if got := a.narrativeSyncProvider(); got == nil || got.ID != custom.ID {
		t.Fatalf("narrativeSyncProvider = %v, want %q", got, custom.ID)
	}
}
