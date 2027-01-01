package models

import (
	"net/url"
	"slices"
	"strings"
)

// APICredentialProfile is one named API key belonging to a single provider.
// The secret lives in the OS credential store under the profile id, never in
// settings or archives.
type APICredentialProfile struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	ProviderID    string `json:"providerId,omitempty"`
	EnabledInPool bool   `json:"enabledInPool,omitempty"`
}

// ProviderSetting is one configured provider. The API key is kept apart in
// the OS credential store.
type ProviderSetting struct {
	ID                string                  `json:"id"`
	Kind              ProviderKind            `json:"kind"`
	BaseURL           string                  `json:"baseURL"`
	Model             string                  `json:"model"`
	Temperature       float64                 `json:"temperature"`
	MaxTokens         int                     `json:"maxTokens"`
	Stream            bool                    `json:"stream"`
	Enabled           bool                    `json:"enabled"`
	CredentialID      string                  `json:"credentialId,omitempty"`
	Thinking          *bool                   `json:"thinking,omitempty"`
	ThinkingLevel     *ThinkingLevel          `json:"thinkingLevel,omitempty"`
	ReasoningOffStyle *ReasoningOffStyle      `json:"reasoningOffStyle,omitempty"`
	Preset            *OpenAICompatiblePreset `json:"preset,omitempty"`
	WireProtocol      *OpenAIWireProtocol     `json:"wireProtocol,omitempty"`

	// ReasoningCaps is the model's published reasoning metadata, filled after a
	// provider model list refresh. It is transient and never persisted.
	ReasoningCaps *ReasoningCapability `json:"-"`
}

// NewProviderSetting creates a provider with the desktop defaults.
func NewProviderSetting(kind ProviderKind) ProviderSetting {
	return ProviderSetting{
		ID:          NewID(),
		Kind:        kind,
		BaseURL:     kind.DefaultBaseURL(),
		Model:       kind.DefaultModel(),
		Temperature: 0.2,
		MaxTokens:   32768,
		Stream:      true,
		Enabled:     true,
	}
}

// ResolvedPreset returns the OpenAI-compatible preset in effect.
func (p ProviderSetting) ResolvedPreset() *OpenAICompatiblePreset {
	switch p.Kind {
	case ProviderOpenAICompatible:
		if p.Preset != nil {
			return p.Preset
		}
		return new(MatchPreset(p.BaseURLForDisplay()))
	case ProviderOpenCodeGo:
		return new(PresetOpenCodeGo)
	default:
		return nil
	}
}

// EffectiveWireProtocol returns the active wire protocol for providers that
// support multiple protocols (DeepSeek and OpenAI-compatible gateways).
func (p ProviderSetting) EffectiveWireProtocol() OpenAIWireProtocol {
	if (p.Kind != ProviderOpenAICompatible && p.Kind != ProviderDeepSeek) || p.WireProtocol == nil {
		return WireChatCompletions
	}
	return *p.WireProtocol
}

// DisplayTitle is the provider name shown in lists.
func (p ProviderSetting) DisplayTitle() string {
	if p.Kind == ProviderOpenAICompatible {
		if preset := p.ResolvedPreset(); preset != nil && *preset != PresetCustom {
			return preset.Title()
		}
	}
	return p.Kind.DisplayName()
}

// normalizePresetURL migrates saved provider addresses when switching between
// OpenAI-compatible and Anthropic Messages endpoints, and repairs legacy
// Command Code base URLs. Custom addresses edited by the author are left alone.
func (p *ProviderSetting) normalizePresetURL() {
	current := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	if current == "" {
		return
	}
	proto := p.EffectiveWireProtocol()
	if p.Kind == ProviderDeepSeek {
		p.normalizeDeepSeekPresetURL(current, proto)
		return
	}
	if p.Kind != ProviderOpenAICompatible {
		return
	}
	p.normalizeOpenAICompatiblePresetURL(current, proto)
}

func (p *ProviderSetting) normalizeDeepSeekPresetURL(current string, proto OpenAIWireProtocol) {
	def := strings.TrimRight(ProviderDeepSeek.DefaultBaseURL(), "/")
	alt := def + "/anthropic"
	if proto == WireAnthropicMessages && strings.EqualFold(current, def) {
		p.BaseURL = alt
	} else if proto != WireAnthropicMessages && strings.EqualFold(current, alt) {
		p.BaseURL = def
	}
}

func (p *ProviderSetting) normalizeOpenAICompatiblePresetURL(current string, proto OpenAIWireProtocol) {
	for _, preset := range AllOpenAICompatiblePresets() {
		alt := strings.TrimRight(preset.AnthropicBaseURL(), "/")
		if alt == "" {
			continue
		}
		def := strings.TrimRight(preset.DefaultBaseURL(), "/")
		if proto == WireAnthropicMessages && strings.EqualFold(current, def) {
			p.BaseURL = preset.AnthropicBaseURL()
			return
		}
		if proto != WireAnthropicMessages && strings.EqualFold(current, alt) {
			p.BaseURL = preset.DefaultBaseURL()
			return
		}
	}
}

// SupportedThinkingLevels returns the reasoning levels the provider's protocol,
// preset and model accept, in slider order. A published capability wins; the
// rest are the documented efforts of each protocol family.
func (p ProviderSetting) SupportedThinkingLevels() []ThinkingLevel {
	if p.ReasoningCaps != nil {
		return publishedThinkingLevels(p.ReasoningCaps)
	}
	if levels, ok := p.familyThinkingLevels(); ok {
		return levels
	}
	return p.modelPresetThinkingLevels()
}

func publishedThinkingLevels(caps *ReasoningCapability) []ThinkingLevel {
	efforts := make([]ThinkingLevel, 0, len(caps.Supported)+1)
	if !caps.Mandatory {
		efforts = append(efforts, ThinkingOff)
	}
	efforts = append(efforts, slices.DeleteFunc(slices.Clone(caps.Supported), func(level ThinkingLevel) bool {
		return level == ThinkingOff
	})...)
	// A model that publishes no on-level accepts the gateway efforts; a
	// mandatory one cannot be switched off, an optional one keeps off.
	// Returning a single stop would leave the slider dead and invisible.
	if len(efforts) <= 1 && !caps.Mandatory || len(efforts) == 0 {
		ladder := ThinkingLadder()
		if caps.Mandatory {
			ladder = ladder[1:]
		}
		return ladder
	}
	return orderThinkingLevels(efforts)
}

func (p ProviderSetting) familyThinkingLevels() ([]ThinkingLevel, bool) {
	switch {
	case p.Kind == ProviderAnthropic:
		return []ThinkingLevel{
			ThinkingOff, ThinkingLow, ThinkingMedium, ThinkingHigh, ThinkingXHigh, ThinkingMax,
		}, true
	case p.Kind == ProviderOpenAICompatible && p.EffectiveWireProtocol() == WireAnthropicMessages:
		return []ThinkingLevel{ThinkingOff, ThinkingLow, ThinkingHigh, ThinkingMax}, true
	case p.Kind == ProviderOpenRouter:
		return ThinkingLadder(), true
	case p.Kind == ProviderGemini:
		return geminiThinkingLevels(p.ResolvedModel()), true
	case p.Kind == ProviderDeepSeek || p.IsDeepSeek():
		return []ThinkingLevel{ThinkingOff, ThinkingLow, ThinkingHigh, ThinkingMax}, true
	}
	return nil, false
}

func (p ProviderSetting) modelPresetThinkingLevels() []ThinkingLevel {
	lower := strings.ToLower(p.ResolvedModel())
	switch {
	case strings.Contains(lower, "deepseek"):
		return []ThinkingLevel{ThinkingOff, ThinkingLow, ThinkingHigh, ThinkingMax}
	case strings.Contains(lower, "glm"), strings.Contains(lower, "kimi"),
		strings.Contains(lower, "moonshot"):
		return []ThinkingLevel{ThinkingOff, ThinkingHigh}
	}
	if preset := p.ResolvedPreset(); preset != nil {
		switch *preset {
		case PresetOpenAI:
			return []ThinkingLevel{ThinkingOff, ThinkingMinimal, ThinkingLow, ThinkingMedium, ThinkingHigh}
		case PresetGrok:
			return []ThinkingLevel{ThinkingOff, ThinkingLow, ThinkingHigh}
		case PresetKimi, PresetZai, PresetQwen, PresetMiniMax, PresetHunyuan, PresetOllamaCloud:
			return []ThinkingLevel{ThinkingOff, ThinkingHigh}
		default:
		}
	}
	return []ThinkingLevel{ThinkingOff, ThinkingLow, ThinkingHigh}
}

// ClampThinkingLevel moves level to the nearest one this provider accepts.
func (p ProviderSetting) ClampThinkingLevel(level ThinkingLevel) ThinkingLevel {
	return ClampThinkingLevel(level, p.SupportedThinkingLevels())
}

// geminiThinkingLevels is the thinking_level set Google documents per Gemini
// generation. Gemini 3 and 4 always think, so they have no off step.
func geminiThinkingLevels(model string) []ThinkingLevel {
	name := strings.ToLower(model)
	switch {
	case strings.Contains(name, "gemini-4"):
		if strings.Contains(name, "neon") || strings.Contains(name, "hydrogen") {
			return []ThinkingLevel{ThinkingLow, ThinkingMedium, ThinkingHigh, ThinkingXHigh}
		}
		return []ThinkingLevel{ThinkingLow, ThinkingMedium, ThinkingHigh}
	case strings.Contains(name, "gemini-3.8"):
		return []ThinkingLevel{ThinkingLow, ThinkingMedium, ThinkingHigh}
	case strings.Contains(name, "gemini-3.6"),
		strings.Contains(name, "gemini-3.5-flash-lite"),
		strings.Contains(name, "gemini-3.1-flash-lite"):
		return []ThinkingLevel{ThinkingMinimal, ThinkingLow, ThinkingMedium, ThinkingHigh}
	case strings.Contains(name, "gemini-3.1-pro"):
		return []ThinkingLevel{ThinkingLow, ThinkingMedium, ThinkingHigh}
	case strings.Contains(name, "gemini-3-pro"):
		return []ThinkingLevel{ThinkingLow, ThinkingHigh}
	default:
		return []ThinkingLevel{ThinkingOff, ThinkingLow, ThinkingMedium, ThinkingHigh}
	}
}

// orderThinkingLevels sorts levels from least to most reasoning and drops
// duplicates, so a slider's steps follow one fixed direction.
func orderThinkingLevels(levels []ThinkingLevel) []ThinkingLevel {
	sorted := make([]ThinkingLevel, 0, len(levels))
	for _, candidate := range ThinkingLadder() {
		if slices.Contains(levels, candidate) {
			sorted = append(sorted, candidate)
		}
	}
	return sorted
}

// EffectiveThinkingLevel resolves the thinking switch and level.
func (p ProviderSetting) EffectiveThinkingLevel() ThinkingLevel {
	if p.ThinkingLevel != nil {
		return *p.ThinkingLevel
	}
	if p.Thinking != nil && *p.Thinking {
		return ThinkingHigh
	}
	return ThinkingOff
}

// BaseURLForDisplay falls back to the kind default.
func (p ProviderSetting) BaseURLForDisplay() string {
	if p.BaseURL == "" {
		return p.Kind.DefaultBaseURL()
	}
	return p.BaseURL
}

// ResolvedModel is the model name actually sent.
func (p ProviderSetting) ResolvedModel() string {
	model := strings.TrimSpace(p.Model)
	if model != "" {
		return model
	}
	return ModelCatalog{}.LatestFor(p.Kind)
}

// IsDeepSeek checks the request host, as the original app does.
func (p ProviderSetting) IsDeepSeek() bool {
	parsed, err := url.Parse(strings.TrimSpace(p.BaseURLForDisplay()))
	if err != nil || parsed.Host == "" {
		return false
	}
	return strings.EqualFold(parsed.Host, "api.deepseek.com")
}

// IsOpenCode reports whether this provider targets OpenCode.
func (p ProviderSetting) IsOpenCode() bool {
	return p.Kind == ProviderOpenCodeGo || strings.Contains(strings.ToLower(p.BaseURLForDisplay()), "opencode.ai")
}

// EffectiveReasoningOffStyle picks the disable-reasoning field.
func (p ProviderSetting) EffectiveReasoningOffStyle() ReasoningOffStyle {
	if p.ReasoningOffStyle != nil {
		return *p.ReasoningOffStyle
	}
	if p.Kind == ProviderDeepSeek || p.IsDeepSeek() {
		return ReasoningThinkingDisabled
	}
	if p.IsOpenCode() {
		// OpenCode and the OpenAI-style gateways take the effort spelling.
		return ReasoningEffortNone
	}
	if p.Kind == ProviderOpenRouter {
		// OpenRouter's unified field is the reasoning object; enabled=false is
		// its documented way to switch reasoning off.
		return ReasoningDisabled
	}
	lower := strings.ToLower(p.ResolvedModel())
	switch {
	case strings.Contains(lower, "deepseek"), strings.Contains(lower, "glm"),
		strings.Contains(lower, "kimi"), strings.Contains(lower, "moonshot"):
		return ReasoningThinkingDisabled
	case strings.Contains(lower, "qwen"):
		return ReasoningEnableThinkingFalse
	case strings.Contains(lower, "gpt-"), strings.Contains(lower, "grok"):
		return ReasoningEffortNone
	}
	if preset := p.ResolvedPreset(); preset != nil {
		return preset.DefaultReasoningOffStyle()
	}
	return ReasoningNone
}
