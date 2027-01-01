package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

var (
	iconModelStarFilled = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="currentColor" d="M12 2.6 14.9 8.5l6.5.9-4.7 4.6 1.1 6.5L12 17.4l-5.8 3.1 1.1-6.5L2.6 9.4l6.5-.9L12 2.6Z"/></svg>`))
	iconModelStar       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" d="M12 3.2 14.7 8.7l6.1.9-4.4 4.3 1 6.1L12 17.1l-5.4 2.9 1-6.1-4.4-4.3 6.1-.9L12 3.2Z"/></svg>`))
)

// The composer is the work entry: the model, its controls, the run status and
// the send button live inside its well. Deterministic choices stay visible; the
// model panel holds the settings a desktop author tunes once.

// composerModelPill is the single control for the model and its thinking
// level. It shows only the model name: the provider and the level live in the
// panel, so the composer footer keeps one short line instead of a capsule of
// labels. A spark marks that thinking is on, without spelling out the level.
func (c *writerController) composerModelPill() {
	a := c.app
	ctx := ui.Current()
	button := kit.Clickable().Key("composer-model-pill").Label("模型与思考").Style(
		style.Height(ControlHeightSmall),
		style.Padding(0, Space3),
		style.Gap(Space1),
		style.Align(style.Center),
		style.Radius(RadiusPill),
		motionPress,
		kit.DeskStyle(ctx, func(p palette) style.Attr {
			return style.Of(
				style.Background(p.Sheet),
				style.BorderWidth(1),
				style.BorderColor(p.Rule),
				style.Hover(style.Background(p.Hover), style.BorderColor(p.Edge)),
				style.Pressed(style.Background(p.Pressed), style.BorderColor(p.Edge)),
				style.When(c.modelMenuOpen, style.Background(p.Hover), style.BorderColor(p.Edge)),
			)
		}),
	).Tooltip("模型与思考")
	button.Children(func() {
		ui.Show(func() bool {
			c.composerPillRev.Get()
			provider := a.settings.ActiveProvider()
			return provider != nil && provider.EffectiveThinkingLevel() != models.ThinkingOff
		}, func() {
			ui.Icon(iconModel).Style(
				style.Width(12),
				style.Height(12),
				kit.TextAccent(),
			)
		})
		ui.Text(func() string {
			c.composerPillRev.Get()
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
			kit.DeskStyle(ctx, func(p palette) style.Attr {
				labelColor := p.InkMuted
				if c.modelMenuOpen.Get() {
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
		if !c.toggleWriterPopover(c.modelMenuOpen) {
			return
		}
		c.modelSearchSig.Set("")
		c.ensureChatModels()
	})
	kit.PopoverBase(button, c.modelMenuOpen, func(panel ui.Element) {
		c.composerModelPanel(panel)
	})
}

func (c *writerController) bumpComposerPill() {
	c.composerPillRev.Set(c.composerPillRev.Peek() + 1)
}

// chatProvider is the service the writer uses, when it can be called. The
// composer lists this one only: picking another service belongs to settings,
// not to the model list.
func (c *writerController) chatProvider() *models.ProviderSetting {
	a := c.app
	provider := a.settings.ActiveProvider()
	if !a.providerCtrl.usable(provider) {
		return nil
	}
	return provider
}

// ensureChatModels asks the active service for its model list once. The panel
// opens instantly with what is known and fills in as the answer arrives.
func (c *writerController) ensureChatModels() {
	a := c.app
	provider := c.chatProvider()
	if provider == nil {
		return
	}
	a.providerCtrl.fetchProviderModels(provider, false)
}

// reasoningLister is the client method that reads per-model reasoning metadata.
// ensureReasoningCaps asks an OpenRouter provider once for the reasoning
// metadata of every model it serves, so the thinking slider offers exactly the
// efforts the selected model accepts.
func (c *writerController) ensureReasoningCaps(provider *models.ProviderSetting) {
	a := c.app
	if provider == nil || provider.Kind != models.ProviderOpenRouter {
		return
	}
	if a.providerCtrl.reasoningCaps == nil {
		a.providerCtrl.reasoningCaps = map[string]map[string]models.ReasoningCapability{}
	}
	if a.providerCtrl.reasoningBusy == nil {
		a.providerCtrl.reasoningBusy = map[string]bool{}
	}
	if _, ok := a.providerCtrl.reasoningCaps[provider.ID]; ok || a.providerCtrl.reasoningBusy[provider.ID] {
		return
	}
	snapshot := provider.Clone()
	apiKey := a.providerCtrl.providerAPIKey(provider)
	a.providerCtrl.reasoningBusy[provider.ID] = true
	go func(id string) {
		ctx, cancel := a.networkContext(30 * time.Second)
		defer cancel()
		caps, supported, err := a.providerRuntime().ProbeReasoning(ctx, snapshot, apiKey)
		a.Update(func() {
			a.providerCtrl.reasoningBusy[id] = false
			if supported && err == nil && len(caps) > 0 {
				a.providerCtrl.reasoningCaps[id] = caps
			}
			bumpRevSignal(a, &c.writerControlsRev)
		})
	}(provider.ID)
}

// attachReasoningCapability copies the fetched metadata onto the provider the
// panel and the request builders read. It is transient and never saved.
func (c *writerController) attachReasoningCapability(provider *models.ProviderSetting) {
	a := c.app
	if provider == nil || provider.Kind != models.ProviderOpenRouter {
		return
	}
	capability, ok := a.providerCtrl.reasoningCaps[provider.ID][provider.ResolvedModel()]
	if !ok {
		provider.ReasoningCaps = nil
		return
	}
	provider.ReasoningCaps = &capability
}

func (c *writerController) composerModelPanel(panel ui.Element) {
	a := c.app
	// Read the active provider again: picking a model from another group in
	// the open panel changes it, and the reasoning rows must follow.
	provider := a.settings.ActiveProvider()
	c.attachReasoningCapability(provider)
	panel = kit.StylePopover(panel, 320, Space4).Style(style.Overflow(style.Clip))
	panel.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space3)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				ui.Text("模型与参数").Style(
					style.FontSize(TypeSmallSize),
					style.FontWeight(600),
					style.Grow(1),
					kit.TextInk(),
				)
				kit.IconButton(iconX, "收起").OnClick(func() {
					writeSignal(a, c.modelMenuOpen, false)
				})
			})
			c.configuredModelList()
			ui.Dynamic(func() {
				c.writerControlsRev.Get()
				provider := a.settings.ActiveProvider()
				c.attachReasoningCapability(provider)
				if provider == nil {
					return
				}
				kit.HairlineRule()
				ui.Column().Style(style.Width(style.Fill), style.Gap(Space3)).Children(func() {
					ui.Text("推理参数").Style(
						style.FontSize(TypeCaptionSize),
						style.FontWeight(500),
						kit.TextMuted(),
					)
					c.thinkingRow(provider)
					c.temperatureRow(provider)
					c.outputRow(provider)
				})
			})
		})
	})
}

// configuredModelList is the active service's models: the vendor name is a
// quiet label above the list, and the current model carries the selected
// state. Other services are chosen in settings.
func (c *writerController) configuredModelList() {
	a := c.app
	ctx := ui.Current()
	provider := c.chatProvider()
	if provider == nil {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(Space3, Space4),
			style.Gap(Space2),
			style.Radius(RadiusControl),
			kit.DeskStyle(ctx, func(p palette) style.Attr {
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
				kit.TextInk(),
			)
			ui.Text("在设置里填入 API Key 并启用它。").Style(
				style.FontSize(TypeCaptionSize),
				kit.TextMuted(),
			)
			ui.Row().Style(style.Padding(Space1, 0, 0, 0)).Children(func() {
				kit.PrimaryButtonHeight("打开设置", ControlHeight).OnClick(func() {
					writeSignal(a, c.modelMenuOpen, false)
					a.ShowSettings()
				})
			})
		})
		return
	}
	searchSig := &c.modelSearchSig
	kit.SearchField(searchSig, "搜索模型").Style(style.Width(style.Fill), style.Height(32))
	onlyFavorites := ui.NewSignal(false)
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		kit.CheckboxSignal(onlyFavorites, "仅收藏", nil)
	})
	ui.Dynamic(func() {
		c.writerControlsRev.Get()
		a.pcCoreCtrl.rev.Get()
		a.pcCoreCtrl.ensureRemoteLoaded()
		text := searchSig.Get()
		query := strings.ToLower(strings.TrimSpace(text))
		matched := c.chatModelMatches(provider, query)
		localMatched := c.remoteCoreModelMatches(query)
		favorites := favoriteModelSet(a.settings)
		isFavorite := func(name string) bool {
			_, ok := favorites[name]
			return ok
		}
		favoriteMatched := make([]string, 0, 2)
		seenFavorite := make(map[string]bool, 2)
		addFavorite := func(name string) {
			if seenFavorite[name] || !isFavorite(name) {
				return
			}
			seenFavorite[name] = true
			favoriteMatched = append(favoriteMatched, name)
		}
		restMatched := make([]string, 0, len(matched))
		for _, name := range matched {
			if isFavorite(name) {
				addFavorite(name)
			} else {
				restMatched = append(restMatched, name)
			}
		}
		restLocal := make([]string, 0, len(localMatched))
		for _, name := range localMatched {
			if isFavorite(name) {
				addFavorite(name)
			} else {
				restLocal = append(restLocal, name)
			}
		}
		if onlyFavorites.Get() {
			restMatched = nil
			restLocal = nil
		}
		if len(favoriteMatched) == 0 && len(restMatched) == 0 && len(restLocal) == 0 {
			emptyText := "没有匹配的模型"
			if onlyFavorites.Get() && query == "" {
				emptyText = "还没有收藏的模型"
			}
			ui.Text(emptyText).Style(
				style.FontSize(TypeCaptionSize),
				kit.TextMuted(),
			)
			return
		}
		if len(favoriteMatched) > 0 {
			c.modelGroupList("收藏模型", provider, favoriteMatched)
		}
		if len(restMatched) > 0 {
			c.modelMatchesList(provider, restMatched)
		}
		if len(restLocal) > 0 {
			c.remoteCoreModelsList(provider, restLocal)
		}
	})
}

func (c *writerController) modelMatchesList(provider *models.ProviderSetting, matched []string) {
	c.modelGroupList(provider.DisplayTitle(), provider, matched)
	c.modelListStatus(provider)
}

func (c *writerController) modelGroupList(title string, provider *models.ProviderSetting, matched []string) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
		ui.Text(title).Style(
			style.FontSize(TypeMicroSize),
			style.Padding(Space1, Space2),
			kit.TextMuted(),
		)
		listHeight := min(float32(len(matched))*28, 276)
		ui.List(matched, func(name string) string { return name }, func(name string, _ ui.ListRow) {
			c.modelRow(provider, name)
		}).Scrollbars(false).Style(style.Height(listHeight))
	})
}

func (c *writerController) modelListStatus(provider *models.ProviderSetting) {
	a := c.app
	if a.providerCtrl.chatModelBusy[provider.ID] {
		ui.Column().Style(style.Width(style.Fill), style.Padding(Space2), style.Gap(Space2)).Children(func() {
			ui.Text("正在获取模型列表…").Style(
				style.FontSize(TypeCaptionSize),
				kit.TextTertiary(),
			)
			kit.SkeletonBar().Style(style.Width(196))
			kit.SkeletonBar().Style(style.Width(136))
		})
		return
	}
	errText := a.providerCtrl.chatModelErr[provider.ID]
	if errText == "" {
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Padding(Space1, 0)).Children(func() {
		kit.ErrorCallout("模型列表获取失败", errText, "重试", func() {
			delete(a.providerCtrl.chatModelErr, provider.ID)
			a.providerCtrl.fetchProviderModels(provider, false)
		})
	})
}

// chatModelMatches merges the active model with the fetched options and caches
// the filtered names, so opening the panel does not rebuild the list each frame.
func (c *writerController) chatModelMatches(provider *models.ProviderSetting, query string) []string {
	a := c.app
	current := provider.ResolvedModel()
	options := a.providerCtrl.chatModelOptions[provider.ID]
	key := chatModelMatchKey{
		providerID: provider.ID, query: query, current: current, optionsLen: len(options),
	}
	if len(options) > 0 {
		key.optionsFirst = options[0]
		key.optionsLast = options[len(options)-1]
	}
	if a.providerCtrl.chatModelMatchSet && a.providerCtrl.chatModelMatchKey == key {
		return a.providerCtrl.chatModelMatched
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
	a.providerCtrl.chatModelMatched = matched
	a.providerCtrl.chatModelMatchKey = key
	a.providerCtrl.chatModelMatchSet = true
	return matched
}

func (c *writerController) remoteCoreModelMatches(query string) []string {
	a := c.app
	if !a.pcCoreCtrl.remoteEnabled || len(a.pcCoreCtrl.remoteModels) == 0 {
		return nil
	}
	out := make([]string, 0, len(a.pcCoreCtrl.remoteModels))
	for _, name := range a.pcCoreCtrl.remoteModels {
		if query == "" || strings.Contains(strings.ToLower(name), query) {
			out = append(out, name)
		}
	}
	return out
}

func (c *writerController) remoteCoreModelsList(provider *models.ProviderSetting, matched []string) {
	c.modelGroupList("本地 Core", provider, matched)
}

func (c *writerController) modelRow(provider *models.ProviderSetting, name string) {
	a := c.app
	active := provider.ID == a.settings.ActiveProviderID && name == provider.ResolvedModel()
	favorite := slices.Contains(a.settings.FavoriteModelIDs, name)
	ui.Row().Style(style.Width(style.Fill), style.Height(28), style.Align(style.Center), style.Gap(1)).Children(func() {
		glyph := iconModelStar
		starLabel := "收藏 " + name
		if favorite {
			glyph = iconModelStarFilled
			starLabel = "取消收藏 " + name
		}
		star := kit.GhostIconButton(glyph, starLabel, 24, RadiusTight, 14)
		star.OnClick(func() {
			c.toggleFavoriteModel(name)
		})
		row := kit.Clickable().Label(name).Style(
			style.Grow(1),
			style.Height(28),
			style.Padding(0, Space2),
			style.Radius(RadiusTight),
			motionHover,
			kit.HoverBg(),
		)
		row.Children(func() {
			ui.Text(name).Style(
				style.FontSize(TypeSmallSize),
				style.MaxLines(1),
				style.Grow(1),
				kit.TextInk(),
			)
			if active {
				ui.Text("当前").Style(
					style.FontSize(TypeMicroSize),
					kit.TextMuted(),
				)
			}
		})
		row.OnClick(func() {
			a.settings.ActiveProviderID = provider.ID
			provider.Model = name
			// Keep the panel open: the reasoning rows below belong to the model
			// that was just picked, and closing would hide the change.
			a.scheduleSettingsSave()
			c.bumpComposerPill()
			bumpRevSignal(a, &c.writerControlsRev)
		})
	})
}

func favoriteModelSet(settings models.AppSettings) map[string]struct{} {
	set := make(map[string]struct{}, len(settings.FavoriteModelIDs))
	for _, id := range settings.FavoriteModelIDs {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			set[trimmed] = struct{}{}
		}
	}
	return set
}

func (c *writerController) toggleFavoriteModel(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	a := c.app
	favorites := slices.Clone(a.settings.FavoriteModelIDs)
	if index := slices.Index(favorites, name); index >= 0 {
		favorites = slices.Delete(favorites, index, index+1)
	} else {
		favorites = append(favorites, name)
	}
	a.settings.FavoriteModelIDs = favorites
	a.scheduleSettingsSave()
	bumpRevSignal(a, &c.writerControlsRev)
}

// thinkingRow is the reasoning strength slider: one stop per level the active
// provider accepts, from off through max. The name at the right is the exact
// effort being sent, so a level this model does not know is never shown as
// selected.
func (c *writerController) thinkingRow(provider *models.ProviderSetting) {
	a := c.app
	if provider == nil {
		return
	}
	ctx := ui.Current()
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
				kit.TextMuted(),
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
				kit.DeskStyle(ctx, func(p palette) style.Attr {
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
			kit.TextMuted(),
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
			c.bumpComposerPill()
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
				p := deskPalette(ctx.Theme())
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

func (c *writerController) temperatureRow(provider *models.ProviderSetting) {
	a := c.app
	sig := ui.NewSignal(provider.Temperature)
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
		ui.Text("温度").Style(
			style.FontSize(TypeMicroSize),
			style.Width(28),
			kit.TextMuted(),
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
			kit.TextMuted(),
		)
	})
}

// outputTokenStops are the binary output caps the slider snaps to, so every
// stop reads as a whole K (2K, 4K, 8K … 128K).
var outputTokenStops = []int{2048, 4096, 8192, 16384, 32768, 65536, 131072}

func (c *writerController) outputRow(provider *models.ProviderSetting) {
	a := c.app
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
			kit.TextMuted(),
		)
		ui.Column().Style(style.Grow(1)).Children(func() {
			kit.SliderSignal(sig, kit.SliderOptions{
				Lo: 0, Hi: float64(len(outputTokenStops) - 1), Step: 1, Height: 36, TrackHeight: 2, Ticks: true,
			}, func() {
				next := max(0, min(int(sig.Peek()+0.5), len(outputTokenStops)-1))
				if next != index {
					provider.MaxTokens = outputTokenStops[next]
					a.scheduleSettingsSave()
				}
			})
		})
		ui.Text(func() string {
			return formatOutputTokens(outputTokenStops[max(0, min(int(sig.Get()+0.5), len(outputTokenStops)-1))])
		}).Style(
			style.FontSize(TypeMicroSize),
			style.Width(52),
			style.TextAlign(style.End),
			style.FontFeatures("tnum"),
			kit.TextMuted(),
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

// formatOutputTokens reads the cap in binary K, matching the slider stops.
func formatOutputTokens(n int) string {
	return fmt.Sprintf("%dK", n/1024)
}
