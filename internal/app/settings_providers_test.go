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

func TestPresetsByProtocol(t *testing.T) {
	anth := models.OpenAICompatiblePresetsFor(models.WireAnthropicMessages)
	for _, p := range anth {
		if p == models.PresetOpenAI || p == models.PresetGrok || p == models.PresetHunyuan {
			t.Fatalf("unexpected preset %q under Anthropic protocol", p)
		}
	}
	resp := models.OpenAICompatiblePresetsFor(models.WireResponses)
	for _, p := range resp {
		if p == models.PresetKimi || p == models.PresetZai || p == models.PresetHunyuan {
			t.Fatalf("unexpected preset %q under Responses protocol", p)
		}
	}
	if !models.PresetGrok.SupportsWireProtocol(models.WireResponses) ||
		!models.PresetCommandCode.SupportsWireProtocol(models.WireResponses) ||
		!models.PresetOpenDesign.SupportsWireProtocol(models.WireResponses) ||
		!models.PresetCommandCode.SupportsWireProtocol(models.WireAnthropicMessages) ||
		!models.PresetOpenDesign.SupportsWireProtocol(models.WireAnthropicMessages) ||
		!models.PresetZai.SupportsWireProtocol(models.WireAnthropicMessages) {
		t.Fatal("expected Grok/CommandCode/OpenDesign Responses and CommandCode/OpenDesign/Zai Anthropic support")
	}
	if got := models.PresetCommandCode.DefaultBaseURL(); got != "https://api.commandcode.ai/provider/v1" {
		t.Fatalf("Command Code default baseURL = %q", got)
	}
}

func TestAddAndDeleteProvider(t *testing.T) {
	a := newTestApp(t)
	initial := len(a.settings.Providers)
	a.addProviderKind("Gemini")
	if len(a.settings.Providers) != initial+1 {
		t.Fatalf("providers after add = %d, want %d", len(a.settings.Providers), initial+1)
	}

	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/settings")
	settlePage(tt)

	if err := tt.Click("删除"); err != nil {
		t.Fatalf("click delete provider: %v", err)
	}
	tt.Frame()
	if len(a.settings.Providers) != initial {
		t.Fatalf("providers after delete = %d, want %d", len(a.settings.Providers), initial)
	}
}

func TestSelectingAProviderMakesItCurrent(t *testing.T) {
	a := newTestApp(t)
	a.settings.Providers = []models.ProviderSetting{
		models.NewProviderSetting(models.ProviderDeepSeek),
		models.NewProviderSetting(models.ProviderAnthropic),
	}
	a.settings.ActiveProviderID = a.settings.Providers[0].ID

	a.selectProvider(1)
	if a.settings.ActiveProviderID != a.settings.Providers[1].ID {
		t.Fatalf("active provider = %q, want %q", a.settings.ActiveProviderID, a.settings.Providers[1].ID)
	}

	// A disabled service is edited in place and does not take over the writer.
	a.settings.Providers[0].Enabled = false
	a.selectProvider(0)
	if a.settings.ActiveProviderID != a.settings.Providers[1].ID {
		t.Fatalf("a disabled provider became current: %q", a.settings.ActiveProviderID)
	}
}

func TestOutputTokenLabelUsesBinaryK(t *testing.T) {
	if got := formatOutputTokens(2048); got != "2K" {
		t.Fatalf("2048 = %q", got)
	}
	if got := formatOutputTokens(32768); got != "32K" {
		t.Fatalf("32768 = %q", got)
	}
	if got := formatOutputTokens(131072); got != "128K" {
		t.Fatalf("131072 = %q", got)
	}
	if stop := outputTokenStops[nearestOutputTokenStop(0)]; stop != 32768 {
		t.Fatalf("a missing cap snapped to %d, want 32768", stop)
	}
}

func TestInitialFiveProvidersAreLocked(t *testing.T) {
	a := newTestApp(t)
	if len(a.settings.Providers) != 5 {
		t.Fatalf("initial providers = %d, want 5", len(a.settings.Providers))
	}

	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/settings")
	settlePage(tt)

	for i, provider := range a.settings.Providers {
		a.selectProvider(i)
		tt.Frame()
		if !a.isLockedProvider(provider.ID) {
			t.Fatalf("initial provider %d (%s) should be locked", i, provider.DisplayTitle())
		}
		if tt.HasText("删除") {
			t.Fatalf("locked provider %d (%s) should not expose delete button", i, provider.DisplayTitle())
		}
		a.deleteProvider(provider.ID)
		if len(a.settings.Providers) != 5 {
			t.Fatalf("locked provider %d (%s) was deleted", i, provider.DisplayTitle())
		}
	}
}
