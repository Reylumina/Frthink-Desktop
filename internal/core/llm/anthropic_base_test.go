package llm

import (
	"testing"

	"frthink/internal/core/models"
)

func TestAnthropicBase(t *testing.T) {
	proto := models.WireAnthropicMessages
	chat := models.WireChatCompletions
	cases := []struct {
		name   string
		preset models.OpenAICompatiblePreset
		base   string
		wire   *models.OpenAIWireProtocol
		want   string
	}{
		{"zai openai address", models.PresetZai, "https://open.bigmodel.cn/api/paas/v4", &proto, "https://open.bigmodel.cn/api/anthropic"},
		{"kimi trailing slash", models.PresetKimi, "https://api.moonshot.cn/v1/", &proto, "https://api.moonshot.cn/anthropic"},
		{"minimax", models.PresetMiniMax, "https://api.minimaxi.com/v1", &proto, "https://api.minimaxi.com/anthropic"},
		{"qwen", models.PresetQwen, "https://dashscope.aliyuncs.com/compatible-mode/v1", &proto, "https://dashscope.aliyuncs.com/apps/anthropic"},
		{"edited address kept", models.PresetZai, "https://proxy.example.com/anthropic", &proto, "https://proxy.example.com/anthropic"},
		{"chat completions untouched", models.PresetZai, "https://open.bigmodel.cn/api/paas/v4", &chat, "https://open.bigmodel.cn/api/paas/v4"},
	}
	for _, tc := range cases {
		provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
		preset := tc.preset
		provider.Preset = &preset
		provider.WireProtocol = tc.wire
		provider.BaseURL = tc.base
		if got := anthropicBaseFor(tc.base, provider); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
	c := NewAnthropic("https://open.bigmodel.cn/api/paas/v4", "k", func() models.ProviderSetting {
		p := models.NewProviderSetting(models.ProviderOpenAICompatible)
		p.WireProtocol = &proto
		return p
	}(), nil)
	if got, err := c.endpoint("/messages"); err != nil || got != "https://open.bigmodel.cn/api/anthropic/v1/messages" {
		t.Errorf("endpoint = %q, %v", got, err)
	}
}

func TestMultiProtocolEndpoints(t *testing.T) {
	respProto := models.WireResponses
	anthProto := models.WireAnthropicMessages

	ds := models.NewProviderSetting(models.ProviderDeepSeek)
	ds.WireProtocol = &respProto
	dsResp, ok := NewClient(ds.BaseURLForDisplay(), "k", ds, nil).(*OpenAIResponses)
	if !ok {
		t.Fatalf("DeepSeek WireResponses client = %T, want *OpenAIResponses", NewClient(ds.BaseURLForDisplay(), "k", ds, nil))
	}
	if got, err := dsResp.endpoint("/responses"); err != nil || got != "https://api.deepseek.com/responses" {
		t.Fatalf("DeepSeek responses endpoint = %q, %v", got, err)
	}

	ds.WireProtocol = &anthProto
	dsAnth, ok := NewClient(ds.BaseURLForDisplay(), "k", ds, nil).(*Anthropic)
	if !ok {
		t.Fatalf("DeepSeek WireAnthropicMessages client = %T, want *Anthropic", NewClient(ds.BaseURLForDisplay(), "k", ds, nil))
	}
	if got, err := dsAnth.endpoint("/messages"); err != nil || got != "https://api.deepseek.com/anthropic/v1/messages" {
		t.Fatalf("DeepSeek anthropic endpoint = %q, %v", got, err)
	}

	cc := models.NewProviderSetting(models.ProviderOpenAICompatible)
	ccPreset := models.PresetCommandCode
	cc.Preset = &ccPreset
	cc.BaseURL = ccPreset.DefaultBaseURL()
	cc.WireProtocol = &respProto
	ccResp := NewClient(cc.BaseURLForDisplay(), "k", cc, nil).(*OpenAIResponses)
	if got, err := ccResp.endpoint("/responses"); err != nil || got != "https://api.commandcode.ai/provider/v1/responses" {
		t.Fatalf("Command Code responses endpoint = %q, %v", got, err)
	}
	cc.WireProtocol = &anthProto
	ccAnth := NewClient(cc.BaseURLForDisplay(), "k", cc, nil).(*Anthropic)
	if got, err := ccAnth.endpoint("/messages"); err != nil || got != "https://api.commandcode.ai/provider/v1/messages" {
		t.Fatalf("Command Code anthropic endpoint = %q, %v", got, err)
	}

	od := models.NewProviderSetting(models.ProviderOpenAICompatible)
	odPreset := models.PresetOpenDesign
	od.Preset = &odPreset
	od.BaseURL = odPreset.DefaultBaseURL()
	od.WireProtocol = &respProto
	odResp := NewClient(od.BaseURLForDisplay(), "k", od, nil).(*OpenAIResponses)
	if got, err := odResp.endpoint("/responses"); err != nil || got != "https://api.opendesign.ai/v1/responses" {
		t.Fatalf("OpenDesign responses endpoint = %q, %v", got, err)
	}
}
