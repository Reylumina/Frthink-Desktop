package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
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
func (a *App) composerModelPill() {
	c := ui.Current()
	buttonStyle := []style.Attr{
		style.Height(ControlHeightSmall),
		style.Padding(0, Space3),
		style.Gap(Space1),
		style.Align(style.Center),
		style.Radius(RadiusPill),
		motionPress,
	}
	buttonStyle = append(buttonStyle, deskStyle(c, func(p palette) style.Attr {
		attrs := style.Of(
			style.Background(p.Sheet),
			style.BorderWidth(1),
			style.BorderColor(p.Rule),
			style.Hover(style.Background(p.Hover), style.BorderColor(p.Edge)),
			style.Pressed(style.Background(p.Pressed), style.BorderColor(p.Edge)),
		)
		if a.modelMenuOpen.Get() {
			return style.Of(attrs, style.Background(p.Hover), style.BorderColor(p.Edge))
		}
		return attrs
	}))
	button := clickableBase().Key("composer-model-pill").Label("模型与思考").Style(buttonStyle...).Tooltip("模型与思考")
	pillRev := a.composerPillSignal()
	button.Children(func() {
		ui.Show(func() bool {
			pillRev.Get()
			provider := a.settings.ActiveProvider()
			return provider != nil && provider.EffectiveThinkingLevel() != models.ThinkingOff
		}, func() {
			ui.Icon(iconModel).Style(
				style.Width(12),
				style.Height(12),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Accent })),
			)
		})
		ui.Text(func() string {
			pillRev.Get()
			provider := a.settings.ActiveProvider()
			if provider == nil {
				return "选择模型"
			}
			return provider.ResolvedModel()
		}).Style(
			style.FontSize(TypeSmallSize),
			style.LineHeight(TypeCompactLine),
			style.MaxLines(1),
			style.MaxWidth(200),
			style.Padding(0, 0, 2*TextOpticalRise, 0),
			deskStyle(c, func(p palette) style.Attr {
				labelColor := p.InkMuted
				if a.modelMenuOpen.Get() {
					labelColor = p.Ink
				}
				return style.Of(
					style.TextColor(labelColor),
					style.GroupHover(style.TextColor(p.Ink)),
				)
			}),
		)
	})
	button.OnClick(func() {
		next := !a.modelMenuOpen.Peek()
		a.closeWriterPopovers()
		writeSignal(a, a.modelMenuOpen, next)
		if next {
			a.modelSearch = ""
			a.modelSearchSignal().Set("")
			a.ensureChatModels()
		}
	})
	kit.PopoverBase(button, a.modelMenuOpen, func(panel ui.Element) {
		a.composerModelPanel(panel)
	})
}

func (a *App) composerPillSignal() *ui.Signal[uint64] {
	if a.composerPillRev == nil {
		a.composerPillRev = ui.NewSignal[uint64](0)
	}
	return a.composerPillRev
}

func (a *App) bumpComposerPill() {
	sig := a.composerPillSignal()
	sig.Set(sig.Peek() + 1)
}

// chatProvider is the service the writer uses, when it can be called. The
// composer lists this one only: picking another service belongs to settings,
// not to the model list.
func (a *App) chatProvider() *models.ProviderSetting {
	provider := a.settings.ActiveProvider()
	if provider == nil || !provider.Enabled {
		return nil
	}
	if strings.TrimSpace(a.providerAPIKey(provider)) == "" && !isLoopbackBaseURL(provider.BaseURLForDisplay()) {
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
		ctx, cancel := a.networkContext(30 * time.Second)
		defer cancel()
		names, err := client.ListModels(ctx)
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
		ctx, cancel := a.networkContext(30 * time.Second)
		defer cancel()
		caps, err := lister.ModelReasoning(ctx)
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

func (a *App) composerModelPanel(panel ui.Element) {
	c := ui.Current()
	// Read the active provider again: picking a model from another group in
	// the open panel changes it, and the reasoning rows must follow.
	provider := a.settings.ActiveProvider()
	a.attachReasoningCapability(provider)
	panel = stylePopover(panel, 320, Space4).Style(style.Overflow(style.Clip))
	panel.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space3)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				ui.Text("模型与参数").Style(
					style.FontSize(TypeSmallSize),
					style.FontWeight(600),
					style.Grow(1),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
				)
				iconButton(iconX, "收起").OnClick(func() {
					writeSignal(a, a.modelMenuOpen, false)
				})
			})
			a.configuredModelList()
			if provider != nil {
				divider()
				ui.Column().Style(style.Width(style.Fill), style.Gap(Space3)).Children(func() {
					ui.Text("推理参数").Style(
						style.FontSize(TypeCaptionSize),
						style.FontWeight(500),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
					)
					a.thinkingRow(provider)
					a.temperatureRow(provider)
					a.outputRow(provider)
				})
			}
		})
	})
}

// configuredModelList is the active service's models: the vendor name is a
// quiet label above the list, and the current model carries the selected
// state. Other services are chosen in settings.
func (a *App) configuredModelList() {
	c := ui.Current()
	provider := a.chatProvider()
	if provider == nil {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(Space3, Space4),
			style.Gap(Space2),
			style.Radius(RadiusControl),
			deskStyle(c, func(p palette) style.Attr {
				return style.Of(
					style.Background(p.Field),
					style.BorderWidth(1),
					style.BorderColor(p.RuleSubtle),
				)
			}),
		).Children(func() {
			ui.Text("当前服务商不可用").Style(
				style.FontSize(TypeSmallSize),
				style.FontWeight(600),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
			)
			ui.Text("在设置里填入 API Key 并启用它。").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			ui.Row().Style(style.Padding(Space1, 0, 0, 0)).Children(func() {
				primaryButtonHeight("打开设置", ControlHeight).OnClick(func() {
					writeSignal(a, a.modelMenuOpen, false)
					a.ShowSettings()
				})
			})
		})
		return
	}
	searchSig := a.modelSearchSignal()
	kit.SearchField(searchSig, "搜索模型").Style(style.Width(style.Fill), style.Height(32)).OnChange(func() {
		a.modelSearch = searchSig.Peek()
	})
	ui.Dynamic(func() {
		text := searchSig.Get()
		a.modelSearch = text
		query := strings.ToLower(strings.TrimSpace(text))
		matched := a.chatModelMatches(provider, query)
		if len(matched) == 0 {
			ui.Text("没有匹配的模型").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			return
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
			ui.Text(provider.DisplayTitle()).Style(
				style.FontSize(TypeMicroSize),
				style.Padding(Space1, Space2),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			listHeight := min(float32(len(matched))*28, 276)
			ui.List(matched, func(name string) string { return name }, func(name string, _ ui.ListRow) {
				a.modelRow(provider, name)
			}).Scrollbars(false).Style(style.Height(listHeight))
			if a.chatModelBusy[provider.ID] {
				ui.Column().Style(style.Width(style.Fill), style.Padding(Space2), style.Gap(Space2)).Children(func() {
					ui.Text("正在获取模型列表…").Style(
						style.FontSize(TypeCaptionSize),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
					)
					skeletonBar().Style(style.Width(196))
					skeletonBar().Style(style.Width(136))
				})
			} else if errText := a.chatModelErr[provider.ID]; errText != "" {
				ui.Column().Style(style.Width(style.Fill), style.Padding(Space1, 0)).Children(func() {
					errorCallout("模型列表获取失败", errText, "重试", func() {
						delete(a.chatModelErr, provider.ID)
						a.ensureChatModelsFor(provider)
					})
				})
			}
		})
	})
}

func (a *App) modelSearchSignal() *ui.Signal[string] {
	if a.modelSearchSig == nil || a.modelSearchSig.Peek() != a.modelSearch {
		a.modelSearchSig = ui.NewSignal(a.modelSearch)
	}
	return a.modelSearchSig
}

// chatModelMatches merges the active model with the fetched options and caches
// the filtered names, so opening the panel does not rebuild the list each frame.
func (a *App) chatModelMatches(provider *models.ProviderSetting, query string) []string {
	current := provider.ResolvedModel()
	options := a.chatModelOptions[provider.ID]
	key := chatModelMatchKey{
		providerID: provider.ID, query: query, current: current, optionsLen: len(options),
	}
	if len(options) > 0 {
		key.optionsFirst = options[0]
		key.optionsLast = options[len(options)-1]
	}
	if a.chatModelMatchSet && a.chatModelMatchKey == key {
		return a.chatModelMatched
	}
	matched := make([]string, 0, len(options)+1)
	seen := make(map[string]bool, len(options)+1)
	add := func(name string) {
		if strings.TrimSpace(name) == "" || seen[name] {
			return
		}
		seen[name] = true
		if query == "" || strings.Contains(strings.ToLower(name), query) {
			matched = append(matched, name)
		}
	}
	add(current)
	for _, name := range options {
		add(name)
	}
	a.chatModelMatched = matched
	a.chatModelMatchKey = key
	a.chatModelMatchSet = true
	return matched
}

func (a *App) modelRow(provider *models.ProviderSetting, name string) {
	c := ui.Current()
	active := provider.ID == a.settings.ActiveProviderID && name == provider.ResolvedModel()
	row := clickableBase().Label(name).Style(
		style.Width(style.Fill),
		style.Height(28),
		style.Padding(0, Space2),
		style.Radius(RadiusTight),
		motionHover,
		deskStyle(c, func(p palette) style.Attr {
			return style.Hover(style.Background(p.Hover))
		}),
	)
	row.Children(func() {
		ui.Text(name).Style(
			style.FontSize(TypeSmallSize),
			style.MaxLines(1),
			style.Grow(1),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
		)
		if active {
			ui.Text("当前").Style(
				style.FontSize(TypeMicroSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		}
	})
	row.OnClick(func() {
		a.settings.ActiveProviderID = provider.ID
		provider.Model = name
		// Keep the panel open: the reasoning rows below belong to the model
		// that was just picked, and closing would hide the change.
		a.scheduleSettingsSave()
		a.bumpComposerPill()
		a.Invalidate()
	})
}

// thinkingRow is the reasoning strength slider: one stop per level the active
// provider accepts, from off through max. The name at the right is the exact
// effort being sent, so a level this model does not know is never shown as
// selected.
func (a *App) thinkingRow(provider *models.ProviderSetting) {
	if provider == nil {
		return
	}
	c := ui.Current()
	levels := provider.SupportedThinkingLevels()
	if len(levels) == 0 {
		return
	}
	current := provider.EffectiveThinkingLevel()
	index := max(slices.Index(levels, current), 0)
	shown := levels[index]
	thinking := shown != models.ThinkingOff
	if len(levels) == 1 {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2), style.Height(24)).Children(func() {
			ui.Text("思考").Style(
				style.FontSize(TypeMicroSize),
				style.Width(28),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			ui.Spacer().Style(style.Grow(1))
			weight := 400
			if thinking {
				weight = 500
			}
			ui.Text(shown.DisplayName()).Style(
				style.FontSize(TypeMicroSize),
				style.FontWeight(style.Weight(weight)),
				style.TextAlign(style.End),
				deskStyle(c, func(p palette) style.Attr {
					color := p.InkMuted
					if thinking {
						color = p.Ink
					}
					return style.TextColor(color)
				}),
			)
		})
		return
	}
	offIndex := slices.Index(levels, models.ThinkingOff)
	sig := ui.NewSignal(float64(index))
	levelIndex := func(v float64) int {
		return min(max(int(v+0.5), 0), len(levels)-1)
	}
	levelAt := func() int { return levelIndex(sig.Get()) }
	levelPeek := func() int { return levelIndex(sig.Peek()) }
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
		ui.Text("思考").Style(
			style.FontSize(TypeMicroSize),
			style.Width(28),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
		kit.SliderSignal(sig, kit.SliderOptions{
			Lo: 0, Hi: float64(len(levels) - 1), Step: 1, Height: 24, TrackHeight: 4, Ticks: true,
		}, func() {
			next := levelPeek()
			if next == index {
				return
			}
			chosen := levels[next]
			provider.ThinkingLevel = &chosen
			a.scheduleSettingsSave()
			a.bumpComposerPill()
		}).Style(style.Grow(1)).Label("思考")
		ui.Text(func() string {
			return levels[levelAt()].DisplayName()
		}).Style(
			style.FontSize(TypeMicroSize),
			style.FontWeight(func() style.Weight {
				if levelAt() != offIndex {
					return style.Weight(500)
				}
				return style.Weight(400)
			}),
			style.TextColor(func() style.Color {
				p := deskPalette(c.Theme())
				if levelAt() != offIndex {
					return p.Ink
				}
				return p.InkMuted
			}),
			style.Width(52),
			style.TextAlign(style.End),
		)
	})
}

func (a *App) temperatureRow(provider *models.ProviderSetting) {
	c := ui.Current()
	sig := ui.NewSignal(provider.Temperature)
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
		ui.Text("温度").Style(
			style.FontSize(TypeMicroSize),
			style.Width(28),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
		kit.SliderSignal(sig, kit.SliderOptions{
			Lo: 0, Hi: 2, Step: 0.05, Height: 24, TrackHeight: 4,
		}, func() {
			value := sig.Peek()
			if value != provider.Temperature {
				provider.Temperature = value
				a.scheduleSettingsSave()
			}
		}).Style(style.Grow(1))
		ui.Textf("%.2f", sig).Style(
			style.FontSize(TypeMicroSize),
			style.Width(40),
			style.TextAlign(style.End),
			style.FontFeatures("tnum"),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
	})
}

// outputTokenStops are the binary output caps the slider snaps to, so every
// stop reads as a whole K (2K, 4K, 8K … 128K).
var outputTokenStops = []int{2048, 4096, 8192, 16384, 32768, 65536, 131072}

func (a *App) outputRow(provider *models.ProviderSetting) {
	c := ui.Current()
	index := slices.Index(outputTokenStops, provider.MaxTokens)
	if index < 0 {
		index = nearestOutputTokenStop(provider.MaxTokens)
		provider.MaxTokens = outputTokenStops[index]
		a.scheduleSettingsSave()
	}
	sig := ui.NewSignal(float64(index))
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
		ui.Text("输出").Style(
			style.FontSize(TypeMicroSize),
			style.Width(28),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
		ui.Column().Style(style.Grow(1)).Children(func() {
			kit.SliderSignal(sig, kit.SliderOptions{
				Lo: 0, Hi: float64(len(outputTokenStops) - 1), Step: 1, Height: 36, TrackHeight: 2, Ticks: true,
			}, func() {
				next := clampOutputStop(int(sig.Peek() + 0.5))
				if next != index {
					provider.MaxTokens = outputTokenStops[next]
					a.scheduleSettingsSave()
				}
			})
		})
		ui.Text(func() string {
			return formatOutputTokens(outputTokenStops[clampOutputStop(int(sig.Get()+0.5))])
		}).Style(
			style.FontSize(TypeMicroSize),
			style.Width(52),
			style.TextAlign(style.End),
			style.FontFeatures("tnum"),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
	})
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
