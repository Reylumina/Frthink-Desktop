package app

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// providerUIState holds the settings provider selection, credential drafts,
// model picker data and background model/reasoning fetch status.
type providerUIState struct {
	// providerRev wakes only the settings provider section and its rail
	// summary, so provider state changes never rebuild the rest of the page.
	providerRev       *ui.Signal[uint64]
	settingsProvider  int
	apiKeyDraft       string
	apiKeyTimer       *time.Timer
	settingsStatus    string
	apiKeys           map[string]string
	chatModelOptions  map[string][]string
	chatModelBusy     map[string]bool
	chatModelErr      map[string]string
	chatModelMatchKey chatModelMatchKey
	chatModelMatched  []string
	chatModelMatchSet bool
	reasoningCaps     map[string]map[string]models.ReasoningCapability
	reasoningBusy     map[string]bool
	modelSearch       string
	modelSearchSig    *ui.Signal[string]
	modelMenuOpen     *ui.Signal[bool]
}

func isLoopbackBaseURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

// providerStrip is the horizontal list of configured providers with an add menu.
func (a *App) providerStrip() {
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
		ruledSectionHead("AI 服务商", fmt.Sprintf("%d 个", len(a.settings.Providers)), func() {
			add := textAction("添加服务商")
			add.Menu(func(m *ui.Menu) {
				for _, kind := range kindChoices() {
					m.Item(kind).OnClick(func() {
						a.addProviderKind(kind)
					})
				}
			})
		})
		ui.Row().Style(
			style.Width(style.Fill),
			style.Gap(Space5),
			style.Wrap(true),
			style.Align(style.Center),
			style.Padding(Space1, 0),
		).Children(func() {
			for i := range a.settings.Providers {
				provider := a.settings.Providers[i]
				active := i == a.settingsProvider
				tab := underlineTab(provider.DisplayTitle(), active, TypeUISize, ControlHeightSmall, Space1)
				tab.OnClick(func() {
					a.selectProvider(i)
				})
			}
		})
	})
}

func (a *App) taskModelsCard() {
	c := ui.Current()
	ids := make([]string, 0, 1+len(a.settings.Providers))
	ids = append(ids, "")
	labelFor := func(id string) string {
		if id == "" {
			return "跟随当前"
		}
		if i := slices.IndexFunc(a.settings.Providers, func(item models.ProviderSetting) bool {
			return item.ID == id
		}); i >= 0 {
			item := &a.settings.Providers[i]
			if model := item.ResolvedModel(); model != "" {
				return item.DisplayTitle() + " · " + model
			}
			return item.DisplayTitle()
		}
		return "跟随当前"
	}
	for _, item := range a.settings.Providers {
		ids = append(ids, item.ID)
	}
	moduleCard(moduleHead{Title: "任务模型"}, func() {
		ui.Row().Style(formRowStyle).Children(func() {
			ui.Text("翻译模型").Style(
				style.FontSize(TypeUISize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
				style.Grow(1),
			)
			transID := new(a.settings.TranslationProviderID)
			selectField(transID, ids, labelFor, 240, ControlHeightComfort, func() {
				if *transID != a.settings.TranslationProviderID {
					a.settings.TranslationProviderID = *transID
					a.scheduleSettingsSave()
					a.bumpProviderRev()
				}
			})
		})
		ui.Row().Style(formRowStyle).Children(func() {
			ui.Text("摘要模型").Style(
				style.FontSize(TypeUISize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
				style.Grow(1),
			)
			ui.Column().Style(style.Width(240)).Children(func() {
				settingTextInput(&a.settings.SummaryModel, "摘要模型", "留空则跟随当前模型", false, func() {
					a.scheduleSettingsSave()
				})
			})
		})
	})
}

func (a *App) providerEditor() {
	c := ui.Current()
	provider := a.selectedProvider()
	if provider == nil {
		ui.Text("尚未选择 AI 服务商").Style(
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
		return
	}
	ui.Column().Key("provider:"+provider.ID).Style(style.Gap(Space5), motionTabSwap).Children(func() {
		a.providerConnection(provider)
		a.providerGeneration(provider)
	})
}

var (
	inputBudgetStops  = []int{8192, 32768, 65536, 131072, 262144, 524288}
	outputBudgetStops = []int{4096, 8192, 16384, 32768, 65536}
)

// providerBudgets configures the global context budget across all providers
// using discrete power-of-two stops (input 8K/32K/64K/128K/256K/512K, output
// 4K/8K/16K/32K/64K) so every tick on the rail matches a snap stop.
func (a *App) providerBudgets() {
	inputIndex := slices.Index(inputBudgetStops, a.settings.InputBudgetTokens)
	if inputIndex < 0 {
		inputIndex = 3
	}
	outputIndex := slices.Index(outputBudgetStops, a.settings.ReservedOutputTokens)
	if outputIndex < 0 {
		outputIndex = 3
	}
	inputIdxSig := ui.NewSignal(float64(inputIndex))
	outputIdxSig := ui.NewSignal(float64(outputIndex))
	budgetReadout := func(value int) string {
		return fmt.Sprintf("%dK（%d token）", value/1024, value)
	}
	selectedStop := func(stops []int, sig *ui.Signal[float64]) int {
		index := clampStopIndex(int(sig.Get()+0.5), len(stops))
		return stops[index]
	}
	moduleCard(moduleHead{Title: "长上下文预算"}, func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(PanelGutter)).Children(func() {
			settingSliderDynamic("输入预算", func() string {
				return budgetReadout(selectedStop(inputBudgetStops, inputIdxSig))
			}, func() {
				notchSliderSignal(inputIdxSig, 0, float64(len(inputBudgetStops)-1), 1, func() {
					chosen := inputBudgetStops[clampStopIndex(int(inputIdxSig.Peek()+0.5), len(inputBudgetStops))]
					if chosen != a.settings.InputBudgetTokens {
						a.settings.InputBudgetTokens = chosen
						a.scheduleSettingsSave()
					}
				})
			}).Style(style.Grow(1))
			settingSliderDynamic("单轮输出上限", func() string {
				return budgetReadout(selectedStop(outputBudgetStops, outputIdxSig))
			}, func() {
				notchSliderSignal(outputIdxSig, 0, float64(len(outputBudgetStops)-1), 1, func() {
					chosen := outputBudgetStops[clampStopIndex(int(outputIdxSig.Peek()+0.5), len(outputBudgetStops))]
					if chosen != a.settings.ReservedOutputTokens {
						a.settings.ReservedOutputTokens = chosen
						a.scheduleSettingsSave()
					}
				})
			}).Style(style.Grow(1))
		})
		settingsValueRowDynamic("提示词预算", func() string {
			input := selectedStop(inputBudgetStops, inputIdxSig)
			output := selectedStop(outputBudgetStops, outputIdxSig)
			return budgetReadout(max(input-output, 0))
		})
	})
}

func clampStopIndex(index, count int) int {
	if index < 0 {
		return 0
	}
	if index >= count {
		return count - 1
	}
	return index
}

// providerConnection holds what it takes to reach the service, and the checks that belong to
// it: a test call, whether it is the active provider, which one translates.
func (a *App) providerConnection(provider *models.ProviderSetting) {
	c := ui.Current()
	moduleCard(moduleHead{Title: provider.DisplayTitle(), Actions: func() {
		if !isNarrow() {
			a.providerActions(provider)
		}
	}}, func() {
		if provider.Kind == models.ProviderOpenAICompatible || provider.Kind == models.ProviderDeepSeek {
			a.providerProtocolPickers(provider)
		}
		basePlaceholder := provider.Kind.DefaultBaseURL()
		if basePlaceholder == "" {
			basePlaceholder = "https://host/v1"
		}
		modelPlaceholder := provider.Kind.DefaultModel()
		if modelPlaceholder == "" {
			modelPlaceholder = "模型名"
		}
		modelList := a.chatModelOptions[provider.ID]
		urlCol := func() {
			ui.Column().Style(style.Grow(1), style.Gap(Space1)).Children(func() {
				settingLabel("服务地址")
				settingTextInput(&provider.BaseURL, "服务地址", basePlaceholder, false, func() {
					a.invalidateProviderModels(provider.ID)
					a.scheduleSettingsSave()
				})
			})
		}
		modelCol := func() {
			ui.Column().Style(style.Grow(1), style.Gap(Space1)).Children(func() {
				settingLabel("模型")
				// A fetched list makes the field a combobox, so the name can
				// be picked from it or still typed freehand; without one it
				// stays a plain input.
				if len(modelList) > 0 {
					comboField(&provider.Model, modelPlaceholder, modelList, ControlHeightComfort, func() {
						a.scheduleSettingsSave()
					})
				} else {
					settingTextInput(&provider.Model, "模型", modelPlaceholder, false, func() {
						a.scheduleSettingsSave()
					})
				}
			})
		}
		if isNarrow() {
			urlCol()
			modelCol()
		} else {
			ui.Row().Style(style.Width(style.Fill), style.Gap(PanelGutter)).Children(func() {
				urlCol()
				modelCol()
			})
		}
		ui.Column().Style(style.Gap(Space1)).Children(func() {
			settingLabel("API 凭据")
			ui.Text("可保存多套 API Key，按需切换。").Style(
				style.FontSize(TypeCaptionSize),
				style.FontWeight(400),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			own := a.credentialsFor(provider.ID)
			ids := make([]string, 0, len(own))
			labels := make(map[string]string, len(own))
			for _, profile := range own {
				ids = append(ids, profile.ID)
				labels[profile.ID] = profile.Name
			}
			if len(ids) == 0 {
				return
			}
			selected := new(provider.CredentialID)
			if *selected == "" {
				*selected = ids[0]
			}
			credential := a.credentialByID(*selected)
			ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
				selectField(selected, ids, func(id string) string { return labels[id] }, 220, ControlHeightComfort, func() {
					if *selected != provider.CredentialID {
						provider.CredentialID = *selected
						a.ensureAPIKeyDraft()
						a.invalidateProviderModels(provider.ID)
						a.scheduleSettingsSave()
						a.bumpProviderRev()
					}
				})
				if credential != nil {
					kit.TextInput(&credential.Name).Placeholder("给这把 Key 起名，如主力、备用").Style(
						style.Width(style.Fill),
						style.Grow(1),
					).OnChange(func() {
						a.scheduleSettingsSave()
					})
				}
			})
			ui.Row().Style(style.Gap(Space4), style.Align(style.Center)).Children(func() {
				textAction("新建凭据").OnClick(func() {
					a.newCredential(provider)
				})
				if len(own) > 1 {
					textAction("删除凭据").OnClick(func() {
						a.deleteCredential(provider)
					})
				}
			})
		})
		ui.Column().Style(style.Gap(Space1)).Children(func() {
			settingLabel("API Key")
			settingTextInput(&a.apiKeyDraft, "API Key", "sk-…", true, func() {
				a.autosaveAPIKey(provider)
				a.invalidateProviderModels(provider.ID)
			})
		})
		if errText := a.chatModelErr[provider.ID]; errText != "" {
			errorCallout("获取模型失败", errText, "重试", func() {
				a.FetchProviderModels(provider)
			})
		}
		if isNarrow() {
			a.providerActions(provider)
		}
	})
}

// providerGeneration holds what the service answers with: temperature, the output ceiling,
// streaming, and whether it takes part at all. The reasoning level lives beside the
// composer, where the author sets it for the next reply.
func (a *App) providerGeneration(provider *models.ProviderSetting) {
	moduleCard(moduleHead{Title: "生成参数"}, func() {
		tempSig := ui.NewSignal(provider.Temperature)
		maxTokensSig := ui.NewSignal(float64(provider.MaxTokens))
		ui.Row().Style(style.Width(style.Fill), style.Gap(PanelGutter)).Children(func() {
			settingSliderDynamic("温度", func() string {
				return fmt.Sprintf("%.2f", tempSig.Get())
			}, func() {
				notchSliderSignal(tempSig, 0, 2, 0.1, func() {
					value := tempSig.Peek()
					if value != provider.Temperature {
						provider.Temperature = value
						a.scheduleSettingsSave()
					}
				})
			}).Style(style.Grow(1))
			settingSliderDynamic("最大输出", func() string {
				return fmt.Sprintf("%d", int(maxTokensSig.Get()+0.5))
			}, func() {
				notchSliderSignal(maxTokensSig, 1024, 131072, 4096, func() {
					value := int(maxTokensSig.Peek() + 0.5)
					if value != provider.MaxTokens {
						provider.MaxTokens = value
						a.scheduleSettingsSave()
					}
				})
			}).Style(style.Grow(1))
		})
		settingSwitch(&provider.Enabled, "启用此AI服务商", func() {
			a.scheduleSettingsSave()
			a.bumpProviderRev()
		})
	})
}

func (a *App) providerProtocolPickers(provider *models.ProviderSetting) {
	prevProto := provider.EffectiveWireProtocol()
	selectedProto := prevProto

	if provider.Kind == models.ProviderDeepSeek {
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space1)).Children(func() {
			settingLabel("接口协议")
			selectField(&selectedProto, models.AllOpenAIWireProtocols(), func(p models.OpenAIWireProtocol) string {
				return p.Title()
			}, 0, ControlHeightComfort, func() {
				if selectedProto == prevProto {
					return
				}
				proto := selectedProto
				a.swapProtocolBaseURL(provider, prevProto, proto)
				provider.WireProtocol = new(proto)
				a.invalidateProviderModels(provider.ID)
				a.scheduleSettingsSave()
				a.bumpProviderRev()
			})
		})
		return
	}

	prevPreset := models.PresetCustom
	if resolved := provider.ResolvedPreset(); resolved != nil && resolved.SupportsWireProtocol(prevProto) {
		prevPreset = *resolved
	}
	selectedPreset := prevPreset
	presets := models.OpenAICompatiblePresetsFor(selectedProto)

	applyProto := func() {
		if selectedProto == prevProto {
			return
		}
		proto := selectedProto
		if !selectedPreset.SupportsWireProtocol(proto) {
			provider.Preset = new(models.PresetCustom)
			if strings.EqualFold(strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/"), strings.TrimRight(selectedPreset.BaseURLFor(prevProto), "/")) {
				provider.BaseURL = ""
			}
			selectedPreset = models.PresetCustom
		} else {
			a.swapProtocolBaseURL(provider, prevProto, proto)
		}
		provider.WireProtocol = new(proto)
		a.apiKeyDraft = a.providerAPIKey(provider)
		a.invalidateProviderModels(provider.ID)
		a.scheduleSettingsSave()
		a.bumpProviderRev()
	}
	applyPreset := func() {
		if selectedPreset == prevPreset {
			return
		}
		preset := selectedPreset
		provider.Preset = new(preset)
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
		a.invalidateProviderModels(provider.ID)
		a.scheduleSettingsSave()
		a.bumpProviderRev()
	}
	renderPickers := func() {
		ui.Column().Style(style.Grow(1), style.Gap(Space1)).Children(func() {
			settingLabel("接口协议")
			selectField(&selectedProto, models.AllOpenAIWireProtocols(), func(p models.OpenAIWireProtocol) string {
				return p.Title()
			}, 0, ControlHeightComfort, applyProto)
		})
		ui.Column().Style(style.Grow(1), style.Gap(Space1)).Children(func() {
			settingLabel("服务端点")
			selectField(&selectedPreset, presets, func(p models.OpenAICompatiblePreset) string {
				return p.Title()
			}, 0, ControlHeightComfort, applyPreset)
		})
	}
	if isNarrow() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space3)).Children(renderPickers)
	} else {
		ui.Row().Style(style.Width(style.Fill), style.Gap(PanelGutter)).Children(renderPickers)
	}
}

func (a *App) providerActions(provider *models.ProviderSetting) {
	ui.Row().Style(style.Gap(Space4), style.Wrap(true), style.Align(style.Center)).Children(func() {
		textAction("测试连接").OnClick(func() {
			a.TestProvider(provider)
		})
		fetchLabel := "获取模型"
		if a.chatModelBusy[provider.ID] {
			fetchLabel = "正在获取…"
		}
		textAction(fetchLabel).Disabled(a.chatModelBusy[provider.ID]).OnClick(func() {
			a.FetchProviderModels(provider)
		})
		if a.settings.ActiveProviderID == provider.ID {
			statusPill("当前")
		} else {
			textAction("设为当前").OnClick(func() {
				a.settings.ActiveProviderID = provider.ID
				a.settingsStatus = "当前AI服务商已切换"
				a.scheduleSettingsSave()
				a.bumpProviderRev()
			})
		}
		if a.settings.TranslationProviderID == provider.ID {
			statusPill("翻译")
		} else {
			textAction("设为翻译").OnClick(func() {
				a.settings.TranslationProviderID = provider.ID
				a.settingsStatus = "翻译服务商已切换"
				a.scheduleSettingsSave()
				a.bumpProviderRev()
			})
		}
		if !a.isLockedProvider(provider.ID) {
			dangerAction("删除").OnClick(func() {
				a.deleteProvider(provider.ID)
			})
		}
	})
}
