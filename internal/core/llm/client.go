package llm

import "frthink/internal/core/models"

// NewClient picks the protocol implementation for a provider.
func NewClient(baseURL, apiKey string, provider models.ProviderSetting, onUsage func(int)) Client {
	switch provider.Kind {
	case models.ProviderAnthropic:
		return NewAnthropic(baseURL, apiKey, provider, onUsage)
	case models.ProviderGemini:
		return NewGemini(baseURL, apiKey, provider, onUsage)
	case models.ProviderOpenAICompatible:
		switch provider.EffectiveWireProtocol() {
		case models.WireResponses:
			return NewOpenAIResponses(baseURL, apiKey, provider, onUsage)
		case models.WireAnthropicMessages:
			return NewAnthropic(baseURL, apiKey, provider, onUsage)
		default:
			return NewOpenAI(baseURL, apiKey, provider, onUsage)
		}
	default:
		return NewOpenAI(baseURL, apiKey, provider, onUsage)
	}
}
