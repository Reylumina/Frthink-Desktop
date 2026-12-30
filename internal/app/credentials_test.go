package app

import (
	"testing"

	"frthink/internal/core/models"
)

func TestCredentialProfilesExistForEveryProvider(t *testing.T) {
	a := newTestApp(t)
	if len(a.settings.Credentials) != len(a.settings.Providers) {
		t.Fatalf("credentials = %d, providers = %d", len(a.settings.Credentials), len(a.settings.Providers))
	}
	seen := map[string]bool{}
	for _, provider := range a.settings.Providers {
		if provider.CredentialID == "" {
			t.Fatalf("provider %s has no credential", provider.DisplayTitle())
		}
		if seen[provider.CredentialID] {
			t.Fatalf("provider %s shares credential %s", provider.DisplayTitle(), provider.CredentialID)
		}
		seen[provider.CredentialID] = true
		if a.providerCtrl.credentialByID(provider.CredentialID) == nil {
			t.Fatalf("provider %s points at a missing credential", provider.DisplayTitle())
		}
	}
}

func TestCredentialMigrationCopiesLegacyKey(t *testing.T) {
	a := newTestApp(t)
	provider := &a.settings.Providers[0]
	legacyAccount := legacyProviderKeyAccount(provider)
	a.providerCtrl.apiKeys[legacyAccount] = "legacy-key"
	a.settings.Credentials = nil
	provider.CredentialID = ""

	a.providerCtrl.ensureCredentialProfiles()

	if provider.CredentialID == "" {
		t.Fatal("migration did not assign a credential")
	}
	if got := a.providerCtrl.credentialByID(provider.CredentialID).Name; got != provider.DisplayTitle() {
		t.Fatalf("auto-created credential name = %q, want the provider title %q", got, provider.DisplayTitle())
	}
	if got := a.providerCtrl.APIKey(credentialAccount(provider.CredentialID)); got != "legacy-key" {
		t.Fatalf("credential key = %q, want the legacy key", got)
	}
	if got := a.providerCtrl.providerAPIKey(provider); got != "legacy-key" {
		t.Fatalf("provider key = %q", got)
	}
}

func TestCredentialKeysStayWithTheirProfile(t *testing.T) {
	a := newTestApp(t)
	first := &a.settings.Providers[0]
	second := &a.settings.Providers[1]
	a.providerCtrl.apiKeys[credentialAccount(first.CredentialID)] = "first-key"
	a.providerCtrl.apiKeys[credentialAccount(second.CredentialID)] = "second-key"

	if got := a.providerCtrl.providerAPIKey(first); got != "first-key" {
		t.Fatalf("first provider key = %q", got)
	}
	if got := a.providerCtrl.providerAPIKey(second); got != "second-key" {
		t.Fatalf("second provider key = %q", got)
	}
}

func TestDeleteCredentialRemovesProfileAndSecret(t *testing.T) {
	a := newTestApp(t)
	provider := &a.settings.Providers[0]
	a.providerCtrl.newCredential(provider)
	id := provider.CredentialID
	account := credentialAccount(id)
	a.providerCtrl.apiKeys[account] = "draft-key"

	a.providerCtrl.deleteCredential(provider)

	if a.providerCtrl.credentialByID(id) != nil {
		t.Fatal("deleted credential is still listed")
	}
	if got := a.providerCtrl.APIKey(account); got != "" {
		t.Fatalf("deleted credential key = %q", got)
	}
	if provider.CredentialID == "" || provider.CredentialID == id {
		t.Fatalf("provider did not get a fresh credential: %q", provider.CredentialID)
	}
}

// Deleting a provider that shares a credential profile leaves the secret for
// the provider still using it.
func TestDeletingAProviderKeepsASharedCredentialSecret(t *testing.T) {
	a := newTestApp(t)
	first := models.NewProviderSetting(models.ProviderOpenAICompatible)
	second := models.NewProviderSetting(models.ProviderOpenAICompatible)
	first.CredentialID = "shared"
	second.CredentialID = "shared"
	a.settings.Credentials = append(a.settings.Credentials, models.APICredentialProfile{ID: "shared", Name: "共享凭据", ProviderID: second.ID})
	a.settings.Providers = append(a.settings.Providers, first, second)
	a.providerCtrl.apiKeys[credentialAccount("shared")] = "shared-key"

	a.providerCtrl.deleteProvider(first.ID)

	if a.providerCtrl.credentialByID("shared") == nil {
		t.Fatal("the shared credential was removed")
	}
	if got := a.providerCtrl.APIKey(credentialAccount("shared")); got != "shared-key" {
		t.Fatalf("shared credential key = %q", got)
	}
	if got := a.providerCtrl.providerAPIKey(&a.settings.Providers[len(a.settings.Providers)-1]); got != "shared-key" {
		t.Fatalf("remaining provider key = %q", got)
	}
}

// A provider's picker only ever lists its own profiles: creating one for
// DeepSeek must not appear under Anthropic, and vice versa.
func TestCredentialsStayWithTheirProvider(t *testing.T) {
	a := newTestApp(t)
	deepseek := &a.settings.Providers[0]
	other := &a.settings.Providers[1]
	before := len(a.providerCtrl.credentialsFor(other.ID))

	a.providerCtrl.newCredential(deepseek)
	a.providerCtrl.newCredential(deepseek)

	if got := len(a.providerCtrl.credentialsFor(other.ID)); got != before {
		t.Fatalf("other provider credential count = %d, want %d", got, before)
	}
	for _, profile := range a.providerCtrl.credentialsFor(deepseek.ID) {
		if profile.ProviderID != deepseek.ID {
			t.Fatalf("credential %q owned by %q, want %q", profile.ID, profile.ProviderID, deepseek.ID)
		}
	}
	if deepseek.CredentialID == "" || a.providerCtrl.credentialByID(deepseek.CredentialID).ProviderID != deepseek.ID {
		t.Fatalf("selected credential not owned by its provider: %q", deepseek.CredentialID)
	}
}

// Older settings carry no owner on the profiles. The provider pointing at a
// profile adopts it, so its key stays reachable without any copying.
func TestUnownedCredentialIsAdoptedByItsProvider(t *testing.T) {
	a := newTestApp(t)
	provider := &a.settings.Providers[0]
	profile := a.providerCtrl.credentialByID(provider.CredentialID)
	if profile == nil {
		t.Fatal("provider has no credential to unown")
	}
	profile.ProviderID = ""
	a.providerCtrl.apiKeys[credentialAccount(profile.ID)] = "adopted-key"

	a.providerCtrl.ensureCredentialProfiles()

	if profile.ProviderID != provider.ID {
		t.Fatalf("owner = %q, want %q", profile.ProviderID, provider.ID)
	}
	if got := a.providerCtrl.providerAPIKey(provider); got != "adopted-key" {
		t.Fatalf("provider key = %q, want the adopted credential's key", got)
	}
}

// A provider that ended up with several same-named profiles keeps only the one
// it points at: a picker of three rows all named 默认 cannot say which key each
// holds, and older builds added one more default on every start where the save
// failed.
func TestDuplicateCredentialNamesCollapseToThePointedOne(t *testing.T) {
	a := newTestApp(t)
	provider := &a.settings.Providers[0]
	provider.CredentialID = "keep"
	a.settings.Credentials = []models.APICredentialProfile{
		{ID: "keep", Name: "默认", ProviderID: provider.ID},
		{ID: "dup1", Name: "默认", ProviderID: provider.ID},
		{ID: "dup2", Name: "默认", ProviderID: provider.ID},
	}
	a.providerCtrl.apiKeys[credentialAccount("dup1")] = "secret1"
	a.providerCtrl.apiKeys[credentialAccount("dup2")] = "secret2"

	a.providerCtrl.ensureCredentialProfiles()

	own := a.providerCtrl.credentialsFor(provider.ID)
	if len(own) != 1 || own[0].ID != "keep" {
		t.Fatalf("credentials = %+v, want only the pointed one", own)
	}
	if got := a.providerCtrl.APIKey(credentialAccount("dup1")); got != "" {
		t.Fatalf("duplicate credential kept its secret: %q", got)
	}
	if got := a.providerCtrl.APIKey(credentialAccount("dup2")); got != "" {
		t.Fatalf("duplicate credential kept its secret: %q", got)
	}
}
