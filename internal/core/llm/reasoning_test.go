package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"frthink/internal/core/models"
)

func decodeRequestBody(t *testing.T, request Request, provider models.ProviderSetting) map[string]any {
	t.Helper()
	body, err := request.JSONBody(
		provider.Kind == models.ProviderDeepSeek || provider.IsDeepSeek(),
		provider.Kind,
		provider.ClampThinkingLevel(provider.EffectiveThinkingLevel()),
		provider.EffectiveReasoningOffStyle(),
	)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

// OpenRouter takes the unified reasoning object: effort names on, enabled false off.
func TestOpenRouterReasoningBody(t *testing.T) {
	provider := models.NewProviderSetting(models.ProviderOpenRouter)
	provider.Model = "openai/gpt-6.3-astra"
	request := NewRequest(provider.Model, []models.LLMMessage{models.UserMessage("hi")})

	high := models.ThinkingHigh
	provider.ThinkingLevel = &high
	body := decodeRequestBody(t, request, provider)
	reasoning, ok := body["reasoning"].(map[string]any)
	if !ok || reasoning["effort"] != "high" {
		t.Fatalf("reasoning = %v", body["reasoning"])
	}
	if _, exists := body["reasoning_effort"]; exists {
		t.Fatalf("OpenRouter got the bare effort alias: %v", body)
	}

	off := models.ThinkingOff
	provider.ThinkingLevel = &off
	body = decodeRequestBody(t, request, provider)
	reasoning, ok = body["reasoning"].(map[string]any)
	if !ok || reasoning["enabled"] != false {
		t.Fatalf("disabled reasoning = %v", body["reasoning"])
	}
}

// DeepSeek switches reasoning with thinking.type and takes low, high or max.
func TestDeepSeekReasoningBody(t *testing.T) {
	provider := models.NewProviderSetting(models.ProviderDeepSeek)
	request := NewRequest(provider.ResolvedModel(), []models.LLMMessage{models.UserMessage("hi")})

	maxLevel := models.ThinkingMax
	provider.ThinkingLevel = &maxLevel
	body := decodeRequestBody(t, request, provider)
	thinking, ok := body["thinking"].(map[string]any)
	if !ok || thinking["type"] != "enabled" || body["reasoning_effort"] != "max" {
		t.Fatalf("body = %v", body)
	}

	off := models.ThinkingOff
	provider.ThinkingLevel = &off
	body = decodeRequestBody(t, request, provider)
	thinking, ok = body["thinking"].(map[string]any)
	if !ok || thinking["type"] != "disabled" {
		t.Fatalf("disabled thinking = %v", body["thinking"])
	}
}

// Gemini gets the documented thinking_level for the model, upper-cased on the wire.
func TestGeminiThinkingLevelFollowsTheModel(t *testing.T) {
	provider := models.NewProviderSetting(models.ProviderGemini)
	provider.Model = "gemini-4-neon"
	xhigh := models.ThinkingXHigh
	provider.ThinkingLevel = &xhigh
	client := NewGemini(provider.BaseURL, "k", provider, nil)

	body, err := client.requestBody(NewRequest(provider.Model, []models.LLMMessage{models.UserMessage("hi")}), "")
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	generation, ok := decoded["generationConfig"].(map[string]any)
	if !ok {
		t.Fatalf("generationConfig missing: %s", body)
	}
	thinking, ok := generation["thinkingConfig"].(map[string]any)
	if !ok || thinking["thinkingLevel"] != "XHIGH" {
		t.Fatalf("thinkingConfig = %v", generation["thinkingConfig"])
	}
}

// The /models reasoning object decides the slider range for an OpenRouter model.
func TestModelReasoningReadsOpenRouterMetadata(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"data":[
			{"id":"openai/gpt-6.3-astra","reasoning":{"mandatory":true,"default_enabled":true,"supported_efforts":["max","high","low"],"default_effort":"medium"}},
			{"id":"plain/model"},
			{"id":"z-ai/glm-5.4","reasoning":{"mandatory":false,"supported_efforts":["max","high","low","none"],"default_effort":"max","supports_max_tokens":true}}
		]}`)
	}))
	defer server.Close()
	provider := models.NewProviderSetting(models.ProviderOpenRouter)
	client := NewOpenAI(server.URL, "k", provider, nil)
	caps, err := client.ModelReasoning(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(caps) != 2 {
		t.Fatalf("capabilities = %v", caps)
	}
	astra := caps["openai/gpt-6.3-astra"]
	if !astra.Mandatory || !astra.DefaultOn || astra.Default != models.ThinkingMedium ||
		len(astra.Supported) != 3 || astra.Supported[0] != models.ThinkingLow {
		t.Fatalf("astra = %+v", astra)
	}
	glm := caps["z-ai/glm-5.4"]
	if glm.Mandatory || !glm.MaxTokens || astra.MaxTokens {
		t.Fatalf("glm = %+v", glm)
	}
	if _, ok := caps["plain/model"]; ok {
		t.Fatal("a model without a reasoning object got one")
	}
}

// An endpoint that rejects the chosen effort retries without the field rather
// than failing the reply.
func TestOpenAIStreamRetriesUnsupportedEffort(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		body, _ := io.ReadAll(r.Body)
		if containsReasoningField(body) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"Unsupported value: 'reasoning_effort' does not support 'max' with this model"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		writeSSE(w, `{"choices":[{"delta":{"content":"照常写"},"finish_reason":"stop"}]}`)
		writeSSE(w, `[DONE]`)
	}))
	defer server.Close()
	provider := models.NewProviderSetting(models.ProviderOpenRouter)
	provider.BaseURL = server.URL
	maxLevel := models.ThinkingMax
	provider.ThinkingLevel = &maxLevel
	client := NewOpenAI(server.URL, "k", provider, nil)
	text, _, _ := collect(t, client, NewRequest("test-model", []models.LLMMessage{models.UserMessage("hi")}))
	if text != "照常写" || attempts != 2 {
		t.Fatalf("text = %q, attempts = %d", text, attempts)
	}
}

func containsReasoningField(body []byte) bool {
	var decoded map[string]any
	if json.Unmarshal(body, &decoded) != nil {
		return false
	}
	_, hasReasoning := decoded["reasoning"]
	_, hasEffort := decoded["reasoning_effort"]
	return hasReasoning || hasEffort
}
