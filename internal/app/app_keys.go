package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo"

	"frthink/internal/core/models"
)

// ensureAPIKeyDraft fills the password field when the page opens or the
// provider changes. It must not run on every frame, or typing a new key
// would be replaced by the stored one.
func (a *App) ensureAPIKeyDraft() {
	provider := a.selectedProvider()
	if provider == nil {
		a.apiKeyDraft = ""
		return
	}
	a.apiKeyDraft = a.providerAPIKey(provider)
}

// legacyProviderKeyAccount is the pre-credential keychain account. It stays
// readable so an upgrade can copy the key into the provider's credential.
func legacyProviderKeyAccount(provider *models.ProviderSetting) string {
	if provider == nil {
		return ""
	}
	if provider.Kind == models.ProviderOpenAICompatible {
		if preset := provider.ResolvedPreset(); preset != nil && *preset != models.PresetCustom {
			return provider.ID + "." + string(*preset)
		}
	}
	return provider.ID
}

// credentialAccount is the keychain account of one credential profile.
func credentialAccount(id string) string { return "credential." + id }

// providerKeyAccount is the account the provider's current key is written to.
func providerKeyAccount(provider *models.ProviderSetting) string {
	if provider == nil {
		return ""
	}
	if provider.CredentialID != "" {
		return credentialAccount(provider.CredentialID)
	}
	return legacyProviderKeyAccount(provider)
}

func (a *App) providerAPIKey(provider *models.ProviderSetting) string {
	if provider == nil {
		return ""
	}
	account := providerKeyAccount(provider)
	if key := a.APIKey(account); key != "" {
		return key
	}
	// An upgraded profile reads through its legacy key until the first edit
	// writes the new credential account.
	if legacy := legacyProviderKeyAccount(provider); legacy != account {
		return a.APIKey(legacy)
	}
	return ""
}

// APIKey reads a provider key from the OS credential store, cached for the
// session.
func (a *App) APIKey(providerID string) string {
	if providerID == "" {
		return ""
	}
	if key, ok := a.apiKeys[providerID]; ok {
		return key
	}
	if a.apiKeys == nil {
		a.apiKeys = map[string]string{}
	}
	secret, err := mygo.Secrets.Get("frthink.provider." + providerID)
	if err != nil {
		// Cache missing credentials as empty so steady UI frames do not repeat
		// synchronous OS keychain lookups on every render pass.
		a.apiKeys[providerID] = ""
		return ""
	}
	a.apiKeys[providerID] = string(secret)
	return string(secret)
}

// SetAPIKey stores a provider key in the OS credential store.
func (a *App) SetAPIKey(providerID, key string) error {
	if providerID == "" {
		return nil
	}
	a.apiKeys[providerID] = key
	a.refreshCoreRuntime()
	if strings.TrimSpace(key) == "" {
		_ = mygo.Secrets.Delete("frthink.provider." + providerID)
		return nil
	}
	return mygo.Secrets.Set("frthink.provider."+providerID, []byte(key))
}

// autosaveAPIKey makes a typed key usable at once (the in-memory cache is what
// Test and Fetch read) and writes it to the credential store after a pause, so
// typing does not hit the OS keychain on every keystroke.
func (a *App) autosaveAPIKey(provider *models.ProviderSetting) {
	account := providerKeyAccount(provider)
	if account == "" {
		return
	}
	key := a.apiKeyDraft
	a.apiKeys[account] = key
	if a.apiKeyTimer != nil {
		a.apiKeyTimer.Stop()
	}
	a.apiKeyTimer = time.AfterFunc(settingsSaveDelay, func() {
		a.Update(func() {
			if err := a.SetAPIKey(account, key); err != nil {
				a.Toast("API Key 保存失败：" + err.Error())
			}
			a.Invalidate()
		})
	})
}

// SaveSettings persists the settings document and the API key draft.
func (a *App) SaveSettings() {
	a.settings.Normalize()
	if err := a.saveSettingsNow(); err != nil {
		a.settingsStatus = "保存失败：" + err.Error()
		a.Invalidate()
		return
	}
	if provider := a.selectedProvider(); provider != nil {
		if err := a.SetAPIKey(providerKeyAccount(provider), a.apiKeyDraft); err != nil {
			a.settingsStatus = "API Key 保存失败：" + err.Error()
			a.Invalidate()
			return
		}
	}
	a.ApplyTheme()
	a.settingsStatus = "已保存"
	a.Invalidate()
	a.Toast("设置已保存")
}

func (a *App) selectedProvider() *models.ProviderSetting {
	if len(a.settings.Providers) == 0 {
		return nil
	}
	if a.settingsProvider < 0 || a.settingsProvider >= len(a.settings.Providers) {
		a.settingsProvider = 0
	}
	return &a.settings.Providers[a.settingsProvider]
}

func (a *App) refreshTokenUsage() {
	_ = a.saveSettingsNow()
}

// DefaultSkills is the P01 base skill used when a settings file has none.
