package llm

import (
	"context"
	"encoding/json"
	"testing"

	"frthink/internal/core/models"
)

func TestAnthropicSendsAdaptiveThinking(t *testing.T) {
	level := models.ThinkingHigh
	provider := models.NewProviderSetting(models.ProviderAnthropic)
	provider.ThinkingLevel = &level
	client := NewAnthropic(provider.BaseURLForDisplay(), "test-key", provider, nil)

	body, err := client.requestBody(NewRequest("claude-opus-5-5", []models.LLMMessage{models.UserMessage("hi")}))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(body, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["temperature"]; ok {
		t.Fatal("temperature is removed in the current Messages API")
	}
	thinking, _ := fields["thinking"].(map[string]any)
	if thinking["type"] != "adaptive" || thinking["display"] != "summarized" {
		t.Fatalf("thinking = %+v", fields["thinking"])
	}
	output, _ := fields["output_config"].(map[string]any)
	if output["effort"] != "high" {
		t.Fatalf("output_config = %+v", fields["output_config"])
	}

	req, err := client.makeRequest(context.Background(), "/messages", body, "application/json")
	if err != nil {
		t.Fatal(err)
	}
	if got := req.Header.Get("anthropic-version"); got != anthropicAPIVersion {
		t.Fatalf("anthropic-version = %q", got)
	}
}

func TestAnthropicOmitsThinkingWhenOff(t *testing.T) {
	provider := models.NewProviderSetting(models.ProviderAnthropic)
	client := NewAnthropic(provider.BaseURLForDisplay(), "test-key", provider, nil)
	body, err := client.requestBody(NewRequest("claude-opus-5-5", []models.LLMMessage{models.UserMessage("hi")}))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(body, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["thinking"]; ok {
		t.Fatalf("thinking sent while off: %+v", fields)
	}
	if _, ok := fields["output_config"]; ok {
		t.Fatalf("output_config sent while off: %+v", fields)
	}
}
