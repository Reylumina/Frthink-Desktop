package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"frthink/internal/core/models"
	"frthink/internal/core/workflow"
	"frthink/internal/engine/workspace"
)

func (c *providersController) fetchProviderModels(provider *models.ProviderSetting, announce bool) {
	if provider == nil {
		return
	}
	key := c.providerAPIKey(provider)
	if !c.providerCanFetchModels(provider, key, announce) {
		return
	}
	c.ensureModelFetchState()
	if !announce && c.skipAutomaticModelFetch(provider.ID) {
		return
	}
	c.beginProviderModelFetch(provider.ID)
	snapshot := provider.Clone()
	go c.runProviderModelFetch(snapshot, key, announce)
}

func (c *providersController) providerCanFetchModels(
	provider *models.ProviderSetting,
	key string,
	announce bool,
) bool {
	if strings.TrimSpace(key) != "" || workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay()) {
		return true
	}
	if announce {
		c.app.Toast("先填写 API Key")
	}
	return false
}

func (c *providersController) ensureModelFetchState() {
	if c.chatModelBusy == nil {
		c.chatModelBusy = map[string]bool{}
	}
	if c.chatModelOptions == nil {
		c.chatModelOptions = map[string][]string{}
	}
	if c.chatModelErr == nil {
		c.chatModelErr = map[string]string{}
	}
}

func (c *providersController) skipAutomaticModelFetch(providerID string) bool {
	if _, ok := c.chatModelOptions[providerID]; ok {
		return true
	}
	if c.chatModelBusy[providerID] {
		return true
	}
	return c.chatModelErr[providerID] != ""
}

func (c *providersController) beginProviderModelFetch(providerID string) {
	c.chatModelBusy[providerID] = true
	c.chatModelErr[providerID] = ""
	c.bumpProviderRev()
}

func (c *providersController) runProviderModelFetch(
	snapshot models.ProviderSetting,
	key string,
	announce bool,
) {
	a := c.app
	ctx, cancel := a.networkContext(30 * time.Second)
	defer cancel()
	names, err := a.providerRuntime().ListModels(ctx, snapshot, key)
	a.Update(func() {
		c.finishProviderModelFetch(snapshot, names, err, announce)
	})
}

func (c *providersController) finishProviderModelFetch(
	snapshot models.ProviderSetting,
	names []string,
	err error,
	announce bool,
) {
	c.chatModelBusy[snapshot.ID] = false
	switch {
	case err != nil:
		c.chatModelErr[snapshot.ID] = err.Error()
		if announce {
			c.app.Toast("获取模型失败：" + err.Error())
		}
	case len(names) == 0:
		c.chatModelErr[snapshot.ID] = "服务商未返回任何模型"
		if announce {
			c.app.Toast("服务商未返回任何模型")
		}
	default:
		c.storeFetchedProviderModels(snapshot, names, announce)
	}
	c.bumpProviderRev()
}

func (c *providersController) storeFetchedProviderModels(
	snapshot models.ProviderSetting,
	names []string,
	announce bool,
) {
	c.chatModelOptions[snapshot.ID] = names
	c.chatModelErr[snapshot.ID] = ""
	if announce {
		c.announceFetchedProviderModels(snapshot, names)
	}
	c.app.writer.ensureReasoningCaps(&snapshot)
}

func (c *providersController) announceFetchedProviderModels(
	snapshot models.ProviderSetting,
	names []string,
) {
	a := c.app
	if i := slices.IndexFunc(a.settings.Providers, func(provider models.ProviderSetting) bool {
		return provider.ID == snapshot.ID && strings.TrimSpace(provider.Model) == ""
	}); i >= 0 {
		a.settings.Providers[i].Model = names[0]
		a.syncProvidersFromSettings()
		a.scheduleSettingsSave()
		if a.settings.ActiveProviderID == snapshot.ID {
			a.writer.bumpComposerPill()
		}
	}
	a.Toast(fmt.Sprintf("已获取 %d 个模型", len(names)))
}

// FetchProviderModels queries the provider's /models endpoint off the UI thread
// and populates the model picker for this provider.
func (c *providersController) FetchProviderModels(provider *models.ProviderSetting) {
	c.fetchProviderModels(provider, true)
}

// TestProvider sends one short request off the UI thread.
func (c *providersController) TestProvider(provider *models.ProviderSetting) {
	a := c.app
	key := c.providerAPIKey(provider)
	if key == "" && !workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay()) {
		a.Toast("先填写 API Key")
		return
	}
	a.Toast("正在测试 " + provider.DisplayTitle() + "…")
	snapshot := provider.Clone()
	go func() {
		ctx, cancel := a.networkContext(60 * time.Second)
		defer cancel()
		elapsedDur, err := a.providerRuntime().TestConnection(ctx, snapshot, key)
		elapsed := elapsedDur.Milliseconds()
		a.Update(func() {
			if err != nil {
				a.Toast(snapshot.DisplayTitle() + " 连接失败：" + err.Error())
			} else {
				a.Toast(fmt.Sprintf("%s 连接成功（%d ms）", snapshot.DisplayTitle(), elapsed))
			}
		})
	}()
}

func (c *providersController) selectProvider(index int) {
	a := c.app
	if index < 0 || index >= len(a.settings.Providers) {
		return
	}
	c.settingsProvider = index
	c.apiKeyDraft = c.providerAPIKey(&a.settings.Providers[index])
	c.settingsStatus = ""
	c.bumpProviderRev()
}

// isLockedProvider reports whether id is one of the initial five built-in
// providers (the first entry of each SelectableProviderKinds). Built-in
// providers stay locked so the author cannot accidentally delete them.
func (c *providersController) isLockedProvider(id string) bool {
	if id == "" {
		return false
	}
	a := c.app
	return slices.ContainsFunc(models.SelectableProviderKinds(), func(kind models.ProviderKind) bool {
		i := slices.IndexFunc(a.settings.Providers, func(provider models.ProviderSetting) bool {
			return provider.Kind == kind
		})
		return i >= 0 && a.settings.Providers[i].ID == id
	})
}

func (c *providersController) deleteProvider(id string) {
	if c.isLockedProvider(id) {
		return
	}
	a := c.app
	idx := slices.IndexFunc(a.settings.Providers, func(provider models.ProviderSetting) bool {
		return provider.ID == id
	})
	if idx < 0 {
		return
	}
	removed := a.settings.Providers[idx]
	legacyAccounts := []string{removed.ID, legacyProviderKeyAccount(&removed)}
	delete(c.chatModelOptions, removed.ID)
	delete(c.chatModelBusy, removed.ID)
	delete(c.chatModelErr, removed.ID)

	a.mutateProviders(func(list *[]models.ProviderSetting) {
		*list = slices.Delete(*list, idx, idx+1)
	})
	// The credential profile, and its secret, go only after the provider list
	// no longer references them; another provider may share the profile.
	c.pruneCredential(removed.CredentialID)
	for _, account := range legacyAccounts {
		if account != "" {
			_ = c.SetAPIKey(account, "")
		}
	}
	if a.settings.ActiveProviderID == removed.ID {
		if len(a.settings.Providers) > 0 {
			a.settings.ActiveProviderID = a.settings.Providers[0].ID
		} else {
			a.settings.ActiveProviderID = ""
		}
	}
	if a.settings.TranslationProviderID == removed.ID {
		a.settings.TranslationProviderID = ""
	}
	if c.settingsProvider >= len(a.settings.Providers) {
		c.settingsProvider = max(0, len(a.settings.Providers)-1)
	}
	c.ensureAPIKeyDraft()
	c.settingsStatus = "已删除服务商"
	a.scheduleSettingsSave()
	c.bumpProviderRev()
}

// addProviderKind appends a service of the chosen kind and selects it, so the author lands
// on the fields the new service needs.
func (c *providersController) addProviderKind(label string) {
	a := c.app
	kind := models.ProviderDeepSeek
	switch label {
	case "OpenRouter":
		kind = models.ProviderOpenRouter
	case "Claude":
		kind = models.ProviderAnthropic
	case "Gemini":
		kind = models.ProviderGemini
	case "自定义服务商", "OpenAI 兼容":
		kind = models.ProviderOpenAICompatible
	}
	provider := models.NewProviderSetting(kind)
	a.mutateProviders(func(list *[]models.ProviderSetting) {
		*list = append(*list, provider)
	})
	c.ensureCredentialProfiles()
	c.settingsProvider = len(a.settings.Providers) - 1
	c.apiKeyDraft = ""
	c.settingsStatus = ""
	a.scheduleSettingsSave()
	c.bumpProviderRev()
}

// invalidateProviderModels clears cached model lists and fetch errors for a
// provider so the composer refetches models after configuration changes.
func (c *providersController) invalidateProviderModels(providerID string) {
	if providerID == "" {
		return
	}
	if c.chatModelErr != nil {
		delete(c.chatModelErr, providerID)
	}
	if c.chatModelOptions != nil {
		delete(c.chatModelOptions, providerID)
	}
}

func kindChoices() []string {
	return []string{"DeepSeek", "OpenRouter", "Claude", "Gemini", "自定义服务商"}
}

func credentialPoolCount(profiles []*models.APICredentialProfile) int {
	count := 0
	for _, p := range profiles {
		if p != nil && p.EnabledInPool {
			count++
		}
	}
	return count
}

// swapProtocolBaseURL moves a provider's base URL between its OpenAI-compatible
// and Anthropic addresses when the protocol changes. An address the author typed
// is kept: only known vendor addresses, or an empty field, are replaced.
func (c *providersController) swapProtocolBaseURL(provider *models.ProviderSetting, from, to models.OpenAIWireProtocol) {
	current := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	if provider.Kind == models.ProviderDeepSeek {
		def := strings.TrimRight(models.ProviderDeepSeek.DefaultBaseURL(), "/")
		alt := def + "/anthropic"
		old := def
		if from == models.WireAnthropicMessages {
			old = alt
		}
		next := def
		if to == models.WireAnthropicMessages {
			next = alt
		}
		if current == "" || strings.EqualFold(current, old) {
			provider.BaseURL = next
		}
		return
	}
	preset := provider.ResolvedPreset()
	if preset == nil || *preset == models.PresetCustom {
		return
	}
	old := strings.TrimRight(preset.BaseURLFor(from), "/")
	if current == "" || strings.EqualFold(current, old) {
		provider.BaseURL = preset.BaseURLFor(to)
	}
}

type remoteTaskPoller struct {
	controller *pcCoreController
	session    *Session
	taskID     string
	cfg        workspace.RemoteCoreConfig
	owner      string
	cursor     int
}

func (p *remoteTaskPoller) run(ctx context.Context) {
	a := p.controller.app
	defer a.runOnUI(func() {
		if ctx.Err() == nil {
			delete(p.controller.remotePollCancels, p.taskID)
		}
	})
	ticker := time.NewTicker(remoteTaskPollInterval)
	defer ticker.Stop()
	for {
		if !waitForPollTick(ctx, ticker) || a.closed.Load() {
			return
		}
		done, ok := p.pollOnce(ctx)
		if !ok {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		if done {
			return
		}
	}
}

func waitForPollTick(ctx context.Context, ticker *time.Ticker) bool {
	select {
	case <-ctx.Done():
		return false
	case <-ticker.C:
		return true
	}
}

func (p *remoteTaskPoller) pollOnce(ctx context.Context) (done, ok bool) {
	updated, ok := p.request(ctx)
	if !ok {
		return false, false
	}
	terminal := isTerminalRemoteTaskStatus(updated.Status)
	p.controller.app.runOnUI(func() {
		p.apply(ctx, updated)
	})
	finished := terminal && (p.cursor >= updated.Completed || len(updated.Segments) == 0)
	return finished, true
}

func (p *remoteTaskPoller) request(ctx context.Context) (models.ManagedTranslationTask, bool) {
	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	updated, err := p.controller.app.providerRuntime().GetRemoteTranslationTask(
		reqCtx, p.cfg, p.taskID, p.cursor, 16,
	)
	cancel()
	if err != nil {
		return updated, false
	}
	for _, seg := range updated.Segments {
		if seg.Index+1 > p.cursor {
			p.cursor = seg.Index + 1
		}
	}
	return updated, true
}

func (p *remoteTaskPoller) apply(ctx context.Context, updated models.ManagedTranslationTask) {
	if ctx.Err() != nil {
		return
	}
	c := p.controller
	c.upsertRemoteTask(updated)
	p.mergeTranslations(updated)
	c.bumpRev()
}

func (p *remoteTaskPoller) mergeTranslations(updated models.ManagedTranslationTask) bool {
	s := p.session
	a := p.controller.app
	if s == nil || a.session != s || len(updated.Segments) == 0 {
		return false
	}
	merged := false
	for _, seg := range updated.Segments {
		if seg.Index < 0 || seg.Index >= len(s.translator.TranslationPlan) || strings.TrimSpace(seg.Text) == "" {
			continue
		}
		s.translator.applyTranslation(s.translator.TranslationPlan[seg.Index], seg.Text, p.owner)
		merged = true
	}
	if merged {
		s.translator.saveTranslationsNow(a)
		s.translator.bumpRev(a)
	}
	return merged
}
