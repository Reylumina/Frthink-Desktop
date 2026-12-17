package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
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
	button := kit.ApplySurfaceBevel(clickableBase(c).Label("模型与思考").Height(ControlHeightSmall).Padding(0, Space3).
		Gap(Space1).AlignItems(ui.Center).Radius(RadiusPill).
		Background(p.Field), p, c.Theme().Dark).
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
		a.composerModelPanel(c, panel)
	})
}

// chatProvider is the service the writer uses, when it can be called. The
// composer lists this one only: picking another service belongs to settings,
// not to the model list.
func (a *App) chatProvider() *models.ProviderSetting {
	provider := a.settings.ActiveProvider()
	if provider == nil || !provider.Enabled || strings.TrimSpace(a.providerAPIKey(provider)) == "" {
		return nil
	}
	return provider
}

// ensureChatModels asks the active service for its model list once. The panel
// opens instantly with what is known and fills in as the answer arrives.
func (a *App) ensureChatModels() {
	provider := a.chatProvider()
	if provider == nil {
		return
	}
	delete(a.chatModelErr, provider.ID)
	a.ensureChatModelsFor(provider)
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
	if a.chatModelErr[provider.ID] != "" {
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
				delete(a.chatModelErr, id)
				a.chatModelOptions[id] = names
			}
			a.Invalidate()
		})
	}(provider.ID)
	a.ensureReasoningCaps(provider)
}

// reasoningLister is the client method that reads per-model reasoning metadata.
type reasoningLister interface {
	ModelReasoning(context.Context) (map[string]models.ReasoningCapability, error)
}

// ensureReasoningCaps asks an OpenRouter provider once for the reasoning
// metadata of every model it serves, so the thinking slider offers exactly the
// efforts the selected model accepts.
func (a *App) ensureReasoningCaps(provider *models.ProviderSetting) {
	if provider == nil || provider.Kind != models.ProviderOpenRouter {
		return
	}
	if a.reasoningCaps == nil {
		a.reasoningCaps = map[string]map[string]models.ReasoningCapability{}
	}
	if a.reasoningBusy == nil {
		a.reasoningBusy = map[string]bool{}
	}
	if _, ok := a.reasoningCaps[provider.ID]; ok || a.reasoningBusy[provider.ID] {
		return
	}
	lister, ok := a.newProviderClient(provider, a.providerAPIKey(provider)).(reasoningLister)
	if !ok {
		return
	}
	a.reasoningBusy[provider.ID] = true
	go func(id string) {
		caps, err := lister.ModelReasoning(context.Background())
		a.Update(func() {
			a.reasoningBusy[id] = false
			if err == nil && len(caps) > 0 {
				a.reasoningCaps[id] = caps
			}
			a.Invalidate()
		})
	}(provider.ID)
}

// attachReasoningCapability copies the fetched metadata onto the provider the
// panel and the request builders read. It is transient and never saved.
func (a *App) attachReasoningCapability(provider *models.ProviderSetting) {
	if provider == nil || provider.Kind != models.ProviderOpenRouter {
		return
	}
	capability, ok := a.reasoningCaps[provider.ID][provider.ResolvedModel()]
	if !ok {
		provider.ReasoningCaps = nil
		return
	}
	provider.ReasoningCaps = &capability
}

func (a *App) composerModelPanel(c *ui.Context, panel ui.Element) {
	p := deskPalette(c.Theme())
	// Read the active provider again: picking a model from another group in
	// the open panel changes it, and the reasoning rows must follow.
	provider := a.settings.ActiveProvider()
	a.attachReasoningCapability(provider)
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
					a.thinkingRow(c, provider, p)
					a.temperatureRow(c, provider, p)
					a.outputRow(c, provider, p)
				})
			}
		})
	})
}

// configuredModelList is the active service's models: the vendor name is a
// quiet label above the list, and the current model carries the selected
// state. Other services are chosen in settings.
func (a *App) configuredModelList(c *ui.Context, p palette) {
	provider := a.chatProvider()
	if provider == nil {
		ui.Column(c).FillWidth().Padding(Space3, Space4).Gap(Space2).
			Radius(RadiusControl).Background(p.Field).Border(1, p.Rule.Alpha(0.6)).Children(func() {
			ui.Text(c, "当前服务商不可用").FontSize(TypeSmallSize).FontWeight(600).TextColor(p.Ink)
			ui.Text(c, "在设置里填入 API Key 并启用它。").FontSize(TypeCaptionSize).TextColor(p.InkMuted)
			ui.Row(c).Padding(Space1, 0, 0, 0).Children(func() {
				if primaryButtonHeight(c, "打开设置", ControlHeight).Clicked() {
					a.modelMenuOpen = false
					a.ShowSettings()
				}
			})
		})
		return
	}
	kit.SearchField(c, &a.modelSearch, "搜索模型").FillWidth().Height(32)
	query := strings.ToLower(strings.TrimSpace(a.modelSearch))
	total := 0
	ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).FillWidth().MaxHeight(276).Children(func() {
		ui.Column(c).FillWidth().Gap(Space2).Children(func() {
			total = a.modelGroup(c, provider, query, p)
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
		// Keep the panel open: the reasoning rows below belong to the model
		// that was just picked, and closing would hide the change.
		a.scheduleSettingsSave()
		a.Invalidate()
	}
}

// thinkingRow is the reasoning strength slider: one stop per level the active
// provider accepts, from off through max. The name at the right is the exact
// effort being sent, so a level this model does not know is never shown as
// selected.
func (a *App) thinkingRow(c *ui.Context, provider *models.ProviderSetting, p palette) {
	if provider == nil {
		return
	}
	levels := provider.SupportedThinkingLevels()
	if len(levels) == 0 {
		return
	}
	current := provider.EffectiveThinkingLevel()
	index := max(slices.Index(levels, current), 0)
	shown := levels[index]
	thinking := shown != models.ThinkingOff
	if len(levels) == 1 {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Height(24).Children(func() {
			ui.Text(c, "思考").FontSize(TypeMicroSize).TextColor(p.InkMuted).Width(28)
			ui.Spacer(c).Grow(1)
			color, weight := p.InkMuted, 400
			if thinking {
				color, weight = p.Ink, 500
			}
			ui.Text(c, shown.DisplayName()).FontSize(TypeMicroSize).FontWeight(weight).
				TextColor(color).TextAlign(ui.End)
		})
		return
	}
	value := float64(index)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
		ui.Text(c, "思考").FontSize(TypeMicroSize).TextColor(p.InkMuted).Width(28)
		levelSlider(c, &value, len(levels)).Grow(1).Label("思考")
		color, weight := p.InkMuted, 400
		if thinking {
			color, weight = p.Ink, 500
		}
		ui.Text(c, shown.DisplayName()).FontSize(TypeMicroSize).FontWeight(weight).
			TextColor(color).Width(52).TextAlign(ui.End)
	})
	next := int(value + 0.5)
	if next < 0 {
		next = 0
	} else if next >= len(levels) {
		next = len(levels) - 1
	}
	if next != index {
		chosen := levels[next]
		provider.ThinkingLevel = &chosen
		a.scheduleSettingsSave()
		a.Invalidate()
	}
}

// levelSlider is the discrete slider in the model panel: the same 4 DIP track
// and 14 DIP thumb as panelSlider, with a hairline tick at every stop so the
// number of levels is visible before the first drag.
func levelSlider(c *ui.Context, value *float64, steps int) ui.Element {
	t := c.Theme()
	slider := ui.SliderBase(c, value, 0, float64(steps-1)).FillWidth().Height(24).
		Step(1).Cursor(ui.CursorPointer)
	slider.Draw(func(p *ui.Painter, r ui.Rect) {
		if steps < 2 || r.W <= 14 {
			return
		}
		frac := float32(*value / float64(steps-1))
		if frac < 0 {
			frac = 0
		} else if frac > 1 {
			frac = 1
		}
		cy := r.Y + r.H/2
		p.Fill(ui.Rect{X: r.X, Y: cy - 2, W: r.W, H: 4}, t.Text.Alpha(0.10), 2)
		x := r.X + 7 + (r.W-14)*frac
		if frac > 0 {
			p.Fill(ui.Rect{X: r.X, Y: cy - 2, W: x - r.X, H: 4}, t.Accent, 2)
		}
		for i := range steps {
			tick := r.X + 7 + (r.W-14)*float32(i)/float32(steps-1)
			p.Fill(ui.Rect{X: tick - 1, Y: cy + 4, W: 2, H: 2}, t.Text.Alpha(0.22), 1)
		}
		p.Fill(ui.Rect{X: x - 7, Y: cy - 7, W: 14, H: 14}, t.Accent, 7)
		p.Fill(ui.Rect{X: x - 5, Y: cy - 5, W: 10, H: 10}, t.Surface, 5)
	})
	return slider
}

func (a *App) temperatureRow(c *ui.Context, provider *models.ProviderSetting, p palette) {
	value := provider.Temperature
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
		ui.Text(c, "温度").FontSize(TypeMicroSize).TextColor(p.InkMuted).Width(28)
		panelSlider(c, &value, 0, 2).Step(0.05).Grow(1)
		ui.Text(c, fmt.Sprintf("%.2f", value)).FontSize(TypeMicroSize).TextColor(p.InkMuted).
			Width(40).TextAlign(ui.End).FontFeatures("tnum")
	})
	if value != provider.Temperature {
		provider.Temperature = value
		a.scheduleSettingsSave()
	}
}

// outputTokenStops are the binary output caps the slider snaps to, so every
// stop reads as a whole K (2K, 4K, 8K … 128K).
var outputTokenStops = []int{2048, 4096, 8192, 16384, 32768, 65536, 131072}

func (a *App) outputRow(c *ui.Context, provider *models.ProviderSetting, p palette) {
	index := slices.Index(outputTokenStops, provider.MaxTokens)
	if index < 0 {
		index = nearestOutputTokenStop(provider.MaxTokens)
		provider.MaxTokens = outputTokenStops[index]
		a.scheduleSettingsSave()
	}
	value := float64(index)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
		ui.Text(c, "输出").FontSize(TypeMicroSize).TextColor(p.InkMuted).Width(28)
		ui.Column(c).Grow(1).Children(func() {
			notchSlider(c, &value, 0, float64(len(outputTokenStops)-1), 1)
		})
		ui.Text(c, formatOutputTokens(outputTokenStops[clampOutputStop(int(value+0.5))])).FontSize(TypeMicroSize).TextColor(p.InkMuted).
			Width(52).TextAlign(ui.End).FontFeatures("tnum")
	})
	if next := clampOutputStop(int(value + 0.5)); next != index {
		provider.MaxTokens = outputTokenStops[next]
		a.scheduleSettingsSave()
	}
}

// nearestOutputTokenStop picks the closest binary stop to a value saved before
// the slider used them; a missing value starts at 32K.
func nearestOutputTokenStop(tokens int) int {
	if tokens <= 0 {
		return slices.Index(outputTokenStops, 32768)
	}
	best, bestDistance := 0, -1
	for i, stop := range outputTokenStops {
		distance := stop - tokens
		if distance < 0 {
			distance = -distance
		}
		if bestDistance < 0 || distance < bestDistance {
			best, bestDistance = i, distance
		}
	}
	return best
}

// clampOutputStop keeps a rounded slider position inside the stop list.
func clampOutputStop(index int) int {
	if index < 0 {
		return 0
	}
	if index >= len(outputTokenStops) {
		return len(outputTokenStops) - 1
	}
	return index
}

// formatOutputTokens reads the cap in binary K, matching the slider stops.
func formatOutputTokens(n int) string {
	return fmt.Sprintf("%dK", n/1024)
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
