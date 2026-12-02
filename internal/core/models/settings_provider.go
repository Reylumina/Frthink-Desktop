package models

import (
	"net/url"
	"strings"
)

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
	Thinking          *bool                   `json:"thinking,omitempty"`
	ThinkingLevel     *ThinkingLevel          `json:"thinkingLevel,omitempty"`
	ReasoningOffStyle *ReasoningOffStyle      `json:"reasoningOffStyle,omitempty"`
	Preset            *OpenAICompatiblePreset `json:"preset,omitempty"`
	WireProtocol      *OpenAIWireProtocol     `json:"wireProtocol,omitempty"`
}

// NewProviderSetting creates a provider with the iOS defaults.
func NewProviderSetting(kind ProviderKind) ProviderSetting {
	return ProviderSetting{
		ID:          NewID(),
		Kind:        kind,
		BaseURL:     kind.DefaultBaseURL(),
		Model:       kind.DefaultModel(),
		Temperature: 0.2,
		MaxTokens:   30000,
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
		preset := MatchPreset(p.BaseURLForDisplay())
		return &preset
	case ProviderOpenCodeGo:
		preset := PresetOpenCodeGo
		return &preset
	default:
		return nil
	}
}

// EffectiveWireProtocol returns the active wire protocol for custom providers.
func (p ProviderSetting) EffectiveWireProtocol() OpenAIWireProtocol {
	if p.Kind != ProviderOpenAICompatible || p.WireProtocol == nil {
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
	if p.IsDeepSeek() {
		return ReasoningThinkingDisabled
	}
	if p.IsOpenCode() || p.Kind == ProviderOpenRouter {
		return ReasoningEffortNone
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
