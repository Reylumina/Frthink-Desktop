package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo"

	"frthink/internal/core/models"
	"frthink/internal/core/workflow"
)

// secretStore is the narrow credential port provider keys need. Production
// uses the OS keyring; tests inject an in-memory fake so migrations never
// touch the real system keychain.
type secretStore interface {
	Get(account string) ([]byte, error)
	Set(account string, secret []byte) error
	Delete(account string) error
}

type keyringSecretStore struct{}

func (keyringSecretStore) Get(account string) ([]byte, error) {
	return mygo.Secrets.Get("frthink.provider." + account)
}

func (keyringSecretStore) Set(account string, secret []byte) error {
	return mygo.Secrets.Set("frthink.provider."+account, secret)
}

func (keyringSecretStore) Delete(account string) error {
	return mygo.Secrets.Delete("frthink.provider." + account)
}

// ensureAPIKeyDraft fills the password field when the page opens or the
// provider changes. It must not run on every frame, or typing a new key
// would be replaced by the stored one.
func (c *providersController) ensureAPIKeyDraft() {
	provider := c.selectedProvider()
	if provider == nil {
		c.apiKeyDraft = ""
		return
	}
	c.apiKeyDraft = c.providerAPIKey(provider)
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
func credentialAccount(id string) string {
	return "credential." + id
}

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

func (c *providersController) providerAPIKey(provider *models.ProviderSetting) string {
	if provider == nil {
		return ""
	}
	account := providerKeyAccount(provider)
	if key := c.APIKey(account); key != "" {
		return key
	}
	// An upgraded profile reads through its legacy key until the first edit
	// writes the new credential account.
	if legacy := legacyProviderKeyAccount(provider); legacy != account {
		return c.APIKey(legacy)
	}
	return ""
}

func (c *providersController) usable(provider *models.ProviderSetting) bool {
	if provider == nil || !provider.Enabled {
		return false
	}
	if strings.TrimSpace(c.providerAPIKey(provider)) == "" && !workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay()) {
		return false
	}
	return true
}

// APIKey reads a provider key from the OS credential store, cached for the
// session.
func (c *providersController) APIKey(providerID string) string {
	if providerID == "" {
		return ""
	}
	if key, ok := c.apiKeys[providerID]; ok {
		return key
	}
	if c.apiKeys == nil {
		c.apiKeys = map[string]string{}
	}
	secret, err := c.secrets.Get(providerID)
	if err != nil {
		// Cache missing credentials as empty so steady UI frames do not repeat
		// synchronous OS keychain lookups on every render pass.
		c.apiKeys[providerID] = ""
		return ""
	}
	c.apiKeys[providerID] = string(secret)
	return string(secret)
}

// SetAPIKey stores a provider key in the OS credential store.
func (c *providersController) SetAPIKey(providerID, key string) error {
	if providerID == "" {
		return nil
	}
	c.apiKeys[providerID] = key
	c.app.pcCoreCtrl.refreshRuntime()
	if strings.TrimSpace(key) == "" {
		_ = c.secrets.Delete(providerID)
		return nil
	}
	return c.secrets.Set(providerID, []byte(key))
}

// autosaveAPIKey makes a typed key usable at once (the in-memory cache is what
// Test and Fetch read) and writes it to the credential store after a pause, so
// typing does not hit the OS keychain on every keystroke.
func (c *providersController) autosaveAPIKey(provider *models.ProviderSetting) {
	account := providerKeyAccount(provider)
	if account == "" {
		return
	}
	a := c.app
	key := c.apiKeyDraft
	c.apiKeys[account] = key
	if c.apiKeyTimer != nil {
		c.apiKeyTimer.Stop()
	}
	c.apiKeyTimer = time.AfterFunc(settingsSaveDelay, func() {
		a.Update(func() {
			if err := c.SetAPIKey(account, key); err != nil {
				a.Toast("API Key 保存失败：" + err.Error())
			}
		})
	})
}

// SaveSettings persists the settings document and the API key draft.
func (c *providersController) SaveSettings() {
	a := c.app
	a.replace(a.snapshot())
	if err := a.saveNow(); err != nil {
		c.settingsStatus = "保存失败：" + err.Error()
		c.bumpProviderRev()
		return
	}
	if provider := c.selectedProvider(); provider != nil {
		if err := c.SetAPIKey(providerKeyAccount(provider), c.apiKeyDraft); err != nil {
			c.settingsStatus = "API Key 保存失败：" + err.Error()
			c.bumpProviderRev()
			return
		}
	}
	a.ApplyTheme()
	c.settingsStatus = "已保存"
	c.bumpProviderRev()
	a.Toast("设置已保存")
}

func (c *providersController) selectedProvider() *models.ProviderSetting {
	a := c.app
	if len(a.settings.Providers) == 0 {
		return nil
	}
	if c.settingsProvider < 0 || c.settingsProvider >= len(a.settings.Providers) {
		c.settingsProvider = 0
	}
	return &a.settings.Providers[c.settingsProvider]
}

// DefaultSkills is the P01 base skill used when a settings file has none.
