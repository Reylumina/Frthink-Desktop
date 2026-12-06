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
	button := clickableBase(c).Label("模型与思考").Height(ControlHeightSmall).Padding(0, Space3).
		Gap(Space1).AlignItems(ui.Center).Radius(RadiusPill).
		Background(p.Field).Border(1, p.Rule).
		Transition(motionPress).Tooltip("模型与思考")
	if button.Pressed() {
		button.Scale(0.97, 0.97)
	}
	if button.Hovered() {
		button.Background(p.Hover).BorderColor(p.Edge)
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
			a.ensureChatModels()
		}
	}
	ui.PopoverBase(c, button, &a.modelMenuOpen, func(panel ui.Element) {
		a.composerModelPanel(c, provider, panel)
	})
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
	panel = stylePopover(c, panel, 320, Space4).Clip()
	panel.Children(func() {
		ui.Column(c).FillWidth().Gap(Space3).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "模型与参数").FontSize(TypeSmallSize).FontWeight(600).TextColor(p.Ink).Grow(1)
				if iconButton(c, iconX, "收起").Clicked() {
					a.modelMenuOpen = false
				}
			})
			a.configuredModelList(c, p)
			if provider != nil {
				divider(c)
				ui.Column(c).FillWidth().Gap(Space3).Children(func() {
					ui.Text(c, "推理参数").FontSize(TypeCaptionSize).FontWeight(500).TextColor(p.InkMuted)
					a.thinkingSegments(c, provider, p)
					a.temperatureRow(c, provider, p)
					a.outputRow(c, provider, p)
				})
			}
		})
	})
}

// configuredModelList is one vertical list, grouped by provider: the vendor
// name is a quiet label above its models, and the current model carries the
// selected state. There are no provider chips and no second switcher.
func (a *App) configuredModelList(c *ui.Context, p palette) {
	providers := a.configuredProviders()
	if len(providers) == 0 {
		ui.Column(c).FillWidth().Padding(Space3, Space4).Gap(Space2).
			Radius(RadiusControl).Background(p.Field).Border(1, p.Rule.Alpha(0.6)).Children(func() {
			ui.Text(c, "还没有可用的服务商").FontSize(TypeSmallSize).FontWeight(600).TextColor(p.Ink)
			ui.Text(c, "先在设置里填入 API Key 并启用服务商。").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
			ui.Row(c).Padding(Space1, 0, 0, 0).Children(func() {
				if primaryButtonHeight(c, "打开设置", ControlHeight).Clicked() {
					a.modelMenuOpen = false
					a.ShowSettings()
				}
			})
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
		a.modelMenuOpen = false
		a.scheduleSettingsSave()
		a.Invalidate()
	}
}

// thinkingSegments exposes the four reasoning strength levels (关闭 / 低 / 高 / 极高)
// as one spring-animated segmented control.
func (a *App) thinkingSegments(c *ui.Context, provider *models.ProviderSetting, p palette) {
	levels := []models.ThinkingLevel{
		models.ThinkingOff,
		models.ThinkingLow,
		models.ThinkingHigh,
		models.ThinkingMax,
	}
	labels := make([]string, len(levels))
	for i, lvl := range levels {
		labels[i] = lvl.DisplayName()
	}
	activeIdx := 0
	current := provider.EffectiveThinkingLevel()
	for i, lvl := range levels {
		if lvl == current {
			activeIdx = i
			break
		}
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
		ui.Text(c, "思考").FontSize(TypeMicroSize).TextColor(p.InkMuted).Width(28)
		track := ui.Row(c).Grow(1).MinWidth(0).Height(26).Padding(2, 2).Gap(1).
			Background(p.Field).Radius(RadiusControl).AlignItems(ui.Center).Clip()
		pos := track.AnimateTo("thinking-seg", float32(activeIdx), ui.Snappy)
		if pos > float32(len(levels)-1) {
			pos = float32(len(levels) - 1)
		}
		track.Draw(func(painter *ui.Painter, r ui.Rect) {
			n := float32(len(levels))
			if n <= 0 || r.W <= 4 {
				return
			}
			innerW := r.W - 4
			segW := (innerW - (n - 1)) / n
			if segW < 0 {
				segW = 0
			}
			x := r.X + 2 + pos*(segW+1)
			painter.Fill(ui.Rect{X: x, Y: r.Y + 2, W: segW, H: r.H - 4}, p.Sheet, RadiusTight)
		})
		track.Children(func() {
			for i, label := range labels {
				active := i == activeIdx
				segment := clickableBase(c).Label(label).Grow(1).MinWidth(0).Height(22).Center().
					Radius(RadiusTight).Background(ui.Transparent).Transition(motionPress)
				if segment.Pressed() {
					segment.Scale(0.96, 0.96)
				} else if !active && segment.Hovered() {
					segment.Background(p.Hover)
				}
				segment.Children(func() {
					color, weight := p.InkMuted, 400
					if active {
						color, weight = p.Ink, 600
					}
					ui.Text(c, label).FontSize(TypeMicroSize).FontWeight(weight).TextColor(color).MaxLines(1)
				})
				if segment.Clicked() {
					chosen := levels[i]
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
		x := r.X + 7 + (r.W-14)*frac
		if r.W < 14 {
			x = r.X + r.W*frac
		}
		if frac > 0 {
			p.Fill(ui.Rect{X: r.X, Y: cy - 2, W: x - r.X, H: 4}, t.Accent, 2)
		}
		p.Fill(ui.Rect{X: x - 7, Y: cy - 7, W: 14, H: 14}, t.Accent, 7)
		p.Fill(ui.Rect{X: x - 5, Y: cy - 5, W: 10, H: 10}, t.Surface, 5)
	})
	return slider
}
