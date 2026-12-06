package models

import "testing"

func TestNormalizePresetURL(t *testing.T) {
	anth := WireAnthropicMessages
	chat := WireChatCompletions
	custom := PresetZai

	s := NewSettings()
	s.Providers = []ProviderSetting{
		{
			ID:           "p1",
			Kind:         ProviderOpenAICompatible,
			Preset:       &custom,
			WireProtocol: &anth,
			BaseURL:      "https://open.bigmodel.cn/api/paas/v4",
		},
		{
			ID:           "p2",
			Kind:         ProviderOpenAICompatible,
			Preset:       &custom,
			WireProtocol: &chat,
			BaseURL:      "https://open.bigmodel.cn/api/anthropic",
		},
		{
			ID:           "p3",
			Kind:         ProviderOpenAICompatible,
			Preset:       &custom,
			WireProtocol: &anth,
			BaseURL:      "https://proxy.example.com/custom",
		},
	}
	s.Normalize()

	if got := s.Providers[0].BaseURL; got != "https://open.bigmodel.cn/api/anthropic" {
		t.Errorf("p1 BaseURL = %q", got)
	}
	if got := s.Providers[1].BaseURL; got != "https://open.bigmodel.cn/api/paas/v4" {
		t.Errorf("p2 BaseURL = %q", got)
	}
	if got := s.Providers[2].BaseURL; got != "https://proxy.example.com/custom" {
		t.Errorf("p3 BaseURL = %q", got)
	}
}
