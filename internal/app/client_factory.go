package app

import (
	"strings"

	"frthink/internal/core/models"
	"frthink/internal/core/workflow"
)

func (a *App) providerUsable(provider *models.ProviderSetting) bool {
	if provider == nil || !provider.Enabled {
		return false
	}
	if strings.TrimSpace(a.providerCtrl.providerAPIKey(provider)) == "" && !workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay()) {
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
	key := a.providerCtrl.providerAPIKey(provider)
	return provider, key, true
}
