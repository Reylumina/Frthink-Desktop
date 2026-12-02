package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// The composer is the work entry: the model, its controls, the run status and
// the send button live inside its well. Deterministic choices stay visible; the
// model panel holds the settings a desktop author tunes once.

// composerToolsControl is the one generation capability that is not the model:
// 剧情走向. It sits at the start of the composer footer, where the iOS composer
// keeps its continuation wand.
func (a *App) composerToolsControl(c *ui.Context, s *Session) {
	t := c.Theme()
	button := clickableBase(c).Label("剧情走向").Size(ControlHeightSmall, ControlHeightSmall).
		Center().Radius(RadiusTight).Background(ui.Transparent).Transition(motionHover)
	if a.storyChoicesOpen {
		button.Background(t.SurfaceHover)
	} else if button.Hovered() {
		button.Background(t.SurfaceHover)
	}
	button.Children(func() {
		color := t.TextMuted
		if a.storyChoicesOpen {
			color = t.Accent
		}
		ui.Icon(c, iconSpark).Size(16, 16).TextColor(color)
	})
	if button.Clicked() {
		a.toggleStoryChoices(s)
	}
}

// composerModelPill is the single control for the model and its thinking
// level. It shows only the model name: the provider and the level live in the
// panel, so the composer footer keeps one short line instead of a capsule of
// labels. A spark marks that thinking is on, without spelling out the level.
func (a *App) composerModelPill(c *ui.Context) {
	provider := a.settings.ActiveProvider()
	p := deskPalette(c.Theme())
	label := "选择模型"
	thinking := false
	if provider != nil {
		label = provider.ResolvedModel()
		thinking = provider.EffectiveThinkingLevel() != models.ThinkingOff
	}
	button := clickableBase(c).Label("模型与思考").Height(ControlHeightSmall).Padding(0, Space2).
		Gap(Space1).AlignItems(ui.Center).Radius(RadiusTight).
		Background(ui.Transparent).Border(0, ui.Transparent).
		Transition(motionHover).Tooltip("模型与思考")
	if button.Hovered() {
		button.Background(p.Field)
	}
	button.Children(func() {
		if thinking {
			ui.Icon(c, iconModel).Size(12, 12).TextColor(p.InkMuted)
		}
		ui.Text(c, label).FontSize(TypeSmallSize).LineHeight(TypeCompactLine).
			TextColor(p.InkMuted).MaxLines(1).MaxWidth(200).
			Padding(0, 0, 2*TextOpticalRise, 0)
	})
	if button.Clicked() {
		a.modelMenuOpen = !a.modelMenuOpen
		if a.modelMenuOpen {
			a.modelSearch = ""
			a.modelDraft = providerModel(provider)
			a.ensureChatModels()
		}
	}
	ui.PopoverBase(c, button, &a.modelMenuOpen, func(panel ui.Element) {
		a.composerModelPanel(c, provider, panel)
	})
}

func providerModel(provider *models.ProviderSetting) string {
	if provider == nil {
		return ""
	}
	return provider.ResolvedModel()
}

// configuredProviders is the model panel's source: a provider the author
// enabled and gave a key. A vendor with no key is not a choice, so it stays out
// of the list until it is usable.
func (a *App) configuredProviders() []*models.ProviderSetting {
	out := make([]*models.ProviderSetting, 0, len(a.settings.Providers))
	for i := range a.settings.Providers {
		provider := &a.settings.Providers[i]
		if !provider.Enabled {
			continue
		}
		if strings.TrimSpace(a.providerAPIKey(provider)) == "" {
			continue
		}
		out = append(out, provider)
	}
	return out
}

// ensureChatModels asks each configured provider for its model list once. The
// panel opens instantly with what is known and fills in as answers arrive.
func (a *App) ensureChatModels() {
	for _, provider := range a.configuredProviders() {
		a.ensureChatModelsFor(provider)
	}
}

func (a *App) ensureChatModelsFor(provider *models.ProviderSetting) {
	if provider == nil {
		return
	}
	if a.chatModelOptions == nil {
		a.chatModelOptions = map[string][]string{}
	}
	if a.chatModelBusy == nil {
		a.chatModelBusy = map[string]bool{}
	}
	if a.chatModelErr == nil {
		a.chatModelErr = map[string]string{}
	}
	if _, ok := a.chatModelOptions[provider.ID]; ok {
		return
	}
	if a.chatModelBusy[provider.ID] {
		return
	}
	if _, failed := a.chatModelErr[provider.ID]; failed {
		return
	}
	a.chatModelBusy[provider.ID] = true
	client := a.newProviderClient(provider, a.providerAPIKey(provider))
	go func(id string) {
		names, err := client.ListModels(context.Background())
		a.Update(func() {
			a.chatModelBusy[id] = false
			if err != nil {
				a.chatModelErr[id] = err.Error()
			} else {
				a.chatModelOptions[id] = names
			}
			a.Invalidate()
		})
	}(provider.ID)
}

func (a *App) composerModelPanel(c *ui.Context, provider *models.ProviderSetting, panel ui.Element) {
	p := deskPalette(c.Theme())
	panel = stylePopover(c, panel, 252, Space3)
	panel.Children(func() {
		ui.Column(c).FillWidth().Gap(Space2).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "模型").FontSize(TypeSmallSize).FontWeight(600).Grow(1)
				if iconButton(c, iconX, "收起").Clicked() {
					a.modelMenuOpen = false
				}
			})
			a.configuredModelList(c, p)
			divider(c)
			if provider != nil {
				a.thinkingSegments(c, provider, p)
				a.temperatureRow(c, provider, p)
				a.outputRow(c, provider, p)
			}
			a.customModelRow(c, provider)
		})
	})
}

// configuredModelList is one vertical list, grouped by provider: the vendor
// name is a quiet label above its models, and the current model carries the
// selected state. There are no provider chips and no second switcher.
func (a *App) configuredModelList(c *ui.Context, p palette) {
	providers := a.configuredProviders()
	if len(providers) == 0 {
		ui.Column(c).FillWidth().Padding(Space2, 0).Gap(Space1).Children(func() {
			ui.Text(c, "还没有可用的服务商").FontSize(TypeSmallSize).FontWeight(600).TextColor(p.Ink)
			ui.Text(c, "先在设置里填入 API Key 并启用服务商。").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
			if secondaryButton(c, "打开设置").Clicked() {
				a.modelMenuOpen = false
				a.ShowSettings()
			}
		})
		return
	}
	ui.SearchField(c, &a.modelSearch).Placeholder("搜索模型").FillWidth().Height(32).FontSize(TypeSmallSize)
	query := strings.ToLower(strings.TrimSpace(a.modelSearch))
	total := 0
	ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).FillWidth().MaxHeight(276).Children(func() {
		ui.Column(c).FillWidth().Gap(Space2).Children(func() {
			for _, provider := range providers {
				total += a.modelGroup(c, provider, query, p)
			}
		})
	})
	if total == 0 {
		ui.Text(c, "没有匹配的模型").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
	}
}

func (a *App) modelGroup(c *ui.Context, provider *models.ProviderSetting, query string, p palette) int {
	current := provider.ResolvedModel()
	names := []string{current}
	seen := map[string]bool{current: true}
	for _, name := range a.chatModelOptions[provider.ID] {
		if strings.TrimSpace(name) == "" || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	matched := make([]string, 0, len(names))
	for _, name := range names {
		if query == "" || strings.Contains(strings.ToLower(name), query) {
			matched = append(matched, name)
		}
	}
	if len(matched) == 0 {
		return 0
	}
	ui.Column(c).FillWidth().Gap(1).Children(func() {
		ui.Text(c, provider.DisplayTitle()).FontSize(TypeMicroSize).TextColor(p.InkMuted).
			Padding(Space1, Space2)
		for _, name := range matched {
			a.modelRow(c, provider, name, p)
		}
		if a.chatModelBusy[provider.ID] {
			ui.Text(c, "正在获取模型列表…").FontSize(TypeCaptionSize).TextColor(p.InkTertiary).
				Padding(Space1, Space2)
		} else if errText := a.chatModelErr[provider.ID]; errText != "" {
			ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Padding(Space1, Space2).Children(func() {
				ui.Text(c, "模型列表获取失败").FontSize(TypeCaptionSize).TextColor(p.Danger).Grow(1)
				if textAction(c, "重试").Clicked() {
					delete(a.chatModelErr, provider.ID)
					a.ensureChatModelsFor(provider)
				}
			})
		}
	})
	return len(matched)
}

func (a *App) modelRow(c *ui.Context, provider *models.ProviderSetting, name string, p palette) {
	active := provider.ID == a.settings.ActiveProviderID && name == provider.ResolvedModel()
	row := clickableBase(c).Label(name).FillWidth().Height(28).Padding(0, Space2).
		Radius(RadiusTight).Transition(motionHover)
	if row.Hovered() {
		row.Background(p.Hover)
	}
	row.Children(func() {
		ui.Text(c, name).FontSize(TypeSmallSize).TextColor(p.Ink).MaxLines(1).Grow(1)
		if active {
			ui.Text(c, "当前").FontSize(TypeMicroSize).TextColor(p.InkMuted)
		}
	})
	if row.Clicked() {
		a.settings.ActiveProviderID = provider.ID
		provider.Model = name
		a.modelDraft = name
		a.modelMenuOpen = false
		a.scheduleSettingsSave()
		a.Invalidate()
	}
}

// thinkingSegments is the reasoning level as four segments: one control, no
// slider and no second label repeating the level beside it.
func (a *App) thinkingSegments(c *ui.Context, provider *models.ProviderSetting, p palette) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
		ui.Text(c, "思考").FontSize(TypeMicroSize).TextColor(p.InkMuted).Width(28)
		track := ui.Row(c).Grow(1).Height(26).Padding(2, 2).Gap(1).
			Background(p.Field).Radius(RadiusControl).AlignItems(ui.Center)
		track.Children(func() {
			for i, label := range thinkingLabels {
				active := thinkingLevels[i] == provider.EffectiveThinkingLevel()
				segment := clickableBase(c).Label(label).Grow(1).Height(22).Center().
					Radius(RadiusTight).Transition(motionHover)
				if active {
					segment.Background(p.Sheet)
				} else if segment.Hovered() {
					segment.Background(p.Hover)
				}
				segment.Children(func() {
					color, weight := p.InkMuted, 400
					if active {
						color, weight = p.Ink, 600
					}
					ui.Text(c, label).FontSize(TypeMicroSize).FontWeight(weight).TextColor(color)
				})
				if segment.Clicked() {
					chosen := thinkingLevels[i]
					provider.ThinkingLevel = &chosen
					a.scheduleSettingsSave()
					a.Invalidate()
				}
			}
		})
	})
}

func (a *App) temperatureRow(c *ui.Context, provider *models.ProviderSetting, p palette) {
	value := provider.Temperature
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
		ui.Text(c, "温度").FontSize(TypeMicroSize).TextColor(p.InkMuted).Width(28)
		panelSlider(c, &value, 0, 1.5).Step(0.05).Grow(1)
		ui.Text(c, fmt.Sprintf("%.2f", value)).FontSize(TypeMicroSize).TextColor(p.InkMuted).
			Width(40).TextAlign(ui.End).FontFeatures("tnum")
	})
	if value != provider.Temperature {
		provider.Temperature = value
		a.scheduleSettingsSave()
	}
}

func (a *App) outputRow(c *ui.Context, provider *models.ProviderSetting, p palette) {
	value := float64(provider.MaxTokens)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
		ui.Text(c, "输出").FontSize(TypeMicroSize).TextColor(p.InkMuted).Width(28)
		panelSlider(c, &value, 1000, 130000).Step(1000).Grow(1)
		ui.Text(c, formatCount(int(value+0.5))).FontSize(TypeMicroSize).TextColor(p.InkMuted).
			Width(52).TextAlign(ui.End).FontFeatures("tnum")
	})
	if next := int(value + 0.5); next != provider.MaxTokens {
		provider.MaxTokens = next
		a.scheduleSettingsSave()
	}
}

// panelSlider is the compact slider in the model panel: a 4 DIP track and a
// 14 DIP thumb, one look for temperature and output.
func panelSlider(c *ui.Context, value *float64, lo, hi float64) ui.Element {
	t := c.Theme()
	slider := ui.SliderBase(c, value, lo, hi).FillWidth().Height(24).
		Cursor(ui.CursorPointer)
	slider.Draw(func(p *ui.Painter, r ui.Rect) {
		frac := float32(0)
		if hi > lo {
			frac = float32((*value - lo) / (hi - lo))
		}
		if frac < 0 {
			frac = 0
		} else if frac > 1 {
			frac = 1
		}
		cy := r.Y + r.H/2
		p.Fill(ui.Rect{X: r.X, Y: cy - 2, W: r.W, H: 4}, t.Text.Alpha(0.10), 2)
		if frac > 0 {
			p.Fill(ui.Rect{X: r.X, Y: cy - 2, W: r.W * frac, H: 4}, t.Accent, 2)
		}
		x := r.X + r.W*frac
		p.Fill(ui.Rect{X: x - 7, Y: cy - 7, W: 14, H: 14}, t.Accent, 7)
		p.Fill(ui.Rect{X: x - 5, Y: cy - 5, W: 10, H: 10}, t.Surface, 5)
	})
	return slider
}

// customModelRow keeps a hand-typed model reachable without letting it crowd
// the list; gateways that return no catalog still need the way in.
func (a *App) customModelRow(c *ui.Context, provider *models.ProviderSetting) {
	if provider == nil {
		return
	}
	ui.Collapsible(c, "自定义模型 ID", &a.modelCustomOpen, func() {
		ui.Row(c).FillWidth().Gap(Space2).Padding(Space1, 0).Children(func() {
			ui.TextInput(c, &a.modelDraft).Placeholder("模型 ID").Grow(1)
			if secondaryButton(c, "使用").Clicked() {
				if value := strings.TrimSpace(a.modelDraft); value != "" {
					a.setProviderModel(provider, value)
					a.modelMenuOpen = false
				}
			}
		})
	})
}

func (a *App) setProviderModel(provider *models.ProviderSetting, model string) {
	if provider == nil {
		return
	}
	provider.Model = model
	a.modelDraft = model
	a.scheduleSettingsSave()
	a.Invalidate()
}

// The reasoning levels in the order the segmented control shows them: off,
// then the three efforts the provider model knows, labeled as it names them.
var thinkingLabels = []string{
	models.ThinkingOff.DisplayName(),
	models.ThinkingLow.DisplayName(),
	models.ThinkingHigh.DisplayName(),
	models.ThinkingMax.DisplayName(),
}

var thinkingLevels = []models.ThinkingLevel{
	models.ThinkingOff, models.ThinkingLow, models.ThinkingHigh, models.ThinkingMax,
}
