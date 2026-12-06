package models

import (
	"net/url"
	"strings"
)

// ProviderKind is one LLM protocol family.
type ProviderKind string

const (
	ProviderDeepSeek         ProviderKind = "DEEPSEEK"
	ProviderOpenRouter       ProviderKind = "OPENROUTER"
	ProviderAnthropic        ProviderKind = "ANTHROPIC"
	ProviderGemini           ProviderKind = "GEMINI"
	ProviderOpenAICompatible ProviderKind = "OPENAI_COMPATIBLE"
	ProviderOpenCodeGo       ProviderKind = "OPENCODE_GO"
)

// SelectableProviderKinds are offered when adding a provider.
func SelectableProviderKinds() []ProviderKind {
	return []ProviderKind{
		ProviderDeepSeek,
		ProviderOpenRouter,
		ProviderAnthropic,
		ProviderGemini,
		ProviderOpenAICompatible,
	}
}

// DisplayName is the label shown in settings.
func (k ProviderKind) DisplayName() string {
	switch k {
	case ProviderDeepSeek:
		return "DeepSeek"
	case ProviderOpenRouter:
		return "OpenRouter"
	case ProviderAnthropic:
		return "Claude"
	case ProviderGemini:
		return "Gemini"
	case ProviderOpenAICompatible, ProviderOpenCodeGo:
		return "自定义服务商"
	default:
		return string(k)
	}
}

// DefaultBaseURL is the address used for a new provider of this kind.
func (k ProviderKind) DefaultBaseURL() string {
	switch k {
	case ProviderDeepSeek:
		return "https://api.deepseek.com"
	case ProviderOpenRouter:
		return "https://openrouter.ai/api/v1"
	case ProviderAnthropic:
		return "https://api.anthropic.com"
	case ProviderGemini:
		return "https://generativelanguage.googleapis.com"
	case ProviderOpenCodeGo:
		return "https://opencode.ai/zen/go/v1"
	default:
		return ""
	}
}

// DefaultModel is the latest model in the catalog for this kind.
func (k ProviderKind) DefaultModel() string { return ModelCatalog{}.LatestFor(k) }

// OpenAICompatiblePreset is an explicit OpenAI-compatible provider preset.
type OpenAICompatiblePreset string

const (
	PresetCustom      OpenAICompatiblePreset = "custom"
	PresetOpenAI      OpenAICompatiblePreset = "openAI"
	PresetKimi        OpenAICompatiblePreset = "kimi"
	PresetZai         OpenAICompatiblePreset = "zai"
	PresetQwen        OpenAICompatiblePreset = "qwen"
	PresetMiniMax     OpenAICompatiblePreset = "miniMax"
	PresetHunyuan     OpenAICompatiblePreset = "hunyuan"
	PresetGrok        OpenAICompatiblePreset = "grok"
	PresetOllamaCloud OpenAICompatiblePreset = "ollamaCloud"
	PresetOpenCodeGo  OpenAICompatiblePreset = "openCodeGo"
	PresetCommandCode OpenAICompatiblePreset = "commandCode"
	PresetOpenDesign  OpenAICompatiblePreset = "openDesign"
)

// AllOpenAICompatiblePresets lists every preset, in settings order.
func AllOpenAICompatiblePresets() []OpenAICompatiblePreset {
	return []OpenAICompatiblePreset{
		PresetCustom, PresetOpenAI, PresetKimi, PresetZai, PresetQwen,
		PresetMiniMax, PresetHunyuan, PresetGrok, PresetOllamaCloud,
		PresetOpenCodeGo, PresetCommandCode, PresetOpenDesign,
	}
}

// SupportsWireProtocol reports whether the preset offers an endpoint for proto.
func (p OpenAICompatiblePreset) SupportsWireProtocol(proto OpenAIWireProtocol) bool {
	if p == PresetCustom {
		return true
	}
	switch proto {
	case WireChatCompletions:
		return true
	case WireResponses:
		switch p {
		case PresetOpenAI, PresetGrok, PresetOpenCodeGo, PresetCommandCode, PresetOpenDesign:
			return true
		default:
			return false
		}
	case WireAnthropicMessages:
		switch p {
		case PresetKimi, PresetZai, PresetQwen, PresetMiniMax, PresetOllamaCloud, PresetOpenCodeGo, PresetCommandCode, PresetOpenDesign:
			return true
		default:
			return false
		}
	default:
		return true
	}
}

// OpenAICompatiblePresetsFor lists the presets that support proto, in settings order.
func OpenAICompatiblePresetsFor(proto OpenAIWireProtocol) []OpenAICompatiblePreset {
	all := AllOpenAICompatiblePresets()
	out := make([]OpenAICompatiblePreset, 0, len(all))
	for _, p := range all {
		if p.SupportsWireProtocol(proto) {
			out = append(out, p)
		}
	}
	return out
}

// Title is the preset's display name.
func (p OpenAICompatiblePreset) Title() string {
	switch p {
	case PresetCustom:
		return "自定义"
	case PresetOpenAI:
		return "OpenAI"
	case PresetKimi:
		return "Kimi（Moonshot）"
	case PresetZai:
		return "智谱 Z.ai"
	case PresetQwen:
		return "通义千问（DashScope）"
	case PresetMiniMax:
		return "MiniMax"
	case PresetHunyuan:
		return "腾讯混元"
	case PresetGrok:
		return "Grok（xAI）"
	case PresetOllamaCloud:
		return "Ollama Cloud"
	case PresetOpenCodeGo:
		return "OpenCode Go"
	case PresetCommandCode:
		return "Command Code"
	case PresetOpenDesign:
		return "OpenDesign"
	default:
		return string(p)
	}
}

// DefaultBaseURL is the preset's endpoint.
func (p OpenAICompatiblePreset) DefaultBaseURL() string {
	switch p {
	case PresetOpenAI:
		return "https://api.openai.com/v1"
	case PresetKimi:
		return "https://api.moonshot.cn/v1"
	case PresetZai:
		return "https://open.bigmodel.cn/api/paas/v4"
	case PresetQwen:
		return "https://dashscope.aliyuncs.com/compatible-mode/v1"
	case PresetMiniMax:
		return "https://api.minimaxi.com/v1"
	case PresetHunyuan:
		return "https://api.hunyuan.cloud.tencent.com/v1"
	case PresetGrok:
		return "https://api.x.ai/v1"
	case PresetOllamaCloud:
		return "https://ollama.com/v1"
	case PresetOpenCodeGo:
		return ProviderOpenCodeGo.DefaultBaseURL()
	case PresetCommandCode:
		return "https://api.commandcode.ai/provider/v1"
	case PresetOpenDesign:
		return "https://api.opendesign.ai/v1"
	default:
		return ""
	}
}

// AnthropicBaseURL is the preset's Anthropic Messages endpoint, for providers
// that serve that protocol beside the OpenAI-compatible one. The client appends
// /v1/messages, so these stop at the vendor's /anthropic prefix. It is empty
// when the preset has no such endpoint.
func (p OpenAICompatiblePreset) AnthropicBaseURL() string {
	switch p {
	case PresetKimi:
		return "https://api.moonshot.cn/anthropic"
	case PresetZai:
		return "https://open.bigmodel.cn/api/anthropic"
	case PresetQwen:
		return "https://dashscope.aliyuncs.com/apps/anthropic"
	case PresetMiniMax:
		return "https://api.minimaxi.com/anthropic"
	default:
		return ""
	}
}

// BaseURLFor is the preset's endpoint for a wire protocol: the Anthropic
// address under the Messages protocol where the vendor has one, otherwise the
// OpenAI-compatible address.
func (p OpenAICompatiblePreset) BaseURLFor(proto OpenAIWireProtocol) string {
	if proto == WireAnthropicMessages {
		if u := p.AnthropicBaseURL(); u != "" {
			return u
		}
	}
	return p.DefaultBaseURL()
}

// DefaultReasoningOffStyle is the field sent when thinking is off.
func (p OpenAICompatiblePreset) DefaultReasoningOffStyle() ReasoningOffStyle {
	switch p {
	case PresetZai, PresetKimi:
		return ReasoningThinkingDisabled
	case PresetQwen:
		return ReasoningEnableThinkingFalse
	case PresetOpenAI, PresetGrok, PresetOpenCodeGo:
		return ReasoningEffortNone
	default:
		return ReasoningNone
	}
}

// MatchPreset infers the preset from a base URL.
func MatchPreset(baseURL string) OpenAICompatiblePreset {
	trimmed := strings.ToLower(strings.TrimSpace(baseURL))
	if trimmed == "" {
		return PresetCustom
	}
	host := trimmed
	if parsed, err := url.Parse(trimmed); err == nil && parsed.Host != "" {
		host = strings.ToLower(parsed.Host)
	}
	for _, preset := range AllOpenAICompatiblePresets() {
		if preset == PresetCustom {
			continue
		}
		presetHost := ""
		if parsed, err := url.Parse(preset.DefaultBaseURL()); err == nil {
			presetHost = strings.ToLower(parsed.Host)
		}
		if presetHost != "" && (host == presetHost || strings.Contains(host, presetHost)) {
			return preset
		}
	}
	return PresetCustom
}

// OpenAIWireProtocol selects the underlying wire protocol for custom providers.
type OpenAIWireProtocol string

const (
	WireChatCompletions   OpenAIWireProtocol = "chatCompletions"
	WireResponses         OpenAIWireProtocol = "responses"
	WireAnthropicMessages OpenAIWireProtocol = "anthropicMessages"
)

// AllOpenAIWireProtocols lists the supported protocols in settings order.
func AllOpenAIWireProtocols() []OpenAIWireProtocol {
	return []OpenAIWireProtocol{WireChatCompletions, WireResponses, WireAnthropicMessages}
}

// Title is the display label for the wire protocol picker.
func (p OpenAIWireProtocol) Title() string {
	switch p {
	case WireResponses:
		return "Responses API（/responses）"
	case WireAnthropicMessages:
		return "Anthropic Messages（/v1/messages）"
	default:
		return "Chat Completions（默认）"
	}
}

// ThinkingLevel is the reasoning effort.
type ThinkingLevel string

const (
	ThinkingOff  ThinkingLevel = "off"
	ThinkingLow  ThinkingLevel = "low"
	ThinkingHigh ThinkingLevel = "high"
	ThinkingMax  ThinkingLevel = "max"
)

// Rank orders the levels.
func (l ThinkingLevel) Rank() int {
	switch l {
	case ThinkingLow:
		return 1
	case ThinkingHigh:
		return 2
	case ThinkingMax:
		return 3
	default:
		return 0
	}
}

// DisplayName is the label shown in settings.
func (l ThinkingLevel) DisplayName() string {
	switch l {
	case ThinkingLow:
		return "低"
	case ThinkingHigh:
		return "高"
	case ThinkingMax:
		return "最高"
	default:
		return "关闭"
	}
}

// ReasoningContextPolicy controls how historical thinking is replayed.
type ReasoningContextPolicy string

const (
	ReasoningContextNone      ReasoningContextPolicy = "none"
	ReasoningContextRecentTwo ReasoningContextPolicy = "recentTwo"
	ReasoningContextAll       ReasoningContextPolicy = "all"
)

// ReasoningOffStyle is the field used to disable reasoning.
type ReasoningOffStyle string

const (
	ReasoningNone                ReasoningOffStyle = "none"
	ReasoningEffortNone          ReasoningOffStyle = "reasoningEffortNone"
	ReasoningThinkingDisabled    ReasoningOffStyle = "thinkingDisabled"
	ReasoningDisabled            ReasoningOffStyle = "reasoningDisabled"
	ReasoningEnableThinkingFalse ReasoningOffStyle = "enableThinkingFalse"
)

// DisplayName is the label shown in settings.
func (s ReasoningOffStyle) DisplayName() string {
	switch s {
	case ReasoningEffortNone:
		return "reasoning_effort = none"
	case ReasoningThinkingDisabled:
		return "thinking.type = disabled"
	case ReasoningDisabled:
		return "reasoning.enabled = false"
	case ReasoningEnableThinkingFalse:
		return "enable_thinking = false"
	default:
		return "不发送（默认）"
	}
}
