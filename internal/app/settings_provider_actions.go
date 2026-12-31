package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"frthink/internal/core/models"
	"frthink/internal/core/workflow"
)

func (c *providersController) fetchProviderModels(provider *models.ProviderSetting, announce bool) {
	if provider == nil {
		return
	}
	a := c.app
	key := c.providerAPIKey(provider)
	if strings.TrimSpace(key) == "" && !workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay()) {
		if announce {
			a.Toast("先填写 API Key")
		}
		return
	}
	if c.chatModelBusy == nil {
		c.chatModelBusy = map[string]bool{}
	}
	if c.chatModelOptions == nil {
		c.chatModelOptions = map[string][]string{}
	}
	if c.chatModelErr == nil {
		c.chatModelErr = map[string]string{}
	}
	if !announce {
		if _, ok := c.chatModelOptions[provider.ID]; ok {
			return
		}
		if c.chatModelBusy[provider.ID] {
			return
		}
		if c.chatModelErr[provider.ID] != "" {
			return
		}
	}
	c.chatModelBusy[provider.ID] = true
	c.chatModelErr[provider.ID] = ""
	c.bumpProviderRev()
	snapshot := provider.Clone()
	go func() {
		ctx, cancel := a.networkContext(30 * time.Second)
		defer cancel()
		names, err := a.ai.ListModels(ctx, snapshot, key)
		a.Update(func() {
			c.chatModelBusy[snapshot.ID] = false
			switch {
			case err != nil:
				c.chatModelErr[snapshot.ID] = err.Error()
				if announce {
					a.Toast("获取模型失败：" + err.Error())
				}
			case len(names) == 0:
				c.chatModelErr[snapshot.ID] = "服务商未返回任何模型"
				if announce {
					a.Toast("服务商未返回任何模型")
				}
			default:
				c.chatModelOptions[snapshot.ID] = names
				c.chatModelErr[snapshot.ID] = ""
				if announce {
					if i := slices.IndexFunc(a.settings.Providers, func(provider models.ProviderSetting) bool {
						return provider.ID == snapshot.ID && strings.TrimSpace(provider.Model) == ""
					}); i >= 0 {
						a.settings.Providers[i].Model = names[0]
						a.syncProvidersFromSettings()
						a.scheduleSettingsSave()
						if a.settings.ActiveProviderID == snapshot.ID {
							writeSignal(a, &a.writer.composerPillRev, a.writer.composerPillRev.Peek()+1)
						}
					}
					a.Toast(fmt.Sprintf("已获取 %d 个模型", len(names)))
				}
				a.writer.ensureReasoningCaps(&snapshot)
			}
			c.bumpProviderRev()
		})
	}()
}

// FetchProviderModels queries the provider's /models endpoint off the UI thread
// and populates the model picker for this provider.
func (c *providersController) FetchProviderModels(provider *models.ProviderSetting) {
	c.fetchProviderModels(provider, true)
}

// TestProvider sends one short request off the UI thread.
func (c *providersController) TestProvider(provider *models.ProviderSetting) {
	a := c.app
	key := c.providerAPIKey(provider)
	if key == "" && !workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay()) {
		a.Toast("先填写 API Key")
		return
	}
	a.Toast("正在测试 " + provider.DisplayTitle() + "…")
	snapshot := provider.Clone()
	go func() {
		ctx, cancel := a.networkContext(60 * time.Second)
		defer cancel()
		elapsedDur, err := a.ai.TestConnection(ctx, snapshot, key)
		elapsed := elapsedDur.Milliseconds()
		a.Update(func() {
			if err != nil {
				a.Toast(snapshot.DisplayTitle() + " 连接失败：" + err.Error())
			} else {
				a.Toast(fmt.Sprintf("%s 连接成功（%d ms）", snapshot.DisplayTitle(), elapsed))
			}
		})
	}()
}

func (c *providersController) selectProvider(index int) {
	a := c.app
	if index < 0 || index >= len(a.settings.Providers) {
		return
	}
	c.settingsProvider = index
	c.apiKeyDraft = c.providerAPIKey(&a.settings.Providers[index])
	c.settingsStatus = ""
	c.bumpProviderRev()
}

// isLockedProvider reports whether id is one of the initial five built-in
// providers (the first entry of each SelectableProviderKinds). Built-in
// providers stay locked so the author cannot accidentally delete them.
func (c *providersController) isLockedProvider(id string) bool {
	if id == "" {
		return false
	}
	a := c.app
	return slices.ContainsFunc(models.SelectableProviderKinds(), func(kind models.ProviderKind) bool {
		i := slices.IndexFunc(a.settings.Providers, func(provider models.ProviderSetting) bool {
			return provider.Kind == kind
		})
		return i >= 0 && a.settings.Providers[i].ID == id
	})
}

func (c *providersController) deleteProvider(id string) {
	if c.isLockedProvider(id) {
		return
	}
	a := c.app
	idx := slices.IndexFunc(a.settings.Providers, func(provider models.ProviderSetting) bool {
		return provider.ID == id
	})
	if idx < 0 {
		return
	}
	removed := a.settings.Providers[idx]
	legacyAccounts := []string{removed.ID, legacyProviderKeyAccount(&removed)}
	delete(c.chatModelOptions, removed.ID)
	delete(c.chatModelBusy, removed.ID)
	delete(c.chatModelErr, removed.ID)

	a.mutateProviders(func(list *[]models.ProviderSetting) {
		*list = slices.Delete(*list, idx, idx+1)
	})
	// The credential profile, and its secret, go only after the provider list
	// no longer references them; another provider may share the profile.
	c.pruneCredential(removed.CredentialID)
	for _, account := range legacyAccounts {
		if account != "" {
			_ = c.SetAPIKey(account, "")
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
	if c.settingsProvider >= len(a.settings.Providers) {
		c.settingsProvider = max(0, len(a.settings.Providers)-1)
	}
	c.ensureAPIKeyDraft()
	c.settingsStatus = "已删除服务商"
	a.scheduleSettingsSave()
	c.bumpProviderRev()
}

// addProviderKind appends a service of the chosen kind and selects it, so the author lands
// on the fields the new service needs.
func (c *providersController) addProviderKind(label string) {
	a := c.app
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
	a.mutateProviders(func(list *[]models.ProviderSetting) {
		*list = append(*list, provider)
	})
	c.ensureCredentialProfiles()
	c.settingsProvider = len(a.settings.Providers) - 1
	c.apiKeyDraft = ""
	c.settingsStatus = ""
	a.scheduleSettingsSave()
	c.bumpProviderRev()
}

// invalidateProviderModels clears cached model lists and fetch errors for a
// provider so the composer refetches models after configuration changes.
func (c *providersController) invalidateProviderModels(providerID string) {
	if providerID == "" {
		return
	}
	if c.chatModelErr != nil {
		delete(c.chatModelErr, providerID)
	}
	if c.chatModelOptions != nil {
		delete(c.chatModelOptions, providerID)
	}
}

func kindChoices() []string {
	return []string{"DeepSeek", "OpenRouter", "Claude", "Gemini", "自定义服务商"}
}

func credentialPoolCount(profiles []*models.APICredentialProfile) int {
	count := 0
	for _, p := range profiles {
		if p != nil && p.EnabledInPool {
			count++
		}
	}
	return count
}

// swapProtocolBaseURL moves a provider's base URL between its OpenAI-compatible
// and Anthropic addresses when the protocol changes. An address the author typed
// is kept: only known vendor addresses, or an empty field, are replaced.
func (c *providersController) swapProtocolBaseURL(provider *models.ProviderSetting, from, to models.OpenAIWireProtocol) {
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
