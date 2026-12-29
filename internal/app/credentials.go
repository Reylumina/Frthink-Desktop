package app

import (
	"fmt"
	"slices"
	"strings"

	"frthink/internal/core/models"
)

func (a *App) credentialByID(id string) *models.APICredentialProfile {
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
func (a *App) credentialsFor(providerID string) []*models.APICredentialProfile {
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
func (a *App) ensureCredentialProfiles() {
	if a.reconcileCredentials() {
		_ = a.saveNow()
	}
}

// reconcileCredentials applies the same repair without writing
// settings, so an import can batch it with its single settings save.
func (a *App) reconcileCredentials() bool {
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
		profile := models.APICredentialProfile{ID: models.NewID(), Name: p.DisplayTitle(), ProviderID: p.ID}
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
	if a.dedupeCredentialNames() {
		changed = true
	}
	return changed
}

// dedupeCredentialNames drops the duplicate-named profiles a provider ended up
// with, keeping the one it points at. A picker that lists three rows all named
// 默认 cannot say which key each holds, and older builds created one more
// default each time they failed to find the provider's profile.
func (a *App) dedupeCredentialNames() bool {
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
			_ = a.SetAPIKey(credentialAccount(profile.ID), "")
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
func (a *App) newCredential(provider *models.ProviderSetting) {
	used := make(map[string]bool, len(a.settings.Credentials))
	for _, p := range a.credentialsFor(provider.ID) {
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
	a.apiKeyDraft = ""
	a.scheduleSettingsSave()
	a.bumpProviderRev()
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
	a.bumpProviderRev()
}

// pruneCredential drops a credential no provider references any more, along
// with its secret.
func (a *App) pruneCredential(id string) {
	if id == "" {
		return
	}
	if slices.ContainsFunc(a.settings.Providers, func(provider models.ProviderSetting) bool {
		return provider.CredentialID == id
	}) {
		return
	}
	a.settings.Credentials = slices.DeleteFunc(a.settings.Credentials, func(profile models.APICredentialProfile) bool {
		return profile.ID == id
	})
	_ = a.SetAPIKey(credentialAccount(id), "")
}
