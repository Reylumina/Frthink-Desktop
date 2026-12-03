package app

import (
	"context"
	"fmt"
	"net/url"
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

// The provider tab is the settings page's largest module: the strip of configured
// services, the two cards that edit the selected one, the connection test and the two
// bits of shared state a provider row asks about. Keeping it out of settings.go leaves
// that file to the page frame, the appearance form and the skill workspace.

// providerStrip is the horizontal list of configured services. The add control is a
// quiet text action with a menu rather than a select and a button on their own row: a
// provider is configured once and then the strip is read, so the create action belongs
// in a menu while the services stay one click away.
func (a *App) providerStrip(c *ui.Context) {
	p := deskPalette(c.Theme())
	ui.Column(c).FillWidth().Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
			ui.Text(c, "AI 服务商").FontSize(TypeHeadingSize).FontWeight(600)
			ui.Spacer(c).Grow(1)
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
				tab := clickableBase(c).Label(provider.DisplayTitle()).Height(ControlHeightSmall).Padding(0, Space1).
					Radius(0).Background(ui.Transparent).Transition(motionSurface)
				if active {
					tab.BorderWidth(0, 0, 2, 0).BorderColor(p.Accent)
				} else {
					tab.Border(0, ui.Transparent)
				}
				tab.Children(func() {
					color := p.InkMuted
					weight := 400
					if active {
						color, weight = p.Ink, 600
					} else if tab.Hovered() {
						color = p.Ink
					}
					ui.Text(c, provider.DisplayTitle()).FontSize(TypeUISize).FontWeight(weight).
						TextColor(color).MaxLines(1)
				})
				if tab.Clicked() {
					a.selectProvider(i)
				}
			}
		})
		ui.Divider(c)
	})
}

func (a *App) providerCurrentCard(c *ui.Context) {
	p := deskPalette(c.Theme())
	active := a.settings.ActiveProvider()
	title := "尚未选择 AI 服务商"
	hasKey := false
	if active != nil {
		model := active.ResolvedModel()
		if model == "" {
			model = "未填写模型"
		}
		title = fmt.Sprintf("%s（%s）", active.DisplayTitle(), model)
		hasKey = strings.TrimSpace(a.providerAPIKey(active)) != ""
	}
	moduleCard(c, moduleHead{Title: "当前使用", Actions: func() {
		if active != nil {
			if hasKey {
				statusPill(c, "可用")
			} else {
				statusPillIn(c, "缺 Key", p.Warning)
			}
			if quietButton(c, "测试连接").Clicked() {
				a.TestProvider(active)
			}
		}
	}}, func() {
		ui.Text(c, title).FontSize(TypeUISize).TextColor(p.Ink).MaxLines(1)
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
		divider(c)
		ui.Column(c).FillWidth().Gap(Space1).Children(func() {
			settingLabel(c, "摘要模型")
			settingTextInput(c, &a.settings.SummaryModel, "摘要模型", "留空则跟随当前模型", false)
		})
	})
}

func (a *App) providerEditor(c *ui.Context) {
	provider := a.selectedProvider()
	if provider == nil {
		ui.Text(c, "尚未选择 AI 服务商").TextColor(c.Theme().TextMuted)
		return
	}
	ui.Column(c).Gap(Space5).Children(func() {
		a.providerConnection(c, provider)
		a.providerGeneration(c, provider)
	})
}

// providerBudgets is the global context budget. It is not a provider field,
// but it is set once while the provider is chosen, so it sits beside the
// generation card instead of in the appearance page, where a token ceiling had
// nothing to do with how the page looks.
func (a *App) providerBudgets(c *ui.Context) {
	moduleCard(c, moduleHead{Title: "长上下文预算", Hint: "对所有服务商生效。"}, func() {
		ui.Row(c).FillWidth().Gap(PanelGutter).Children(func() {
			settingSlider(c, "输入预算", fmt.Sprintf("%d token", a.settings.InputBudgetTokens), func() {
				budget := float64(a.settings.InputBudgetTokens)
				notchSlider(c, &budget, 4096, 204800, 4096)
				if int(budget) != a.settings.InputBudgetTokens {
					a.settings.InputBudgetTokens = int(budget)
				}
			}).Grow(1)
			settingSlider(c, "单轮输出上限", fmt.Sprintf("%d token", a.settings.ReservedOutputTokens), func() {
				reserve := float64(a.settings.ReservedOutputTokens)
				notchSlider(c, &reserve, 4096, 131072, 4096)
				if int(reserve) != a.settings.ReservedOutputTokens {
					a.settings.ReservedOutputTokens = int(reserve)
				}
			}).Grow(1)
		})
		promptBudget := a.settings.InputBudgetTokens - a.settings.ReservedOutputTokens
		if promptBudget < 0 {
			promptBudget = 0
		}
		divider(c)
		settingsValueRow(c, "提示词预算", fmt.Sprintf("%d token", promptBudget))
	})
}

// providerConnection holds what it takes to reach the service, and the checks that belong to
// it: a test call, whether it is the active provider, which one translates.
func (a *App) providerConnection(c *ui.Context, provider *models.ProviderSetting) {
	moduleCard(c, moduleHead{Title: provider.DisplayTitle(), Hint: "服务地址与凭据。", Actions: func() {
		if !isNarrow(c) {
			a.providerActions(c, provider)
		}
	}}, func() {
		if provider.Kind == models.ProviderOpenAICompatible {
			a.customProviderPickers(c, provider)
		}
		basePlaceholder := provider.Kind.DefaultBaseURL()
		if basePlaceholder == "" {
			basePlaceholder = "https://host/v1"
		}
		modelPlaceholder := provider.Kind.DefaultModel()
		if modelPlaceholder == "" {
			modelPlaceholder = "模型名"
		}
		if isNarrow(c) {
			settingLabel(c, "服务地址")
			settingTextInput(c, &provider.BaseURL, "服务地址", basePlaceholder, false)
			settingLabel(c, "模型")
			settingTextInput(c, &provider.Model, "模型", modelPlaceholder, false)
		} else {
			ui.Row(c).FillWidth().Gap(PanelGutter).Children(func() {
				ui.Column(c).Grow(1).Gap(Space1).Children(func() {
					settingLabel(c, "服务地址")
					settingTextInput(c, &provider.BaseURL, "服务地址", basePlaceholder, false)
				})
				ui.Column(c).Grow(1).Gap(Space1).Children(func() {
					settingLabel(c, "模型")
					settingTextInput(c, &provider.Model, "模型", modelPlaceholder, false)
				})
			})
		}
		ui.Column(c).Gap(Space1).Children(func() {
			settingLabel(c, "API Key")
			settingTextInput(c, &a.apiKeyDraft, "API Key", "sk-…", true)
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
	moduleCard(c, moduleHead{Title: "生成参数", Hint: "越往下越少改。"}, func() {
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

func (a *App) customProviderPickers(c *ui.Context, provider *models.ProviderSetting) {
	prevPreset := models.PresetCustom
	if resolved := provider.ResolvedPreset(); resolved != nil {
		prevPreset = *resolved
	}
	selectedPreset := prevPreset
	selectedProto := provider.EffectiveWireProtocol()

	renderPickers := func() {
		ui.Column(c).Grow(1).Gap(Space1).Children(func() {
			settingLabel(c, "服务端点")
			selectField(c, &selectedPreset, models.AllOpenAICompatiblePresets(), func(p models.OpenAICompatiblePreset) string {
				return p.Title()
			}, 0, ControlHeightComfort)
		})
		ui.Column(c).Grow(1).Gap(Space1).Children(func() {
			settingLabel(c, "接口协议")
			selectField(c, &selectedProto, models.AllOpenAIWireProtocols(), func(p models.OpenAIWireProtocol) string {
				return p.Title()
			}, 0, ControlHeightComfort)
		})
	}
	if isNarrow(c) {
		ui.Column(c).FillWidth().Gap(Space3).Children(renderPickers)
	} else {
		ui.Row(c).FillWidth().Gap(PanelGutter).Children(renderPickers)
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
			provider.BaseURL = preset.DefaultBaseURL()
			if preset == models.PresetOpenCodeGo {
				provider.Model = models.ProviderOpenCodeGo.DefaultModel()
			}
		}
		a.apiKeyDraft = a.providerAPIKey(provider)
		a.scheduleSettingsSave()
	}
	if selectedProto != provider.EffectiveWireProtocol() {
		proto := selectedProto
		provider.WireProtocol = &proto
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
		}
		if a.settings.TranslationProviderID == provider.ID {
			statusPill(c, "翻译")
		} else if textAction(c, "设为翻译").Clicked() {
			a.settings.TranslationProviderID = provider.ID
			a.settingsStatus = "翻译服务商已切换"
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
