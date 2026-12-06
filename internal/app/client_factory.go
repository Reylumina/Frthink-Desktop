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

func (a *App) readyProvider(provider *models.ProviderSetting) (*models.ProviderSetting, string, bool) {
	if provider == nil {
		a.Toast("先在设置里添加 AI 服务商")
		return nil, "", false
	}
	key := a.providerAPIKey(provider)
	if key == "" && !isLoopbackBaseURL(provider.BaseURLForDisplay()) {
		a.Toast("先在设置里填写 " + provider.DisplayTitle() + " 的 API Key")
		return nil, "", false
	}
	return provider, key, true
}
