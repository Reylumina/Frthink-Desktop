package app

import (
	"strings"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/workflow"
)

// newProviderClient builds the client every network path uses. Keeping that in one
// place holds the token accounting identical across generation, translation, world
// refresh and the maintenance passes, which otherwise each carried their own copy of
// the same closure and could drift apart one feature at a time.
func (a *App) newProviderClient(provider *models.ProviderSetting, key string) llm.Client {
	return llm.NewClient(provider.BaseURLForDisplay(), key, *provider, func(tokens int) {
		a.Update(func() {
			a.settings.TokenUsageTotal += tokens
			writeSignal(a, &a.usageRev, a.usageRev.Peek()+1)
		})
	})
}

func (a *App) providerUsable(provider *models.ProviderSetting) bool {
	if provider == nil || !provider.Enabled {
		return false
	}
	if strings.TrimSpace(a.providerAPIKey(provider)) == "" && !workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay()) {
		return false
	}
	return true
}

func (a *App) readyProvider(provider *models.ProviderSetting) (*models.ProviderSetting, string, bool) {
	if !a.providerUsable(provider) {
		if provider == nil {
			a.Toast("先在设置里添加 AI 服务商")
			return nil, "", false
		}
		if !provider.Enabled {
			a.Toast("服务商已停用，请在设置中启用")
			return nil, "", false
		}
		a.Toast("先在设置里填写 " + provider.DisplayTitle() + " 的 API Key")
		return nil, "", false
	}
	key := a.providerAPIKey(provider)
	return provider, key, true
}
