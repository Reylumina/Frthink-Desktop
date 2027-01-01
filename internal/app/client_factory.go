package app

import (
	"frthink/internal/core/models"
)

func (a *App) readyProvider(provider *models.ProviderSetting) (*models.ProviderSetting, string, bool) {
	if !a.providerCtrl.usable(provider) {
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
