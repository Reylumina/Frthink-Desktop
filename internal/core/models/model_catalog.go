package models

import (
	"strings"
)

// ModelCatalog holds the default model names as of the iOS catalog date.
type ModelCatalog struct{}

// ModelCatalogAsOf is the date the catalog was last checked.
const ModelCatalogAsOf = "2026-11-14"

// LatestFor returns the newest model name for a provider kind.
func (ModelCatalog) LatestFor(kind ProviderKind) string {
	switch kind {
	case ProviderDeepSeek:
		return "deepseek-flash"
	case ProviderOpenRouter:
		return "deepseek/deepseek-v4.1-flash-1017"
	case ProviderAnthropic:
		return "claude-opus-5-5"
	case ProviderGemini:
		return "gemini-4-carbon"
	case ProviderOpenCodeGo:
		return "deepseek-v4.1-flash"
	default:
		return ""
	}
}

// IsDeprecated reports whether a model is an old alias.
func (ModelCatalog) IsDeprecated(model string) bool {
	name := strings.ToLower(model)
	return name == "deepseek-chat" || name == "deepseek-reasoner"
}

// ContextWindow returns the known window for a model, or 0.
func (ModelCatalog) ContextWindow(model string) int {
	name := strings.ToLower(model)
	switch {
	case strings.Contains(name, "deepseek"), strings.Contains(name, "gemini"):
		return 1_000_000
	case strings.Contains(name, "claude"):
		if strings.Contains(name, "-5-") || strings.HasSuffix(name, "-5") {
			return 1_000_000
		}
		return 200_000
	default:
		return 0
	}
}
