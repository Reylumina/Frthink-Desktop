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
