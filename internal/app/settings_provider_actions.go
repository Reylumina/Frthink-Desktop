package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/workflow"
)

func (a *App) fetchProviderModels(provider *models.ProviderSetting, announce bool) {
	if provider == nil {
		return
	}
	key := a.providerAPIKey(provider)
	if strings.TrimSpace(key) == "" && !workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay()) {
		if announce {
			a.Toast("先填写 API Key")
		}
		return
	}
	if a.chatModelBusy == nil {
		a.chatModelBusy = map[string]bool{}
	}
	if a.chatModelOptions == nil {
		a.chatModelOptions = map[string][]string{}
	}
	if a.chatModelErr == nil {
		a.chatModelErr = map[string]string{}
	}
	if !announce {
		if _, ok := a.chatModelOptions[provider.ID]; ok {
			return
		}
		if a.chatModelBusy[provider.ID] {
			return
		}
		if a.chatModelErr[provider.ID] != "" {
			return
		}
	}
	a.chatModelBusy[provider.ID] = true
	a.chatModelErr[provider.ID] = ""
	a.bumpProviderRev()
	snapshot := *provider
	client := a.newProviderClient(&snapshot, key)
	go func() {
		ctx, cancel := a.networkContext(30 * time.Second)
		defer cancel()
		names, err := client.ListModels(ctx)
		a.Update(func() {
			a.chatModelBusy[snapshot.ID] = false
			switch {
			case err != nil:
				a.chatModelErr[snapshot.ID] = err.Error()
				if announce {
					a.Toast("获取模型失败：" + err.Error())
				}
			case len(names) == 0:
				a.chatModelErr[snapshot.ID] = "服务商未返回任何模型"
				if announce {
					a.Toast("服务商未返回任何模型")
				}
			default:
				a.chatModelOptions[snapshot.ID] = names
				a.chatModelErr[snapshot.ID] = ""
				if announce {
					if i := slices.IndexFunc(a.settings.Providers, func(provider models.ProviderSetting) bool {
						return provider.ID == snapshot.ID && strings.TrimSpace(provider.Model) == ""
					}); i >= 0 {
						a.settings.Providers[i].Model = names[0]
						a.scheduleSettingsSave()
						if a.settings.ActiveProviderID == snapshot.ID {
							writeSignal(a, &a.composerPillRev, a.composerPillRev.Peek()+1)
						}
					}
					a.Toast(fmt.Sprintf("已获取 %d 个模型", len(names)))
				}
				a.ensureReasoningCaps(&snapshot)
			}
			a.bumpProviderRev()
		})
	}()
}

// FetchProviderModels queries the provider's /models endpoint off the UI thread
// and populates the model picker for this provider.
func (a *App) FetchProviderModels(provider *models.ProviderSetting) {
	a.fetchProviderModels(provider, true)
}

// TestProvider sends one short request off the UI thread.
func (a *App) TestProvider(provider *models.ProviderSetting) {
	key := a.providerAPIKey(provider)
	if key == "" && !workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay()) {
		a.Toast("先填写 API Key")
		return
	}
	a.Toast("正在测试 " + provider.DisplayTitle() + "…")
	snapshot := *provider
	go func() {
		started := time.Now()
		ctx, cancel := a.networkContext(60 * time.Second)
		defer cancel()
		client := llm.NewClient(snapshot.BaseURLForDisplay(), key, snapshot, nil)
		err := client.TestConnection(ctx)
		elapsed := time.Since(started).Milliseconds()
		a.Update(func() {
			if err != nil {
				a.Toast(snapshot.DisplayTitle() + " 连接失败：" + err.Error())
			} else {
				a.Toast(fmt.Sprintf("%s 连接成功（%d ms）", snapshot.DisplayTitle(), elapsed))
			}
		})
	}()
}

func (a *App) selectProvider(index int) {
	if index < 0 || index >= len(a.settings.Providers) {
		return
	}
	a.settingsProvider = index
	a.apiKeyDraft = a.providerAPIKey(&a.settings.Providers[index])
	a.settingsStatus = ""
	a.bumpProviderRev()
}

// isLockedProvider reports whether id is one of the initial five built-in
// providers (the first entry of each SelectableProviderKinds). Built-in
// providers stay locked so the author cannot accidentally delete them.
func (a *App) isLockedProvider(id string) bool {
	if id == "" {
		return false
	}
	return slices.ContainsFunc(models.SelectableProviderKinds(), func(kind models.ProviderKind) bool {
		i := slices.IndexFunc(a.settings.Providers, func(provider models.ProviderSetting) bool {
			return provider.Kind == kind
		})
		return i >= 0 && a.settings.Providers[i].ID == id
	})
}

func (a *App) deleteProvider(id string) {
	if a.isLockedProvider(id) {
		return
	}
	idx := slices.IndexFunc(a.settings.Providers, func(provider models.ProviderSetting) bool {
		return provider.ID == id
	})
	if idx < 0 {
		return
	}
	removed := a.settings.Providers[idx]
	legacyAccounts := []string{removed.ID, legacyProviderKeyAccount(&removed)}
	delete(a.chatModelOptions, removed.ID)
	delete(a.chatModelBusy, removed.ID)
	delete(a.chatModelErr, removed.ID)

	a.settings.Providers = slices.Delete(a.settings.Providers, idx, idx+1)
	// The credential profile, and its secret, go only after the provider list
	// no longer references them; another provider may share the profile.
	a.pruneCredential(removed.CredentialID)
	for _, account := range legacyAccounts {
		if account != "" {
			_ = a.SetAPIKey(account, "")
		}
	}
	if a.settings.ActiveProviderID == removed.ID {
		if len(a.settings.Providers) > 0 {
			a.settings.ActiveProviderID = a.settings.Providers[0].ID
		} else {
			a.settings.ActiveProviderID = ""
		}
	}
	if a.settings.TranslationProviderID == removed.ID {
		a.settings.TranslationProviderID = ""
	}
	if a.settingsProvider >= len(a.settings.Providers) {
		a.settingsProvider = max(0, len(a.settings.Providers)-1)
	}
	a.ensureAPIKeyDraft()
	a.settingsStatus = "已删除服务商"
	a.scheduleSettingsSave()
	a.bumpProviderRev()
}

// addProviderKind appends a service of the chosen kind and selects it, so the author lands
// on the fields the new service needs.
func (a *App) addProviderKind(label string) {
	kind := models.ProviderDeepSeek
	switch label {
	case "OpenRouter":
		kind = models.ProviderOpenRouter
	case "Claude":
		kind = models.ProviderAnthropic
	case "Gemini":
		kind = models.ProviderGemini
	case "自定义服务商", "OpenAI 兼容":
		kind = models.ProviderOpenAICompatible
	}
	provider := models.NewProviderSetting(kind)
	a.settings.Providers = append(a.settings.Providers, provider)
	a.ensureCredentialProfiles()
	a.settingsProvider = len(a.settings.Providers) - 1
	a.apiKeyDraft = ""
	a.settingsStatus = ""
	a.scheduleSettingsSave()
	a.bumpProviderRev()
}

// invalidateProviderModels clears cached model lists and fetch errors for a
// provider so the composer refetches models after configuration changes.
func (a *App) invalidateProviderModels(providerID string) {
	if providerID == "" {
		return
	}
	if a.chatModelErr != nil {
		delete(a.chatModelErr, providerID)
	}
	if a.chatModelOptions != nil {
		delete(a.chatModelOptions, providerID)
	}
}

func kindChoices() []string {
	return []string{"DeepSeek", "OpenRouter", "Claude", "Gemini", "自定义服务商"}
}

// swapProtocolBaseURL moves a provider's base URL between its OpenAI-compatible
// and Anthropic addresses when the protocol changes. An address the author typed
// is kept: only known vendor addresses, or an empty field, are replaced.
func (a *App) swapProtocolBaseURL(provider *models.ProviderSetting, from, to models.OpenAIWireProtocol) {
	current := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	if provider.Kind == models.ProviderDeepSeek {
		def := strings.TrimRight(models.ProviderDeepSeek.DefaultBaseURL(), "/")
		alt := def + "/anthropic"
		old := def
		if from == models.WireAnthropicMessages {
			old = alt
		}
		next := def
		if to == models.WireAnthropicMessages {
			next = alt
		}
		if current == "" || strings.EqualFold(current, old) {
			provider.BaseURL = next
		}
		return
	}
	preset := provider.ResolvedPreset()
	if preset == nil || *preset == models.PresetCustom {
		return
	}
	old := strings.TrimRight(preset.BaseURLFor(from), "/")
	if current == "" || strings.EqualFold(current, old) {
		provider.BaseURL = preset.BaseURLFor(to)
	}
}
