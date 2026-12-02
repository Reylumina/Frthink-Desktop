package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestCustomProviderPickers(t *testing.T) {
	a := newTestApp(t)
	custom := models.NewProviderSetting(models.ProviderOpenAICompatible)
	a.settings.Providers = append(a.settings.Providers, custom)
	a.settingsProvider = len(a.settings.Providers) - 1

	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/settings")
	settlePage(tt)

	for _, want := range []string{"服务端点", "接口协议"} {
		if !tt.HasText(want) {
			t.Fatalf("settings page is missing %q: %q", want, tt.Texts())
		}
	}
}
