package app

import (
	"fmt"
	"slices"
	"strings"

	"frthink/internal/core/models"
)

func (c *providersController) credentialByID(id string) *models.APICredentialProfile {
	a := c.app
	index := slices.IndexFunc(a.settings.Credentials, func(profile models.APICredentialProfile) bool {
		return profile.ID == id
	})
	if index < 0 {
		return nil
	}
	return &a.settings.Credentials[index]
}

// credentialsFor lists one provider's own profiles in creation order. A
// profile only ever serves the provider that owns it: switching to another
// provider's key would send the wrong secret to this provider's endpoint.
func (c *providersController) credentialsFor(providerID string) []*models.APICredentialProfile {
	a := c.app
	var own []*models.APICredentialProfile
	for i := range a.settings.Credentials {
		if a.settings.Credentials[i].ProviderID == providerID {
			own = append(own, &a.settings.Credentials[i])
		}
	}
	return own
}

// ensureCredentialProfiles gives every provider a credential record and copies
// a legacy provider key into it. It runs after settings load and after an
// import, so a provider never points at a credential that is not in the list.
func (c *providersController) ensureCredentialProfiles() {
	if c.reconcileCredentials() {
		_ = c.app.saveNow()
	}
}

// reconcileCredentials applies the same repair without writing
// settings, so an import can batch it with its single settings save.
func (c *providersController) reconcileCredentials() bool {
	changed := c.normalizeCredentialProfiles()
	// Older profiles carry no owner. The provider pointing at one owns it;
	// profiles nobody points at stay unowned and never appear in a picker.
	if c.assignLegacyCredentialOwners() {
		changed = true
	}
	if c.ensureProviderCredentials() {
		changed = true
	}
	if c.dedupeCredentialNames() {
		changed = true
	}
	if changed {
		c.app.syncProvidersFromSettings()
	}
	c.syncAllCredentialPools()
	return changed
}

func (c *providersController) normalizeCredentialProfiles() bool {
	a := c.app
	changed := false
	seen := make(map[string]bool, len(a.settings.Credentials))
	cleaned := a.settings.Credentials[:0]
	for _, profile := range a.settings.Credentials {
		if profile.ID == "" || seen[profile.ID] {
			changed = true
			continue
		}
		if strings.TrimSpace(profile.Name) == "" {
			profile.Name = "未命名凭据"
			changed = true
		}
		seen[profile.ID] = true
		cleaned = append(cleaned, profile)
	}
	a.settings.Credentials = cleaned
	return changed
}

func (c *providersController) assignLegacyCredentialOwners() bool {
	a := c.app
	changed := false
	for i := range a.settings.Providers {
		p := &a.settings.Providers[i]
		if profile := c.credentialByID(p.CredentialID); profile != nil && profile.ProviderID == "" {
			profile.ProviderID = p.ID
			changed = true
		}
	}
	return changed
}

func (c *providersController) ensureProviderCredentials() bool {
	a := c.app
	changed := false
	for i := range a.settings.Providers {
		p := &a.settings.Providers[i]
		if profile := c.credentialByID(p.CredentialID); profile != nil && profile.ProviderID == p.ID {
			continue
		}
		previous := p.CredentialID
		profile := models.APICredentialProfile{ID: models.NewID(), Name: p.DisplayTitle(), ProviderID: p.ID}
		a.settings.Credentials = append(a.settings.Credentials, profile)
		p.CredentialID = profile.ID
		legacyAccount := legacyProviderKeyAccount(p)
		if previous != "" {
			legacyAccount = credentialAccount(previous)
		}
		if key := c.APIKey(legacyAccount); key != "" {
			_ = c.SetAPIKey(credentialAccount(profile.ID), key)
		}
		changed = true
	}
	return changed
}

func (c *providersController) syncCredentialPool(providerID string) {
	if strings.TrimSpace(providerID) == "" {
		return
	}
	own := c.credentialsFor(providerID)
	keys := make([]string, 0, len(own))
	for _, profile := range own {
		if profile == nil || !profile.EnabledInPool {
			continue
		}
		if key := strings.TrimSpace(c.APIKey(credentialAccount(profile.ID))); key != "" {
			keys = append(keys, key)
		}
	}
	c.app.providerRuntime().SetCredentialPool(providerID, keys)
}

func (c *providersController) syncAllCredentialPools() {
	for _, p := range c.app.settings.Providers {
		c.syncCredentialPool(p.ID)
	}
}

// dedupeCredentialNames drops the duplicate-named profiles a provider ended up
// with, keeping the one it points at. A picker that lists three rows all named
// 默认 cannot say which key each holds, and older builds created one more
// default each time they failed to find the provider's profile.
func (c *providersController) dedupeCredentialNames() bool {
	a := c.app
	owner := make(map[string]string, len(a.settings.Providers))
	for _, p := range a.settings.Providers {
		if p.CredentialID != "" {
			owner[p.CredentialID] = p.ID
		}
	}
	// Which profile of each provider and name to keep: the one the provider
	// points at, else the first one seen.
	keeper := make(map[string]string, len(a.settings.Credentials))
	for _, profile := range a.settings.Credentials {
		key := profile.ProviderID + "\x00" + profile.Name
		if _, ok := keeper[key]; !ok {
			keeper[key] = profile.ID
			continue
		}
		if owner[profile.ID] != "" {
			keeper[key] = profile.ID
		}
	}
	kept := a.settings.Credentials[:0]
	changed := false
	for _, profile := range a.settings.Credentials {
		key := profile.ProviderID + "\x00" + profile.Name
		if keeper[key] != profile.ID {
			_ = c.SetAPIKey(credentialAccount(profile.ID), "")
			changed = true
			continue
		}
		kept = append(kept, profile)
	}
	a.settings.Credentials = kept
	return changed
}

// newCredential creates and selects a credential for one provider. The key
// field then edits that credential's secret. Its name skips the ones already
// in use, so deleting a middle profile and adding one does not collide.
func (c *providersController) newCredential(provider *models.ProviderSetting) {
	a := c.app
	used := make(map[string]bool, len(a.settings.Credentials))
	for _, p := range c.credentialsFor(provider.ID) {
		used[p.Name] = true
	}
	n := 1
	for used[fmt.Sprintf("凭据 %d", n)] {
		n++
	}
	profile := models.APICredentialProfile{
		ID:         models.NewID(),
		Name:       fmt.Sprintf("凭据 %d", n),
		ProviderID: provider.ID,
	}
	a.settings.Credentials = append(a.settings.Credentials, profile)
	provider.CredentialID = profile.ID
	c.apiKeyDraft = ""
	a.scheduleSettingsSave()
	c.bumpProviderRev()
}

// deleteCredential removes the provider's own credential and its stored
// secret. The provider immediately gets a fresh empty profile, so it never
// points at a missing record.
func (c *providersController) deleteCredential(provider *models.ProviderSetting) {
	id := provider.CredentialID
	if id == "" {
		return
	}
	provider.CredentialID = ""
	c.pruneCredential(id)
	c.ensureCredentialProfiles()
	c.apiKeyDraft = c.providerAPIKey(provider)
	c.syncCredentialPool(provider.ID)
	c.app.scheduleSettingsSave()
	c.bumpProviderRev()
}

// pruneCredential drops a credential no provider references any more, along
// with its secret.
func (c *providersController) pruneCredential(id string) {
	if id == "" {
		return
	}
	a := c.app
	if slices.ContainsFunc(a.settings.Providers, func(provider models.ProviderSetting) bool {
		return provider.CredentialID == id
	}) {
		return
	}
	a.settings.Credentials = slices.DeleteFunc(a.settings.Credentials, func(profile models.APICredentialProfile) bool {
		return profile.ID == id
	})
	_ = c.SetAPIKey(credentialAccount(id), "")
}
