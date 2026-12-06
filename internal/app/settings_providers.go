package app

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

func isLoopbackBaseURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

// providerStrip is the horizontal list of configured providers with an add menu.
func (a *App) providerStrip(c *ui.Context) {
	ui.Column(c).FillWidth().Gap(Space2).Children(func() {
		ruledSectionHead(c, "AI 服务商", fmt.Sprintf("%d 个", len(a.settings.Providers)), func() {
			add := textAction(c, "添加服务商")
			add.Menu(func(m *ui.Menu) {
				for _, kind := range kindChoices() {
					if m.Item(kind).Chosen() {
						a.addProviderKind(kind)
					}
				}
			})
		})
		ui.Row(c).FillWidth().Gap(Space5).Wrap().AlignItems(ui.Center).Padding(Space1, 0).Children(func() {
			for i := range a.settings.Providers {
				provider := a.settings.Providers[i]
				active := i == a.settingsProvider
				tab := underlineTab(c, provider.DisplayTitle(), active, TypeUISize, ControlHeightSmall, Space1)
				if tab.Clicked() {
					a.selectProvider(i)
				}
			}
		})
	})
}

func (a *App) taskModelsCard(c *ui.Context) {
	p := deskPalette(c.Theme())
	ids := make([]string, 0, 1+len(a.settings.Providers))
	ids = append(ids, "")
	labelFor := func(id string) string {
		if id == "" {
			return "跟随当前"
		}
		for _, item := range a.settings.Providers {
			if item.ID == id {
				if model := item.ResolvedModel(); model != "" {
					return item.DisplayTitle() + " · " + model
				}
				return item.DisplayTitle()
			}
		}
		return "跟随当前"
	}
	for _, item := range a.settings.Providers {
		ids = append(ids, item.ID)
	}
	moduleCard(c, moduleHead{Title: "任务模型", Hint: "为不同任务单独指定服务商或模型。"}, func() {
		ui.Row(c).FillWidth().MinHeight(ControlHeightRow).Gap(Space3).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "翻译模型").FontSize(TypeUISize).TextColor(p.Ink).Grow(1)
			transID := a.settings.TranslationProviderID
			selectField(c, &transID, ids, labelFor, 240, ControlHeightComfort)
			if transID != a.settings.TranslationProviderID {
				a.settings.TranslationProviderID = transID
				a.scheduleSettingsSave()
			}
		})
		ui.Row(c).FillWidth().MinHeight(ControlHeightRow).Gap(Space3).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "摘要模型").FontSize(TypeUISize).TextColor(p.Ink).Grow(1)
			before := a.settings.SummaryModel
			ui.Column(c).Width(240).Children(func() {
				settingTextInput(c, &a.settings.SummaryModel, "摘要模型", "留空则跟随当前模型", false)
			})
			if a.settings.SummaryModel != before {
				a.scheduleSettingsSave()
			}
		})
	})
}

func (a *App) providerEditor(c *ui.Context) {
	provider := a.selectedProvider()
	if provider == nil {
		ui.Text(c, "尚未选择 AI 服务商").TextColor(c.Theme().TextMuted)
		return
	}
	ui.Column(c).Key("provider:" + provider.ID).Gap(Space5).Transition(motionTabSwap).Children(func() {
		a.providerConnection(c, provider)
		a.providerGeneration(c, provider)
	})
}

var (
	inputBudgetStops  = []int{8192, 32768, 65536, 131072, 262144, 524288}
	outputBudgetStops = []int{4096, 8192, 16384, 32768, 65536}
)

// providerBudgets configures the global context budget across all providers
// using discrete power-of-two stops (input 8K/32K/64K/128K/256K/512K, output
// 4K/8K/16K/32K/64K) so every tick on the rail matches a snap stop.
func (a *App) providerBudgets(c *ui.Context) {
	moduleCard(c, moduleHead{Title: "长上下文预算", Hint: "控制每轮发送给模型的上下文长度与单次回复上限。"}, func() {
		ui.Row(c).FillWidth().Gap(PanelGutter).Children(func() {
			settingSlider(c, "输入预算", fmt.Sprintf("%dK（%d token）", a.settings.InputBudgetTokens/1024, a.settings.InputBudgetTokens), func() {
				orig := slices.Index(inputBudgetStops, a.settings.InputBudgetTokens)
				if orig < 0 {
					orig = 3
				}
				idx := float64(orig)
				notchSlider(c, &idx, 0, float64(len(inputBudgetStops)-1), 1)
				if chosen := int(idx); chosen != orig {
					a.settings.InputBudgetTokens = inputBudgetStops[chosen]
					a.scheduleSettingsSave()
				}
			}).Grow(1)
			settingSlider(c, "单轮输出上限", fmt.Sprintf("%dK（%d token）", a.settings.ReservedOutputTokens/1024, a.settings.ReservedOutputTokens), func() {
				orig := slices.Index(outputBudgetStops, a.settings.ReservedOutputTokens)
				if orig < 0 {
					orig = 3
				}
				idx := float64(orig)
				notchSlider(c, &idx, 0, float64(len(outputBudgetStops)-1), 1)
				if chosen := int(idx); chosen != orig {
					a.settings.ReservedOutputTokens = outputBudgetStops[chosen]
					a.scheduleSettingsSave()
				}
			}).Grow(1)
		})
		promptBudget := a.settings.InputBudgetTokens - a.settings.ReservedOutputTokens
		if promptBudget < 0 {
			promptBudget = 0
		}
		settingsValueRow(c, "提示词预算", fmt.Sprintf("%dK（%d token）", promptBudget/1024, promptBudget))
	})
}

// providerConnection holds what it takes to reach the service, and the checks that belong to
// it: a test call, whether it is the active provider, which one translates.
func (a *App) providerConnection(c *ui.Context, provider *models.ProviderSetting) {
	moduleCard(c, moduleHead{Title: provider.DisplayTitle(), Hint: "配置服务地址、模型与 API Key。", Actions: func() {
		if !isNarrow(c) {
			a.providerActions(c, provider)
		}
	}}, func() {
		if provider.Kind == models.ProviderOpenAICompatible || provider.Kind == models.ProviderDeepSeek {
			a.providerProtocolPickers(c, provider)
		}
		basePlaceholder := provider.Kind.DefaultBaseURL()
		if basePlaceholder == "" {
			basePlaceholder = "https://host/v1"
		}
		modelPlaceholder := provider.Kind.DefaultModel()
		if modelPlaceholder == "" {
			modelPlaceholder = "模型名"
		}
		prevURL, prevModel := provider.BaseURL, provider.Model
		urlCol := func() {
			ui.Column(c).Grow(1).Gap(Space1).Children(func() {
				settingLabel(c, "服务地址")
				settingTextInput(c, &provider.BaseURL, "服务地址", basePlaceholder, false)
			})
		}
		modelCol := func() {
			ui.Column(c).Grow(1).Gap(Space1).Children(func() {
				settingLabel(c, "模型")
				settingTextInput(c, &provider.Model, "模型", modelPlaceholder, false)
			})
		}
		if isNarrow(c) {
			urlCol()
			modelCol()
		} else {
			ui.Row(c).FillWidth().Gap(PanelGutter).Children(func() {
				urlCol()
				modelCol()
			})
		}
		if provider.BaseURL != prevURL || provider.Model != prevModel {
			a.scheduleSettingsSave()
		}
		ui.Column(c).Gap(Space1).Children(func() {
			settingLabel(c, "API Key")
			before := a.apiKeyDraft
			settingTextInput(c, &a.apiKeyDraft, "API Key", "sk-…", true)
			if a.apiKeyDraft != before {
				a.autosaveAPIKey(provider)
			}
		})
		if list := a.chatModelOptions[provider.ID]; len(list) > 0 {
			ui.Column(c).Gap(Space1).Children(func() {
				settingLabel(c, fmt.Sprintf("可用模型列表（%d 个）", len(list)))
				selected := provider.Model
				selectField(c, &selected, list, func(m string) string { return m }, 0, ControlHeightComfort)
				if selected != "" && selected != provider.Model {
					provider.Model = selected
					a.scheduleSettingsSave()
				}
			})
		} else if errText := a.chatModelErr[provider.ID]; errText != "" {
			ui.Text(c, "获取模型失败："+errText).FontSize(TypeCaptionSize).TextColor(deskPalette(c.Theme()).Danger)
		}
		if isNarrow(c) {
			a.providerActions(c, provider)
		}
	})
}

// providerGeneration holds what the service answers with: temperature, the output ceiling,
// streaming, and whether it takes part at all. The reasoning level lives beside the
// composer, where the author sets it for the next reply.
func (a *App) providerGeneration(c *ui.Context, provider *models.ProviderSetting) {
	moduleCard(c, moduleHead{Title: "生成参数", Hint: "调整生成随机度、单次输出上限与启用状态。"}, func() {
		ui.Row(c).FillWidth().Gap(PanelGutter).Children(func() {
			settingSlider(c, "温度", fmt.Sprintf("%.2f", provider.Temperature), func() {
				value := provider.Temperature
				notchSlider(c, &value, 0, 2, 0.1)
				if value != provider.Temperature {
					provider.Temperature = value
				}
			}).Grow(1)
			settingSlider(c, "最大输出", fmt.Sprintf("%d", provider.MaxTokens), func() {
				value := float64(provider.MaxTokens)
				notchSlider(c, &value, 1024, 131072, 4096)
				if int(value) != provider.MaxTokens {
					provider.MaxTokens = int(value)
				}
			}).Grow(1)
		})
		settingSwitch(c, &provider.Enabled, "启用此AI服务商")
	})
}

func (a *App) providerProtocolPickers(c *ui.Context, provider *models.ProviderSetting) {
	prevProto := provider.EffectiveWireProtocol()
	selectedProto := prevProto

	if provider.Kind == models.ProviderDeepSeek {
		ui.Column(c).FillWidth().Gap(Space1).Children(func() {
			settingLabel(c, "接口协议")
			selectField(c, &selectedProto, models.AllOpenAIWireProtocols(), func(p models.OpenAIWireProtocol) string {
				return p.Title()
			}, 0, ControlHeightComfort)
		})
		if selectedProto != prevProto {
			proto := selectedProto
			a.swapProtocolBaseURL(provider, prevProto, proto)
			provider.WireProtocol = &proto
			a.scheduleSettingsSave()
		}
		return
	}

	prevPreset := models.PresetCustom
	if resolved := provider.ResolvedPreset(); resolved != nil && resolved.SupportsWireProtocol(prevProto) {
		prevPreset = *resolved
	}
	selectedPreset := prevPreset
	presets := models.OpenAICompatiblePresetsFor(selectedProto)

	renderPickers := func() {
		ui.Column(c).Grow(1).Gap(Space1).Children(func() {
			settingLabel(c, "接口协议")
			selectField(c, &selectedProto, models.AllOpenAIWireProtocols(), func(p models.OpenAIWireProtocol) string {
				return p.Title()
			}, 0, ControlHeightComfort)
		})
		ui.Column(c).Grow(1).Gap(Space1).Children(func() {
			settingLabel(c, "服务端点")
			selectField(c, &selectedPreset, presets, func(p models.OpenAICompatiblePreset) string {
				return p.Title()
			}, 0, ControlHeightComfort)
		})
	}
	if isNarrow(c) {
		ui.Column(c).FillWidth().Gap(Space3).Children(renderPickers)
	} else {
		ui.Row(c).FillWidth().Gap(PanelGutter).Children(renderPickers)
	}
	if selectedProto != prevProto {
		proto := selectedProto
		if !selectedPreset.SupportsWireProtocol(proto) {
			custom := models.PresetCustom
			provider.Preset = &custom
			if strings.EqualFold(strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/"), strings.TrimRight(selectedPreset.BaseURLFor(prevProto), "/")) {
				provider.BaseURL = ""
			}
			selectedPreset = models.PresetCustom
		} else {
			a.swapProtocolBaseURL(provider, prevProto, proto)
		}
		provider.WireProtocol = &proto
		a.apiKeyDraft = a.providerAPIKey(provider)
		a.scheduleSettingsSave()
	}
	if selectedPreset != prevPreset {
		preset := selectedPreset
		provider.Preset = &preset
		if preset == models.PresetCustom {
			if prevPreset != models.PresetCustom {
				provider.BaseURL = ""
				provider.Model = ""
			}
		} else {
			provider.BaseURL = preset.BaseURLFor(provider.EffectiveWireProtocol())
			if preset == models.PresetOpenCodeGo {
				provider.Model = models.ProviderOpenCodeGo.DefaultModel()
			}
		}
		a.apiKeyDraft = a.providerAPIKey(provider)
		a.scheduleSettingsSave()
	}
}

func (a *App) providerActions(c *ui.Context, provider *models.ProviderSetting) {
	ui.Row(c).Gap(Space4).Wrap().AlignItems(ui.Center).Children(func() {
		if textAction(c, "测试连接").Clicked() {
			a.TestProvider(provider)
		}
		fetchLabel := "获取模型"
		if a.chatModelBusy[provider.ID] {
			fetchLabel = "正在获取…"
		}
		if btn := textAction(c, fetchLabel).Disabled(a.chatModelBusy[provider.ID]); btn.Clicked() {
			a.FetchProviderModels(provider)
		}
		if a.settings.ActiveProviderID == provider.ID {
			statusPill(c, "当前")
		} else if textAction(c, "设为当前").Clicked() {
			a.settings.ActiveProviderID = provider.ID
			a.settingsStatus = "当前AI服务商已切换"
			a.scheduleSettingsSave()
		}
		if a.settings.TranslationProviderID == provider.ID {
			statusPill(c, "翻译")
		} else if textAction(c, "设为翻译").Clicked() {
			a.settings.TranslationProviderID = provider.ID
			a.settingsStatus = "翻译服务商已切换"
			a.scheduleSettingsSave()
		}
		if !a.isLockedProvider(provider.ID) {
			if dangerAction(c, "删除").Clicked() {
				a.deleteProvider(provider.ID)
			}
		}
	})
}

// FetchProviderModels queries the provider's /models endpoint off the UI thread
// and populates the model picker for this provider.
func (a *App) FetchProviderModels(provider *models.ProviderSetting) {
	if provider == nil {
		return
	}
	key := a.providerAPIKey(provider)
	if key == "" && !isLoopbackBaseURL(provider.BaseURLForDisplay()) {
		a.Toast("先填写 API Key")
		return
	}
	if a.chatModelBusy == nil {
		a.chatModelBusy = map[string]bool{}
	}
	if a.chatModelOptions == nil {
		a.chatModelOptions = map[string][]string{}
	}
	if a.chatModelErr == nil {
		a.chatModelErr = map[string]string{}
	}
	a.chatModelBusy[provider.ID] = true
	a.chatModelErr[provider.ID] = ""
	snapshot := *provider
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		client := llm.NewClient(snapshot.BaseURLForDisplay(), key, snapshot, nil)
		names, err := client.ListModels(ctx)
		a.Update(func() {
			a.chatModelBusy[snapshot.ID] = false
			if err != nil {
				a.chatModelErr[snapshot.ID] = err.Error()
				a.Toast("获取模型失败：" + err.Error())
			} else if len(names) == 0 {
				a.chatModelErr[snapshot.ID] = "服务商未返回任何模型"
				a.Toast("服务商未返回任何模型")
			} else {
				a.chatModelOptions[snapshot.ID] = names
				a.chatModelErr[snapshot.ID] = ""
				for i := range a.settings.Providers {
					if a.settings.Providers[i].ID == snapshot.ID && strings.TrimSpace(a.settings.Providers[i].Model) == "" {
						a.settings.Providers[i].Model = names[0]
						a.scheduleSettingsSave()
						break
					}
				}
				a.Toast(fmt.Sprintf("已获取 %d 个模型", len(names)))
			}
			a.Invalidate()
		})
	}()
}

// TestProvider sends one short request off the UI thread.
func (a *App) TestProvider(provider *models.ProviderSetting) {
	key := a.providerAPIKey(provider)
	if key == "" && !isLoopbackBaseURL(provider.BaseURLForDisplay()) {
		a.Toast("先填写 API Key")
		return
	}
	a.Toast("正在测试连接…")
	snapshot := *provider
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		client := llm.NewClient(snapshot.BaseURLForDisplay(), key, snapshot, nil)
		err := client.TestConnection(ctx)
		a.Update(func() {
			if err != nil {
				a.Toast("连接失败：" + err.Error())
			} else {
				a.Toast("连接成功")
			}
			a.Invalidate()
		})
	}()
}

func (a *App) selectProvider(index int) {
	if index < 0 || index >= len(a.settings.Providers) {
		return
	}
	a.settingsProvider = index
	a.apiKeyDraft = a.providerAPIKey(&a.settings.Providers[index])
	a.settingsStatus = ""
}

// isLockedProvider reports whether id is one of the initial five built-in
// providers (the first entry of each SelectableProviderKinds). Built-in
// providers stay locked so the author cannot accidentally delete them.
func (a *App) isLockedProvider(id string) bool {
	if id == "" {
		return false
	}
	for _, kind := range models.SelectableProviderKinds() {
		for i := range a.settings.Providers {
			if a.settings.Providers[i].Kind == kind {
				if a.settings.Providers[i].ID == id {
					return true
				}
				break
			}
		}
	}
	return false
}

func (a *App) deleteProvider(id string) {
	if a.isLockedProvider(id) {
		return
	}
	idx := -1
	for i := range a.settings.Providers {
		if a.settings.Providers[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	removed := a.settings.Providers[idx]
	if account := providerKeyAccount(&removed); account != "" {
		_ = a.SetAPIKey(account, "")
	}
	_ = a.SetAPIKey(removed.ID, "")
	delete(a.chatModelOptions, removed.ID)
	delete(a.chatModelBusy, removed.ID)
	delete(a.chatModelErr, removed.ID)

	a.settings.Providers = append(a.settings.Providers[:idx], a.settings.Providers[idx+1:]...)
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
	if a.settingsProvider >= len(a.settings.Providers) {
		a.settingsProvider = max(0, len(a.settings.Providers)-1)
	}
	a.ensureAPIKeyDraft()
	a.settingsStatus = "已删除服务商"
	a.scheduleSettingsSave()
	a.Invalidate()
}

// addProviderKind appends a service of the chosen kind and selects it, so the author lands
// on the fields the new service needs.
func (a *App) addProviderKind(label string) {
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
	a.settings.Providers = append(a.settings.Providers, provider)
	a.settingsProvider = len(a.settings.Providers) - 1
	a.apiKeyDraft = ""
	a.settingsStatus = ""
	a.scheduleSettingsSave()
}

func kindChoices() []string {
	return []string{"DeepSeek", "OpenRouter", "Claude", "Gemini", "自定义服务商"}
}

// swapProtocolBaseURL moves a provider's base URL between its OpenAI-compatible
// and Anthropic addresses when the protocol changes. An address the author typed
// is kept: only known vendor addresses, or an empty field, are replaced.
func (a *App) swapProtocolBaseURL(provider *models.ProviderSetting, from, to models.OpenAIWireProtocol) {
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
