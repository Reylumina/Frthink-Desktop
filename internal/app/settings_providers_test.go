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

func TestProviderPlaceholdersMatchSelectedProvider(t *testing.T) {
	a := newTestApp(t)
	anthropic := models.NewProviderSetting(models.ProviderAnthropic)
	anthropic.BaseURL = ""
	anthropic.Model = ""
	a.settings.Providers = []models.ProviderSetting{anthropic}
	a.settingsProvider = 0

	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/settings")
	settlePage(tt)

	if tt.HasText("https://api.deepseek.com") || tt.HasText("deepseek-flash") {
		t.Fatalf("claude provider still displays hardcoded DeepSeek placeholder: %q", tt.Texts())
	}
}
