package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestCustomProviderPickers(t *testing.T) {
	a := newTestApp(t)
	custom := models.NewProviderSetting(models.ProviderOpenAICompatible)
	a.settings.Providers = append(a.settings.Providers, custom)
	a.providerCtrl.settingsProvider = len(a.settings.Providers) - 1
	a.providerCtrl.bumpProviderRev()

	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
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
	a.providerCtrl.settingsProvider = 0
	a.providerCtrl.bumpProviderRev()

	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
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
	a.providerCtrl.addProviderKind("Gemini")
	if len(a.settings.Providers) != initial+1 {
		t.Fatalf("providers after add = %d, want %d", len(a.settings.Providers), initial+1)
	}

	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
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

func TestProviderTabClickUpdatesMountedEditor(t *testing.T) {
	a := newTestApp(t)
	a.settings.Providers = []models.ProviderSetting{
		models.NewProviderSetting(models.ProviderDeepSeek),
		models.NewProviderSetting(models.ProviderAnthropic),
	}
	a.settings.ActiveProviderID = a.settings.Providers[0].ID
	a.providerCtrl.settingsProvider = 0
	a.providerCtrl.bumpProviderRev()

	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	a.router.Replace("/settings")
	settlePage(tt)
	if !tt.HasText("接口协议") {
		t.Fatalf("DeepSeek editor did not render first: %q", tt.Texts())
	}

	if err := tt.Click("Claude"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.providerCtrl.settingsProvider != 1 {
		t.Fatalf("settingsProvider = %d, want 1", a.providerCtrl.settingsProvider)
	}
	if tt.HasText("接口协议") {
		t.Fatalf("editor stayed on DeepSeek after switching tabs: %q", tt.Texts())
	}
	if !tt.HasText("设为当前") {
		t.Fatalf("editor did not reveal 设为当前 after switching tabs: %q", tt.Texts())
	}
	if a.settings.ActiveProviderID != a.settings.Providers[0].ID {
		t.Fatalf("switching tabs changed the active provider: %q", a.settings.ActiveProviderID)
	}

	if err := tt.Click("设为当前"); err != nil {
		t.Fatalf("click 设为当前: %v; texts = %q", err, tt.Texts())
	}
	tt.Frame()
	if a.settings.ActiveProviderID != a.settings.Providers[1].ID {
		t.Fatalf("active provider = %q, want %q", a.settings.ActiveProviderID, a.settings.Providers[1].ID)
	}
	if tt.HasText("设为当前") {
		t.Fatalf("editor still offers 设为当前 after activating: %q", tt.Texts())
	}
	if !tt.HasExactText("当前") {
		t.Fatalf("editor did not show 当前 after activating: %q", tt.Texts())
	}
}

func TestAddProviderKindUpdatesMountedSettingsPage(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	a.router.Replace("/settings")
	settlePage(tt)
	if !tt.HasText("5 个") {
		t.Fatalf("provider count did not start at 5: %q", tt.Texts())
	}

	a.providerCtrl.addProviderKind("Gemini")
	tt.Frame()
	if !tt.HasText("6 个") {
		t.Fatalf("provider count did not update after adding: %q", tt.Texts())
	}
	if a.providerCtrl.settingsProvider != len(a.settings.Providers)-1 {
		t.Fatalf("settingsProvider = %d, want %d", a.providerCtrl.settingsProvider, len(a.settings.Providers)-1)
	}
	if tt.HasText("接口协议") {
		t.Fatalf("editor stayed on the previous provider: %q", tt.Texts())
	}
	if !tt.HasText("设为当前") {
		t.Fatalf("added provider is not selected in the editor: %q", tt.Texts())
	}
}

func TestCredentialActionsUpdateMountedSettingsPage(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	a.router.Replace("/settings")
	settlePage(tt)
	if tt.HasText("删除凭据") {
		t.Fatalf("a single credential should not expose 删除凭据: %q", tt.Texts())
	}

	if err := tt.Click("新建凭据"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	provider := a.providerCtrl.selectedProvider()
	own := a.providerCtrl.credentialsFor(provider.ID)
	if len(own) != 2 {
		t.Fatalf("credentials after 新建凭据 = %d, want 2", len(own))
	}
	created := a.providerCtrl.credentialByID(provider.CredentialID)
	if created == nil {
		t.Fatalf("new credential %q is not selected", provider.CredentialID)
	}
	createdID, createdName := created.ID, created.Name
	if !tt.HasText(createdName) {
		t.Fatalf("new credential %q is not shown immediately: %q", createdName, tt.Texts())
	}
	if !tt.HasText("删除凭据") {
		t.Fatalf("删除凭据 did not appear after 新建凭据: %q", tt.Texts())
	}

	if err := tt.Click("删除凭据"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	provider = a.providerCtrl.selectedProvider()
	if own := a.providerCtrl.credentialsFor(provider.ID); len(own) != 1 {
		t.Fatalf("credentials after 删除凭据 = %d, want 1", len(own))
	}
	if a.providerCtrl.credentialByID(createdID) != nil {
		t.Fatalf("deleted credential %q is still listed", createdID)
	}
	if tt.HasText(createdName) {
		t.Fatalf("deleted credential %q is still shown: %q", createdName, tt.Texts())
	}
	if tt.HasText("删除凭据") {
		t.Fatalf("删除凭据 stayed visible with one credential: %q", tt.Texts())
	}
}

func TestSelectingAProviderIsEditorialOnly(t *testing.T) {
	a := newTestApp(t)
	a.settings.Providers = []models.ProviderSetting{
		models.NewProviderSetting(models.ProviderDeepSeek),
		models.NewProviderSetting(models.ProviderAnthropic),
	}
	a.settings.ActiveProviderID = a.settings.Providers[0].ID

	a.providerCtrl.selectProvider(1)
	if a.settings.ActiveProviderID != a.settings.Providers[0].ID {
		t.Fatalf("editing a service changed the active one: %q", a.settings.ActiveProviderID)
	}
	if a.providerCtrl.settingsProvider != 1 {
		t.Fatalf("settingsProvider = %d, want 1", a.providerCtrl.settingsProvider)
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
	t.Cleanup(tt.Close)
	a.router.Replace("/settings")
	settlePage(tt)

	for i, provider := range a.settings.Providers {
		a.providerCtrl.selectProvider(i)
		tt.Frame()
		if !a.providerCtrl.isLockedProvider(provider.ID) {
			t.Fatalf("initial provider %d (%s) should be locked", i, provider.DisplayTitle())
		}
		if tt.HasText("删除") {
			t.Fatalf("locked provider %d (%s) should not expose delete button", i, provider.DisplayTitle())
		}
		a.providerCtrl.deleteProvider(provider.ID)
		if len(a.settings.Providers) != 5 {
			t.Fatalf("locked provider %d (%s) was deleted", i, provider.DisplayTitle())
		}
	}
}

func TestAddProviderKindCreatesCredentialAndShowsAPIKeyField(t *testing.T) {
	a := newTestApp(t)
	a.providerCtrl.addProviderKind("DeepSeek")
	added := a.providerCtrl.selectedProvider()
	if added == nil || added.CredentialID == "" {
		t.Fatalf("added provider missing credential profile: %+v", added)
	}
	if a.providerCtrl.credentialByID(added.CredentialID) == nil {
		t.Fatalf("credential profile %q not created", added.CredentialID)
	}

	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	a.router.Replace("/settings")
	settlePage(tt)

	if !tt.HasText("API Key") {
		t.Fatalf("API Key field did not render immediately after addProviderKind: %q", tt.Texts())
	}

	a.providerCtrl.chatModelErr = map[string]string{added.ID: "old error"}
	a.providerCtrl.chatModelOptions = map[string][]string{added.ID: {"old-model"}}
	a.providerCtrl.invalidateProviderModels(added.ID)
	if _, ok := a.providerCtrl.chatModelErr[added.ID]; ok {
		t.Fatalf("chatModelErr not cleared: %v", a.providerCtrl.chatModelErr)
	}
	if _, ok := a.providerCtrl.chatModelOptions[added.ID]; ok {
		t.Fatalf("chatModelOptions not cleared: %v", a.providerCtrl.chatModelOptions)
	}
}

func TestArchiveProjectRowDisambiguatesDuplicateTitles(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("同名书")
	otherID := a.session.Project.ID
	a.NewProject("同名书")
	sessionID := a.session.Project.ID

	// Project update times persist at whole-second precision, so two books
	// created in the same second would otherwise tie in the store sort and make
	// the dropdown label order depend on directory iteration.
	projects := a.shelf.visibleProjects(false)
	if len(projects) != 2 {
		t.Fatalf("visibleProjects = %d, want 2", len(projects))
	}
	for i := range projects {
		if projects[i].ID == sessionID {
			projects[i].UpdatedAt = models.Now()
		} else {
			projects[i].UpdatedAt = models.Date{Time: time.Now().Add(-time.Hour)}
		}
		if err := a.ws.Store().SaveProject(projects[i]); err != nil {
			t.Fatalf("SaveProject %q: %v", projects[i].ID, err)
		}
	}
	a.shelf.RefreshProjects()

	projects = a.shelf.visibleProjects(false)
	if len(projects) != 2 || projects[0].ID != sessionID || projects[1].ID != otherID {
		t.Fatalf("visibleProjects after refresh = %+v, want newest %q then %q", projects, sessionID, otherID)
	}

	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	a.router.Replace(settingsRoute(settingsTabArchive))
	settlePage(tt)

	if !tt.HasText("同名书（1）") {
		t.Fatalf("archive project selector did not disambiguate duplicate titles: %q", tt.Texts())
	}
	if err := tt.Click("同名书（1）"); err != nil {
		t.Fatal(err)
	}
	settlePage(tt)
	if !tt.HasText("同名书（2）") {
		t.Fatalf("second duplicate title missing from dropdown: %q", tt.Texts())
	}
	if err := tt.Click("同名书（2）"); err != nil {
		t.Fatal(err)
	}
	settlePage(tt)
	if selected := a.archive.archiveProjectSignal().Peek(); selected != otherID || selected == sessionID {
		t.Fatalf("archiveProjectID = %q, want %q (first=%q)", selected, otherID, sessionID)
	}
}

func TestLoopbackProvider(t *testing.T) {
	a := newTestApp(t)
	remote := models.NewProviderSetting(models.ProviderOpenAICompatible)
	remote.BaseURL = "https://api.example.com/v1"
	a.providerCtrl.apiKeys[providerKeyAccount(&remote)] = ""
	a.settings.Providers = []models.ProviderSetting{remote}
	a.settings.ActiveProviderID = remote.ID
	if got := a.writer.chatProvider(); got != nil {
		t.Fatalf("remote provider without key was accepted: %+v", got)
	}

	loopback := models.NewProviderSetting(models.ProviderOpenAICompatible)
	loopback.BaseURL = "http://127.0.0.1:11434/v1"
	a.providerCtrl.apiKeys[providerKeyAccount(&loopback)] = ""
	a.settings.Providers = []models.ProviderSetting{loopback}
	a.settings.ActiveProviderID = loopback.ID
	if got := a.writer.chatProvider(); got == nil || got.ID != loopback.ID {
		t.Fatalf("loopback provider without key was rejected: %+v", got)
	}
}
