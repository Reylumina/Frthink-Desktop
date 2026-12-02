package app

import (
	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

// newProviderClient builds the client every network path uses. Keeping that in one
// place holds the token accounting identical across generation, translation, world
// refresh and the maintenance passes, which otherwise each carried their own copy of
// the same closure and could drift apart one feature at a time.
func (a *App) newProviderClient(provider *models.ProviderSetting, key string) llm.Client {
	return llm.NewClient(provider.BaseURLForDisplay(), key, *provider, func(tokens int) {
		a.Update(func() {
			a.settings.TokenUsageTotal += tokens
			a.Invalidate()
		})
	})
}

// narrativeSyncProvider returns the configured world-sync provider, or falls
// back to the active provider when unset.
func (a *App) narrativeSyncProvider() *models.ProviderSetting {
	if id := a.settings.NarrativeSyncProviderID; id != "" {
		for i := range a.settings.Providers {
			if a.settings.Providers[i].ID == id {
				return &a.settings.Providers[i]
			}
		}
	}
	return a.settings.ActiveProvider()
}
