package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

// Every network path builds its client through newProviderClient, so the token
// accounting stays in one place. Only the connection probe constructs a client of its
// own, because it reports a result rather than usage, and this test allows exactly that
// one exception in settings_provider_actions.go.
func TestClientsAreBuiltThroughOneFactory(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	offenders := make([]string, 0)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		if name == "client_factory.go" || name == "settings_provider_actions.go" {
			continue
		}
		source, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(source), "llm.NewClient(") {
			offenders = append(offenders, name)
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("clients built outside the factory: %v", offenders)
	}
}

// The factory has to hand back a client for each protocol, since the three kinds select
// different implementations.
func TestTheFactoryBuildsAClientForEachProtocol(t *testing.T) {
	a := newTestApp(t)
	kinds := []models.ProviderKind{
		models.ProviderOpenAICompatible,
		models.ProviderAnthropic,
		models.ProviderGemini,
	}
	for _, kind := range kinds {
		provider := models.NewProviderSetting(kind)
		if client := a.newProviderClient(&provider, "test-key"); client == nil {
			t.Fatalf("%s produced no client", kind)
		}
	}
}
