package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

// Listing models and probing a connection are the two requests the settings page
// makes before the author sends anything, so their paths, headers and parsing have
// to hold for every provider.
func TestOpenAIListModelsAndProbe(t *testing.T) {
	var searched bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer sk-test" {
			t.Errorf("authorization = %q", got)
		}
		switch r.URL.Path {
		case "/v1/models":
			searched = true
			_, _ = w.Write([]byte(`{"data":[{"id":"b-model"},{"id":"a-model"},{"id":"a-model"}]}`))
		case "/v1/chat/completions":
			var body struct {
				Stream   bool `json:"stream"`
				Model    string
				Messages []map[string]string `json:"messages"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode: %v", err)
			}
			if body.Stream {
				t.Errorf("a probe should not stream")
			}
			_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"pong"}}]}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)

	client := NewClient(server.URL+"/v1", "sk-test", models.ProviderSetting{Kind: models.ProviderOpenAICompatible, Model: "a-model"}, nil)
	modelsList, err := client.ListModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !searched {
		t.Fatalf("the model list was not requested")
	}
	if len(modelsList) != 2 || modelsList[0] != "a-model" || modelsList[1] != "b-model" {
		t.Fatalf("models = %v, want sorted and deduplicated", modelsList)
	}

	if err := probeConnection(context.Background(), client, "a-model"); err != nil {
		t.Fatalf("probe failed: %v", err)
	}

	// A model that is not served must surface the server's complaint instead of a
	// generic failure.
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"message":"model not found"}}`))
	})
	err = probeConnection(context.Background(), client, "missing-model")
	if err == nil || !strings.Contains(err.Error(), "model not found") {
		t.Fatalf("probe error = %v", err)
	}
}

// Anthropic answers a probe with a message envelope rather than an OpenAI choice, and
// the client has to read it without the tool fields.
func TestAnthropicProbeReadsItsOwnEnvelope(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "key-test" {
			t.Errorf("api key header = %q", r.Header.Get("x-api-key"))
		}
		if r.Header.Get("anthropic-version") == "" {
			t.Errorf("anthropic-version header is missing")
		}
		_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant",
			"content":[{"type":"text","text":"pong"}],"stop_reason":"end_turn"}`))
	}))
	t.Cleanup(server.Close)

	client := NewClient(server.URL, "key-test", models.ProviderSetting{Kind: models.ProviderAnthropic, Model: "claude-test"}, nil)
	if err := probeConnection(context.Background(), client, "claude-test"); err != nil {
		t.Fatalf("probe failed: %v", err)
	}
}
