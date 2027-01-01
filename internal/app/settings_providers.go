package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/settingsview"
	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// providersController owns the settings provider selection, credential drafts,
// model picker data and background model/reasoning fetch status.
type providersController struct {
	app *providersPort
	// providerRev wakes only the settings provider section and its rail
	// summary, so provider state changes never rebuild the rest of the page.
	providerRev       *ui.Signal[uint64]
	settingsProvider  int
	apiKeyDraft       string
	apiKeyTimer       *time.Timer
	settingsStatus    string
	secrets           secretStore
	apiKeys           map[string]string
	chatModelOptions  map[string][]string
	chatModelBusy     map[string]bool
	chatModelErr      map[string]string
	chatModelMatchKey chatModelMatchKey
	chatModelMatched  []string
	chatModelMatchSet bool
	reasoningCaps     map[string]map[string]models.ReasoningCapability
	reasoningBusy     map[string]bool
}

type providersPort struct {
	*appRuntime
	commonUIActions
	writer     providerWriter
	pcCoreCtrl *pcCoreController
}

type providerWriter interface {
	ensureReasoningCaps(*models.ProviderSetting)
	bumpComposerPill()
}

func newProvidersController(a *providersPort, secrets secretStore) *providersController {
	if secrets == nil {
		secrets = keyringSecretStore{}
	}
	return &providersController{
		app:         a,
		providerRev: ui.NewSignal[uint64](0),
		secrets:     secrets,
		apiKeys:     map[string]string{},
	}
}

// providerStrip is the horizontal list of configured providers with an add menu.
func (c *providersController) providerStrip() {
	a := c.app
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
		ui.Dynamic(func() {
			count := a.providers.Select(func(list *[]models.ProviderSetting) int { return len(*list) }).Get()
			ruledSectionHead("AI 服务商", fmt.Sprintf("%d 个", count), func() {
				add := kit.TextAction("添加服务商")
				add.Menu(func(m *ui.Menu) {
					for _, kind := range kindChoices() {
						m.Item(kind).OnClick(func() {
							c.addProviderKind(kind)
						})
					}
				})
			})
		})
		ui.Row().Style(
			style.Width(style.Fill),
			style.Gap(Space5),
			style.Wrap(true),
			style.Align(style.Center),
			style.Padding(Space1, 0),
		).Children(func() {
			ui.ForStore(a.providers, func(item models.ProviderSetting) string { return item.ID }, func(item *ui.Store[models.ProviderSetting]) {
				id := item.Select(func(p *models.ProviderSetting) string { return p.ID })
				title := item.Select(func(p *models.ProviderSetting) string { return p.DisplayTitle() })
				ui.Dynamic(func() {
					c.providerRev.Get()
					pid := id.Peek()
					idx := slices.IndexFunc(a.settings.Providers, func(p models.ProviderSetting) bool { return p.ID == pid })
					tab := underlineTab(title.Get(), idx == c.settingsProvider, TypeUISize, ControlHeightSmall, Space1)
					tab.OnClick(func() {
						if i := slices.IndexFunc(a.settings.Providers, func(p models.ProviderSetting) bool { return p.ID == pid }); i >= 0 {
							c.selectProvider(i)
						}
					})
				})
			})
		})
	})
}

func (c *providersController) taskModelsCard() {
	a := c.app
	ids := make([]string, 0, 1+len(a.settings.Providers))
	ids = append(ids, "")
	for _, item := range a.settings.Providers {
		ids = append(ids, item.ID)
	}
	roleDescriptors := models.AllModelRoles()
	rows := make([]settingsview.ModelRoleRowProps, 0, len(roleDescriptors))
	for _, desc := range roleDescriptors {
		field := roleModelField(&a.settings, desc.Role)
		if field == nil {
			continue
		}
		cleared := a.settings
		if clearedField := roleModelField(&cleared, desc.Role); clearedField != nil {
			*clearedField = ""
		}
		rows = append(rows, settingsview.ModelRoleRowProps{
			Role:            desc.Role,
			Title:           desc.Title,
			UsageSummary:    desc.UsageSummary,
			FallbackSummary: desc.FallbackSummary,
			Value:           field,
			Resolved:        cleared.ResolveModel(desc.Role),
			Actions:         c,
		})
	}
	transID := a.settings.TranslationProviderID
	settingsview.RenderModelRolesCard(settingsview.ModelRolesCardProps{
		MissingPrimaryWarning: a.settings.ResolveModel(models.ModelRolePrimary) == "",
		TranslationProviderID: &transID,
		ProviderIDs:           ids,
		ModelOptions:          c.availableModelOptions(),
		Actions:               c,
		Roles:                 rows,
	})
}

func (c *providersController) ProviderLabel(id string) string {
	if id == "" {
		return "跟随当前"
	}
	a := c.app
	index := slices.IndexFunc(a.settings.Providers, func(item models.ProviderSetting) bool {
		return item.ID == id
	})
	if index < 0 {
		return "跟随当前"
	}
	item := &a.settings.Providers[index]
	if model := item.ResolvedModel(); model != "" {
		return item.DisplayTitle() + "（" + model + "）"
	}
	return item.DisplayTitle()
}

func (c *providersController) TranslationProviderChanged(id string) {
	a := c.app
	if id == a.settings.TranslationProviderID {
		return
	}
	a.settings.TranslationProviderID = id
	a.scheduleSettingsSave()
	c.bumpProviderRev()
}

func (c *providersController) RoleChanged(_ models.ModelRole) {
	c.app.scheduleSettingsSave()
	c.bumpProviderRev()
}

func (c *providersController) availableModelOptions() []string {
	seen := map[string]struct{}{"": {}}
	options := []string{""}
	add := func(raw string) {
		name := strings.TrimSpace(raw)
		if name == "" {
			return
		}
		if _, ok := seen[name]; ok {
			return
		}
		seen[name] = struct{}{}
		options = append(options, name)
	}
	var catalog models.ModelCatalog
	for _, item := range c.app.settings.Providers {
		for _, fetched := range c.chatModelOptions[item.ID] {
			add(fetched)
		}
		add(item.Model)
		add(item.Kind.DefaultModel())
		add(catalog.LatestFor(item.Kind))
	}
	for _, localModel := range c.app.pcCoreCtrl.remoteModels {
		add(localModel)
	}
	return options
}

func roleModelField(settings *models.AppSettings, role models.ModelRole) *string {
	switch role {
	case models.ModelRolePrimary:
		return &settings.PrimaryModel
	case models.ModelRoleStructureEdit:
		return &settings.StructureEditModel
	case models.ModelRoleStyleEdit:
		return &settings.StyleEditModel
	case models.ModelRoleWorld:
		return &settings.WorldModel
	case models.ModelRoleSummary:
		return &settings.SummaryModel
	case models.ModelRoleRoleplay:
		return &settings.RoleplayModel
	case models.ModelRoleTranslation:
		return &settings.TranslationModel
	default:
		return nil
	}
}

func (c *providersController) providerEditor() {
	ctx := ui.Current()
	provider := c.selectedProvider()
	if provider == nil {
		ui.Text("尚未选择 AI 服务商").Style(
			style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
		)
		return
	}
	ui.Column().Key("provider:"+provider.ID).Style(style.Gap(Space5), motionTabSwap).Children(func() {
		c.providerConnection(provider)
		c.providerGeneration(provider)
	})
}

var (
	inputBudgetStops  = []int{8192, 32768, 65536, 131072, 262144, 524288}
	outputBudgetStops = []int{4096, 8192, 16384, 32768, 65536}
)

// providerBudgets configures the global context budget across all providers
// using discrete power-of-two stops (input 8K/32K/64K/128K/256K/512K, output
// 4K/8K/16K/32K/64K) so every tick on the rail matches a snap stop.
func (c *providersController) providerBudgets() {
	a := c.app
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
		index := max(0, min(int(sig.Get()+0.5), len(stops)-1))
		return stops[index]
	}
	moduleCard(moduleHead{Title: "长上下文预算"}, func() {
		settingsview.TwoColumns(func() {
			settingsview.SliderDynamic("输入预算", func() string {
				return budgetReadout(selectedStop(inputBudgetStops, inputIdxSig))
			}, func() {
				settingsview.NotchSliderSignal(inputIdxSig, 0, float64(len(inputBudgetStops)-1), 1, func() {
					chosen := inputBudgetStops[max(0, min(int(inputIdxSig.Peek()+0.5), len(inputBudgetStops)-1))]
					if chosen != a.settings.InputBudgetTokens {
						a.settings.InputBudgetTokens = chosen
						a.scheduleSettingsSave()
					}
				})
			})
			settingsview.SliderDynamic("单轮输出上限", func() string {
				return budgetReadout(selectedStop(outputBudgetStops, outputIdxSig))
			}, func() {
				settingsview.NotchSliderSignal(outputIdxSig, 0, float64(len(outputBudgetStops)-1), 1, func() {
					chosen := outputBudgetStops[max(0, min(int(outputIdxSig.Peek()+0.5), len(outputBudgetStops)-1))]
					if chosen != a.settings.ReservedOutputTokens {
						a.settings.ReservedOutputTokens = chosen
						a.scheduleSettingsSave()
					}
				})
			})
		})
		settingsview.ValueRowDynamic("提示词预算", func() string {
			input := selectedStop(inputBudgetStops, inputIdxSig)
			output := selectedStop(outputBudgetStops, outputIdxSig)
			return budgetReadout(max(input-output, 0))
		})
	})
}

// providerConnection holds what it takes to reach the service, and the checks that belong to
// it: a test call, whether it is the active provider, which one translates.
func (c *providersController) providerConnection(provider *models.ProviderSetting) {
	moduleCard(moduleHead{Title: provider.DisplayTitle(), Actions: func() {
		if !isNarrow() {
			c.providerActions(provider)
		}
	}}, func() {
		if providerSupportsProtocolPickers(provider) {
			c.providerProtocolPickers(provider)
		}
		c.providerConnectionInputs(provider)
		c.providerCredentialsSection(provider)
		c.providerAPIKeySection(provider)
		c.providerModelFetchError(provider)
		if isNarrow() {
			c.providerActions(provider)
		}
	})
}

func providerSupportsProtocolPickers(provider *models.ProviderSetting) bool {
	return provider.Kind == models.ProviderOpenAICompatible || provider.Kind == models.ProviderDeepSeek
}

func (c *providersController) providerConnectionInputs(provider *models.ProviderSetting) {
	basePlaceholder := provider.Kind.DefaultBaseURL()
	if basePlaceholder == "" {
		basePlaceholder = "https://host/v1"
	}
	modelPlaceholder := provider.Kind.DefaultModel()
	if modelPlaceholder == "" {
		modelPlaceholder = "模型名"
	}
	if isNarrow() {
		c.providerURLColumn(provider, basePlaceholder)
		c.providerModelColumn(provider, modelPlaceholder)
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(PanelGutter)).Children(func() {
		c.providerURLColumn(provider, basePlaceholder)
		c.providerModelColumn(provider, modelPlaceholder)
	})
}

func (c *providersController) providerURLColumn(
	provider *models.ProviderSetting,
	placeholder string,
) {
	ui.Column().Style(style.Grow(1), style.Gap(Space1)).Children(func() {
		settingsview.Label("服务地址")
		settingsview.TextInput(&provider.BaseURL, "服务地址", placeholder, false, func() {
			c.invalidateProviderModels(provider.ID)
			c.app.scheduleSettingsSave()
		})
	})
}

func (c *providersController) providerModelColumn(
	provider *models.ProviderSetting,
	placeholder string,
) {
	modelList := c.chatModelOptions[provider.ID]
	ui.Column().Style(style.Grow(1), style.Gap(Space1)).Children(func() {
		settingsview.Label("模型")
		if len(modelList) > 0 {
			comboField(&provider.Model, placeholder, modelList, ControlHeightComfort, func() {
				c.app.scheduleSettingsSave()
			})
			return
		}
		settingsview.TextInput(&provider.Model, "模型", placeholder, false, func() {
			c.app.scheduleSettingsSave()
		})
	})
}

func (c *providersController) providerCredentialsSection(provider *models.ProviderSetting) {
	ctx := ui.Current()
	own := c.credentialsFor(provider.ID)
	ui.Column().Style(style.Gap(Space1)).Children(func() {
		settingsview.Label("API 凭据")
		ui.Text("可保存多套 API Key，按需切换。").Style(
			style.FontSize(TypeCaptionSize),
			style.FontWeight(400),
			style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
		)
		ids, labels := credentialProfileOptions(own)
		if len(ids) == 0 {
			return
		}
		selected := new(provider.CredentialID)
		if *selected == "" {
			*selected = ids[0]
		}
		credential := c.credentialByID(*selected)
		c.providerCredentialSelectRow(provider, ids, labels, selected, credential)
		c.providerCredentialPoolRow(provider, own, credential, ctx)
	})
}

func credentialProfileOptions(profiles []*models.APICredentialProfile) ([]string, map[string]string) {
	ids := make([]string, 0, len(profiles))
	labels := make(map[string]string, len(profiles))
	for _, profile := range profiles {
		ids = append(ids, profile.ID)
		labels[profile.ID] = profile.Name
	}
	return ids, labels
}

func (c *providersController) providerCredentialSelectRow(
	provider *models.ProviderSetting,
	ids []string,
	labels map[string]string,
	selected *string,
	credential *models.APICredentialProfile,
) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
		kit.SelectField(selected, ids, func(id string) string { return labels[id] }, 220, ControlHeightComfort, func() {
			if *selected == provider.CredentialID {
				return
			}
			provider.CredentialID = *selected
			c.ensureAPIKeyDraft()
			c.invalidateProviderModels(provider.ID)
			c.app.scheduleSettingsSave()
			c.bumpProviderRev()
		})
		if credential == nil {
			return
		}
		kit.TextInput(&credential.Name).Placeholder("给这把 Key 起名，如主力、备用").Style(
			style.Width(style.Fill),
			style.Grow(1),
		).OnChange(func() {
			c.app.scheduleSettingsSave()
		})
	})
}

func (c *providersController) providerCredentialPoolRow(
	provider *models.ProviderSetting,
	own []*models.APICredentialProfile,
	credential *models.APICredentialProfile,
	ctx *ui.Context,
) {
	ui.Row().Style(style.Gap(Space4), style.Align(style.Center), style.Wrap(true)).Children(func() {
		if credential != nil {
			kit.Checkbox(&credential.EnabledInPool, "加入凭据池").OnChange(func() {
				c.syncCredentialPool(provider.ID)
				c.app.scheduleSettingsSave()
				c.bumpProviderRev()
			})
		}
		if len(own) > 1 {
			ui.Text(fmt.Sprintf("凭据池 %d/%d", credentialPoolCount(own), len(own))).Style(
				style.FontSize(TypeCaptionSize),
				style.FontFeatures("tnum"),
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.InkMuted })),
			)
		}
		kit.TextAction("新建凭据").OnClick(func() {
			c.newCredential(provider)
		})
		if len(own) > 1 {
			kit.TextAction("删除凭据").OnClick(func() {
				c.deleteCredential(provider)
			})
		}
	})
}

func (c *providersController) providerAPIKeySection(provider *models.ProviderSetting) {
	ui.Column().Style(style.Gap(Space1)).Children(func() {
		settingsview.Label("API Key")
		settingsview.TextInput(&c.apiKeyDraft, "API Key", "sk-…", true, func() {
			c.autosaveAPIKey(provider)
			c.syncCredentialPool(provider.ID)
			c.invalidateProviderModels(provider.ID)
		})
	})
}

func (c *providersController) providerModelFetchError(provider *models.ProviderSetting) {
	errText := c.chatModelErr[provider.ID]
	if errText == "" {
		return
	}
	kit.ErrorCallout("获取模型失败", errText, "重试", func() {
		c.FetchProviderModels(provider)
	})
}

// providerGeneration holds what the service answers with: temperature, the output ceiling,
// streaming, and whether it takes part at all. The reasoning level lives beside the
// composer, where the author sets it for the next reply.
func (c *providersController) providerGeneration(provider *models.ProviderSetting) {
	a := c.app
	moduleCard(moduleHead{Title: "生成参数"}, func() {
		tempSig := ui.NewSignal(provider.Temperature)
		maxTokensSig := ui.NewSignal(float64(provider.MaxTokens))
		settingsview.TwoColumns(func() {
			settingsview.SliderDynamic("温度", func() string {
				return fmt.Sprintf("%.2f", tempSig.Get())
			}, func() {
				settingsview.NotchSliderSignal(tempSig, 0, 2, 0.1, func() {
					value := tempSig.Peek()
					if value != provider.Temperature {
						provider.Temperature = value
						a.scheduleSettingsSave()
					}
				})
			})
			settingsview.SliderDynamic("最大输出", func() string {
				return fmt.Sprintf("%d", int(maxTokensSig.Get()+0.5))
			}, func() {
				settingsview.NotchSliderSignal(maxTokensSig, 1024, 131072, 4096, func() {
					value := int(maxTokensSig.Peek() + 0.5)
					if value != provider.MaxTokens {
						provider.MaxTokens = value
						a.scheduleSettingsSave()
					}
				})
			})
		})
		settingsview.Switch(&provider.Enabled, "启用此AI服务商", func() {
			a.scheduleSettingsSave()
			c.bumpProviderRev()
		})
	})
}

func (c *providersController) providerProtocolPickers(provider *models.ProviderSetting) {
	picker := protocolPickerState{
		app:       c.app,
		ctrl:      c,
		provider:  provider,
		prevProto: provider.EffectiveWireProtocol(),
	}
	picker.proto = picker.prevProto
	if provider.Kind == models.ProviderDeepSeek {
		picker.deepSeekColumn()
		return
	}
	picker.prevPreset = models.PresetCustom
	if resolved := provider.ResolvedPreset(); resolved != nil && resolved.SupportsWireProtocol(picker.prevProto) {
		picker.prevPreset = *resolved
	}
	picker.preset = picker.prevPreset
	picker.presets = models.OpenAICompatiblePresetsFor(picker.proto)
	picker.columns()
}

type protocolPickerState struct {
	app        *providersPort
	ctrl       *providersController
	provider   *models.ProviderSetting
	prevProto  models.OpenAIWireProtocol
	proto      models.OpenAIWireProtocol
	prevPreset models.OpenAICompatiblePreset
	preset     models.OpenAICompatiblePreset
	presets    []models.OpenAICompatiblePreset
}

func (p *protocolPickerState) deepSeekColumn() {
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space1)).Children(func() {
		settingsview.Label("接口协议")
		kit.SelectField(&p.proto, models.AllOpenAIWireProtocols(), func(protocol models.OpenAIWireProtocol) string {
			return protocol.Title()
		}, 0, ControlHeightComfort, p.applyDeepSeekProtocol)
	})
}

func (p *protocolPickerState) applyDeepSeekProtocol() {
	if p.proto == p.prevProto {
		return
	}
	proto := p.proto
	p.ctrl.swapProtocolBaseURL(p.provider, p.prevProto, proto)
	p.provider.WireProtocol = new(proto)
	p.ctrl.invalidateProviderModels(p.provider.ID)
	p.app.scheduleSettingsSave()
	p.ctrl.bumpProviderRev()
}

func (p *protocolPickerState) columns() {
	if isNarrow() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space3)).Children(p.pickers)
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(PanelGutter)).Children(p.pickers)
}

func (p *protocolPickerState) pickers() {
	p.protocolColumn()
	p.presetColumn()
}

func (p *protocolPickerState) protocolColumn() {
	ui.Column().Style(style.Grow(1), style.Gap(Space1)).Children(func() {
		settingsview.Label("接口协议")
		kit.SelectField(&p.proto, models.AllOpenAIWireProtocols(), func(protocol models.OpenAIWireProtocol) string {
			return protocol.Title()
		}, 0, ControlHeightComfort, p.applyProtocol)
	})
}

func (p *protocolPickerState) presetColumn() {
	ui.Column().Style(style.Grow(1), style.Gap(Space1)).Children(func() {
		settingsview.Label("服务端点")
		kit.SelectField(&p.preset, p.presets, func(preset models.OpenAICompatiblePreset) string {
			return preset.Title()
		}, 0, ControlHeightComfort, p.applyPreset)
	})
}

func (p *protocolPickerState) applyProtocol() {
	if p.proto == p.prevProto {
		return
	}
	proto := p.proto
	if !p.preset.SupportsWireProtocol(proto) {
		p.provider.Preset = new(models.PresetCustom)
		currentURL := strings.TrimRight(strings.TrimSpace(p.provider.BaseURL), "/")
		presetURL := strings.TrimRight(p.preset.BaseURLFor(p.prevProto), "/")
		if strings.EqualFold(currentURL, presetURL) {
			p.provider.BaseURL = ""
		}
		p.preset = models.PresetCustom
	} else {
		p.ctrl.swapProtocolBaseURL(p.provider, p.prevProto, proto)
	}
	p.provider.WireProtocol = new(proto)
	p.ctrl.apiKeyDraft = p.ctrl.providerAPIKey(p.provider)
	p.ctrl.invalidateProviderModels(p.provider.ID)
	p.app.scheduleSettingsSave()
	p.ctrl.bumpProviderRev()
}

func (p *protocolPickerState) applyPreset() {
	if p.preset == p.prevPreset {
		return
	}
	preset := p.preset
	p.provider.Preset = new(preset)
	if preset == models.PresetCustom {
		if p.prevPreset != models.PresetCustom {
			p.provider.BaseURL = ""
			p.provider.Model = ""
		}
	} else {
		p.provider.BaseURL = preset.BaseURLFor(p.provider.EffectiveWireProtocol())
		if preset == models.PresetOpenCodeGo {
			p.provider.Model = models.ProviderOpenCodeGo.DefaultModel()
		}
	}
	p.ctrl.apiKeyDraft = p.ctrl.providerAPIKey(p.provider)
	p.ctrl.invalidateProviderModels(p.provider.ID)
	p.app.scheduleSettingsSave()
	p.ctrl.bumpProviderRev()
}

func (c *providersController) providerActions(provider *models.ProviderSetting) {
	a := c.app
	ui.Row().Style(style.Gap(Space4), style.Wrap(true), style.Align(style.Center)).Children(func() {
		kit.TextAction("测试连接").OnClick(func() {
			c.TestProvider(provider)
		})
		fetchLabel := "获取模型"
		if c.chatModelBusy[provider.ID] {
			fetchLabel = "正在获取…"
		}
		kit.TextAction(fetchLabel).Disabled(c.chatModelBusy[provider.ID]).OnClick(func() {
			c.FetchProviderModels(provider)
		})
		if a.settings.ActiveProviderID == provider.ID {
			statusPill("当前")
		} else {
			kit.TextAction("设为当前").OnClick(func() {
				a.settings.ActiveProviderID = provider.ID
				c.settingsStatus = "当前AI服务商已切换"
				a.scheduleSettingsSave()
				c.bumpProviderRev()
			})
		}
		if a.settings.TranslationProviderID == provider.ID {
			statusPill("翻译")
		} else {
			kit.TextAction("设为翻译").OnClick(func() {
				a.settings.TranslationProviderID = provider.ID
				c.settingsStatus = "翻译服务商已切换"
				a.scheduleSettingsSave()
				c.bumpProviderRev()
			})
		}
		if !c.isLockedProvider(provider.ID) {
			kit.DangerAction("删除").OnClick(func() {
				c.deleteProvider(provider.ID)
			})
		}
	})
}
