package models

import (
	"slices"
	"testing"
)

func TestThinkingLadderRanksIncrease(t *testing.T) {
	ladder := ThinkingLadder()
	if len(ladder) != 7 || ladder[0] != ThinkingOff || ladder[len(ladder)-1] != ThinkingMax {
		t.Fatalf("ladder = %v", ladder)
	}
	for i := 1; i < len(ladder); i++ {
		if ladder[i-1].Rank() >= ladder[i].Rank() {
			t.Fatalf("%q does not rank below %q", ladder[i-1], ladder[i])
		}
	}
	for _, name := range []string{"none", "off", " minimal ", "LOW", "medium", "high", "xhigh", "max"} {
		if _, ok := ParseThinkingLevel(name); !ok {
			t.Fatalf("ParseThinkingLevel(%q) failed", name)
		}
	}
	if _, ok := ParseThinkingLevel("ultra"); ok {
		t.Fatal("ParseThinkingLevel accepted an unknown effort")
	}
	if level, _ := ParseThinkingLevel("none"); level != ThinkingOff {
		t.Fatalf("none parsed as %q", level)
	}
}

func TestSupportedThinkingLevelsFollowTheProvider(t *testing.T) {
	preset := func(p OpenAICompatiblePreset) ProviderSetting {
		provider := NewProviderSetting(ProviderOpenAICompatible)
		provider.Preset = &p
		return provider
	}
	gemini := func(model string) ProviderSetting {
		provider := NewProviderSetting(ProviderGemini)
		provider.Model = model
		return provider
	}
	cases := []struct {
		name     string
		provider ProviderSetting
		want     []ThinkingLevel
	}{
		{
			"deepseek", NewProviderSetting(ProviderDeepSeek),
			[]ThinkingLevel{ThinkingOff, ThinkingLow, ThinkingHigh, ThinkingMax},
		},
		{"openrouter falls back to the gateway ladder", NewProviderSetting(ProviderOpenRouter), ThinkingLadder()},
		{
			"anthropic", NewProviderSetting(ProviderAnthropic),
			[]ThinkingLevel{ThinkingOff, ThinkingLow, ThinkingMedium, ThinkingHigh, ThinkingXHigh, ThinkingMax},
		},
		{
			"gemini 4 carbon", gemini("gemini-4-carbon"),
			[]ThinkingLevel{ThinkingLow, ThinkingMedium, ThinkingHigh},
		},
		{
			"gemini 4 neon", gemini("gemini-4-neon"),
			[]ThinkingLevel{ThinkingLow, ThinkingMedium, ThinkingHigh, ThinkingXHigh},
		},
		{
			"gemini 3.8", gemini("gemini-3.8-flash"),
			[]ThinkingLevel{ThinkingLow, ThinkingMedium, ThinkingHigh},
		},
		{"qwen", preset(PresetQwen), []ThinkingLevel{ThinkingOff, ThinkingHigh}},
		{
			"openai", preset(PresetOpenAI),
			[]ThinkingLevel{ThinkingOff, ThinkingMinimal, ThinkingLow, ThinkingMedium, ThinkingHigh},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.provider.SupportedThinkingLevels(); !slices.Equal(got, tc.want) {
				t.Fatalf("levels = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPublishedReasoningCapabilityOverridesTheLadder(t *testing.T) {
	provider := NewProviderSetting(ProviderOpenRouter)
	provider.ReasoningCaps = &ReasoningCapability{
		Mandatory: true,
		Supported: []ThinkingLevel{ThinkingHigh, ThinkingLow, ThinkingMax},
	}
	want := []ThinkingLevel{ThinkingLow, ThinkingHigh, ThinkingMax}
	if got := provider.SupportedThinkingLevels(); !slices.Equal(got, want) {
		t.Fatalf("mandatory levels = %v, want %v", got, want)
	}

	provider.ReasoningCaps = &ReasoningCapability{
		Supported: []ThinkingLevel{ThinkingOff, ThinkingMinimal, ThinkingHigh},
	}
	want = []ThinkingLevel{ThinkingOff, ThinkingMinimal, ThinkingHigh}
	if got := provider.SupportedThinkingLevels(); !slices.Equal(got, want) {
		t.Fatalf("optional levels = %v, want %v", got, want)
	}

	provider.ReasoningCaps = &ReasoningCapability{Mandatory: true}
	want = []ThinkingLevel{ThinkingMinimal, ThinkingLow, ThinkingMedium, ThinkingHigh, ThinkingXHigh, ThinkingMax}
	if got := provider.SupportedThinkingLevels(); !slices.Equal(got, want) {
		t.Fatalf("bare mandatory levels = %v, want %v", got, want)
	}

	// An optional model that publishes no on-level must still offer the full
	// ladder; a single off stop leaves the slider with one dead position.
	for _, caps := range []*ReasoningCapability{
		{},
		{Supported: []ThinkingLevel{ThinkingOff}},
	} {
		provider.ReasoningCaps = caps
		if got := provider.SupportedThinkingLevels(); !slices.Equal(got, ThinkingLadder()) {
			t.Fatalf("caps %+v levels = %v, want the ladder", caps, got)
		}
	}
}

func TestClampThinkingLevelKeepsOffAndTheNearestStep(t *testing.T) {
	allowed := []ThinkingLevel{ThinkingOff, ThinkingLow, ThinkingHigh}
	if got := ClampThinkingLevel(ThinkingOff, allowed); got != ThinkingOff {
		t.Fatalf("off clamped to %q", got)
	}
	if got := ClampThinkingLevel(ThinkingMax, allowed); got != ThinkingHigh {
		t.Fatalf("max clamped to %q", got)
	}
	if got := ClampThinkingLevel(ThinkingMedium, allowed); got != ThinkingLow {
		t.Fatalf("medium clamped to %q", got)
	}
	if got := ClampThinkingLevel(ThinkingXHigh, []ThinkingLevel{ThinkingOff}); got != ThinkingOff {
		t.Fatalf("a ladder without on-levels returned %q", got)
	}
}

func TestClampThinkingLevelClampsOffForMandatoryModels(t *testing.T) {
	mandatory := []ThinkingLevel{ThinkingHigh, ThinkingMinimal, ThinkingLow}
	if got := ClampThinkingLevel(ThinkingOff, mandatory); got != ThinkingMinimal {
		t.Fatalf("off clamped for mandatory model = %q, want %q", got, ThinkingMinimal)
	}
	gemini3Pro := []ThinkingLevel{ThinkingLow, ThinkingHigh}
	if got := ClampThinkingLevel(ThinkingOff, gemini3Pro); got != ThinkingLow {
		t.Fatalf("off clamped for gemini3Pro = %q, want %q", got, ThinkingLow)
	}
}

func TestProviderDeepSeekEffectiveReasoningOffStyle(t *testing.T) {
	p := ProviderSetting{
		Kind:    ProviderDeepSeek,
		BaseURL: "https://proxy.example.com/v1",
		Model:   "custom-model",
	}
	if got := p.EffectiveReasoningOffStyle(); got != ReasoningThinkingDisabled {
		t.Fatalf("EffectiveReasoningOffStyle = %q, want %q", got, ReasoningThinkingDisabled)
	}
}
