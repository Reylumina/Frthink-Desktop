package app

import (
	"fmt"
	"strings"

	"frthink/internal/core/models"
)

func (a *App) credentialByID(id string) *models.ApiCredentialProfile {
	for i := range a.settings.Credentials {
		if a.settings.Credentials[i].ID == id {
			return &a.settings.Credentials[i]
		}
	}
	return nil
}

// credentialsFor lists one provider's own profiles in creation order. A
// profile only ever serves the provider that owns it: switching to another
// provider's key would send the wrong secret to this provider's endpoint.
func (a *App) credentialsFor(providerID string) []*models.ApiCredentialProfile {
	var own []*models.ApiCredentialProfile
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
func (a *App) ensureCredentialProfiles() {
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
	// Older profiles carry no owner. The provider pointing at one owns it;
	// profiles nobody points at stay unowned and never appear in a picker.
	for i := range a.settings.Providers {
		p := &a.settings.Providers[i]
		if profile := a.credentialByID(p.CredentialID); profile != nil && profile.ProviderID == "" {
			profile.ProviderID = p.ID
			changed = true
		}
	}
	for i := range a.settings.Providers {
		p := &a.settings.Providers[i]
		if profile := a.credentialByID(p.CredentialID); profile != nil && profile.ProviderID == p.ID {
			continue
		}
		previous := p.CredentialID
		profile := models.ApiCredentialProfile{ID: models.NewID(), Name: p.DisplayTitle(), ProviderID: p.ID}
		a.settings.Credentials = append(a.settings.Credentials, profile)
		p.CredentialID = profile.ID
		legacyAccount := legacyProviderKeyAccount(p)
		if previous != "" {
			legacyAccount = credentialAccount(previous)
		}
		if key := a.APIKey(legacyAccount); key != "" {
			_ = a.SetAPIKey(credentialAccount(profile.ID), key)
		}
		changed = true
	}
	if changed {
		_ = a.store.SaveSettings(a.settings)
	}
}

// newCredential creates and selects a credential for one provider. The key
// field then edits that credential's secret.
func (a *App) newCredential(provider *models.ProviderSetting) {
	profile := models.ApiCredentialProfile{
		ID:         models.NewID(),
		Name:       fmt.Sprintf("凭据 %d", len(a.credentialsFor(provider.ID))+1),
		ProviderID: provider.ID,
	}
	a.settings.Credentials = append(a.settings.Credentials, profile)
	provider.CredentialID = profile.ID
	a.apiKeyDraft = ""
	a.scheduleSettingsSave()
}

// deleteCredential removes the provider's own credential and its stored
// secret. The provider immediately gets a fresh empty profile, so it never
// points at a missing record.
func (a *App) deleteCredential(provider *models.ProviderSetting) {
	id := provider.CredentialID
	if id == "" {
		return
	}
	provider.CredentialID = ""
	a.pruneCredential(id)
	a.ensureCredentialProfiles()
	a.apiKeyDraft = a.providerAPIKey(provider)
	a.scheduleSettingsSave()
}

// pruneCredential drops a credential no provider references any more, along
// with its secret.
func (a *App) pruneCredential(id string) {
	if id == "" {
		return
	}
	for _, provider := range a.settings.Providers {
		if provider.CredentialID == id {
			return
		}
	}
	filtered := a.settings.Credentials[:0]
	for _, profile := range a.settings.Credentials {
		if profile.ID != id {
			filtered = append(filtered, profile)
		}
	}
	a.settings.Credentials = filtered
	_ = a.SetAPIKey(credentialAccount(id), "")
}
