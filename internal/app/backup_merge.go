package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"frthink/internal/core/models"
)

// An archive written by an older client carries field names this build no longer
// uses: the Android output budget, a skill body called prompt, a worldbook list, a
// flat provider block. These helpers fold those names into the current shape before
// the settings document is replaced, so importing an old archive does not silently
// drop the author's configuration.

// migrateAndroidOutputBudget moves the Android name for the output budget onto
// the desktop field, so an Android archive keeps its reserved output.
func migrateAndroidOutputBudget(archived, local map[string]any) {
	if value, ok := archived["outputBudgetTokens"]; ok {
		local["reservedOutputTokens"] = value
	}
}

// migrateAndroidSkills makes both spellings of a skill's body present, because
// Android wrote "prompt" and the desktop reads "content".
func migrateAndroidSkills(archived map[string]any) {
	items, ok := archived["skills"].([]any)
	if !ok {
		return
	}
	for _, item := range items {
		skill, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if _, exists := skill["content"]; !exists {
			if prompt, ok := skill["prompt"]; ok {
				skill["content"] = prompt
			}
		}
		if _, exists := skill["prompt"]; !exists {
			if content, ok := skill["content"]; ok {
				skill["prompt"] = content
			}
		}
	}
}

// migrateAndroidWorldbooks folds the Android flat world book list into the
// desktop's universe entries, skipping titles or bodies that are empty and ids the
// desktop already has.
func migrateAndroidWorldbooks(archived, local map[string]any) {
	items, ok := archived["worldbooks"].([]any)
	if !ok {
		return
	}
	entries, _ := local["universeEntries"].([]any)
	seen := map[string]bool{}
	for _, entry := range entries {
		if item, ok := entry.(map[string]any); ok {
			if id, ok := item["id"].(string); ok {
				seen[id] = true
			}
		}
	}
	for _, item := range items {
		source, ok := item.(map[string]any)
		if !ok {
			continue
		}
		title, _ := source["title"].(string)
		content, _ := source["content"].(string)
		if strings.TrimSpace(title) == "" || strings.TrimSpace(content) == "" {
			continue
		}
		id, _ := source["id"].(string)
		if id == "" {
			id = models.NewID()
		}
		if seen[id] {
			continue
		}
		enabled, ok := source["enabled"].(bool)
		if !ok {
			enabled = true
		}
		entries = append(entries, map[string]any{
			"id": id, "title": title, "body": content, "kind": string(models.UniverseWorldbook),
			"enabled": enabled, "updatedAt": models.Now(),
		})
		seen[id] = true
	}
	local["universeEntries"] = entries
}

// mergeArchivedKeys copies the archive's settings onto the local map, key by key.
// This is where a backup's data can or cannot win: local-only appearance settings
// are kept, universe entries and skills are merged rather than replaced, and a
// corpus library or provider list only lands when it carries something.
func mergeArchivedKeys(archived, local map[string]any) {
	for key, value := range archived {
		switch key {
		case "ownerID", "owner", "theme", "bodyFontSize", "readingFontSize",
			"limitAnimationFrameRate", "hapticsEnabled", "outputBudgetTokens",
			"worldbooks", "corpusLibrary", "activeProjectId":
			continue
		case "universeEntries":
			local[key] = mergeUniverseJSON(local[key], value)
		case "skills":
			local[key] = value
		case "corpusLibraries":
			if items, ok := value.([]any); ok && !corpusHasEntries(items) {
				continue
			}
			local[key] = value
		case "providers":
			if items, ok := value.([]any); ok && len(items) > 0 {
				local[key] = value
			}
		case "activeProviderID":
			if id, ok := value.(string); ok && id != "" {
				local[key] = id
			}
		default:
			local[key] = value
		}
	}
}

// reconcileActiveProvider keeps the active provider pointing at a provider that
// exists: the archive's choice first, the local one second, the first available
// last, so a merge cannot leave the app with no model to call.
func reconcileActiveProvider(local map[string]any, localProviderID string) {
	id, ok := local["activeProviderID"].(string)
	if ok && containsProviderID(local["providers"], id) {
		return
	}
	if containsProviderID(local["providers"], localProviderID) {
		local["activeProviderID"] = localProviderID
		return
	}
	local["activeProviderID"] = firstProviderID(local["providers"])
}

// replaceSettings decodes the merged map and saves it, keeping the local values
// that describe this machine rather than the one that made the backup.
func (a *App) replaceSettings(local map[string]any) error {
	mergedData, err := json.Marshal(local)
	if err != nil {
		return err
	}
	var merged models.AppSettings
	if err := json.Unmarshal(mergedData, &merged); err != nil {
		return fmt.Errorf("settings merge: %w", err)
	}
	merged.OwnerID = a.settings.OwnerID
	merged.Theme = a.settings.Theme
	merged.BodyFontSize = a.settings.BodyFontSize
	merged.LimitAnimationFrameRate = a.settings.LimitAnimationFrameRate
	merged.HapticsEnabled = a.settings.HapticsEnabled
	merged.Normalize()
	a.settings = merged
	return a.store.SaveSettings(a.settings)
}

func (a *App) backupCorpusNode() any {
	if len(a.settings.CorpusLibraries) == 0 {
		return nil
	}
	collections := make([]map[string]any, 0, len(a.settings.CorpusLibraries))
	for _, library := range a.settings.CorpusLibraries {
		entries := make([]map[string]any, 0, len(library.Entries))
		for _, entry := range library.Entries {
			origins := []string{}
			if entry.Source != "" {
				origins = append(origins, entry.Source)
			}
			entries = append(entries, map[string]any{
				"id": entry.ID, "source": entry.Source, "origins": origins,
				"title": entry.Title, "text": entry.Text, "category": entry.Category,
				"tags": entry.Tags, "createdAt": 0, "updatedAt": 0,
			})
		}
		collections = append(collections, map[string]any{
			"id": library.ID, "name": library.Name, "enabled": library.Enabled,
			"rules": library.Rules, "processedKeys": library.ProcessedKeys,
			"deletedTextKeys": library.DeletedTextKeys, "classifiedKeys": library.ClassifiedKeys,
			"entries": entries,
		})
	}
	return map[string]any{
		"id": "desktop-corpus", "name": "本机语料库",
		"enabled": a.settings.CorpusEnabled, "collections": collections,
	}
}

func (a *App) mergeBackupCorpus(raw json.RawMessage) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var node struct {
		Enabled     bool                   `json:"enabled"`
		Collections []models.CorpusLibrary `json:"collections"`
	}
	if err := json.Unmarshal(raw, &node); err != nil {
		return fmt.Errorf("corpus: %w", err)
	}
	if len(node.Collections) == 0 {
		return nil
	}
	byID := map[string]int{}
	for i, library := range a.settings.CorpusLibraries {
		byID[library.ID] = i
	}
	changed := false
	for _, imported := range node.Collections {
		if imported.ID == "" || len(imported.Entries) == 0 {
			continue
		}
		if index, ok := byID[imported.ID]; ok {
			seen := map[string]bool{}
			for _, entry := range a.settings.CorpusLibraries[index].Entries {
				seen[entry.ID] = true
			}
			for _, entry := range imported.Entries {
				if entry.ID == "" || seen[entry.ID] {
					continue
				}
				a.settings.CorpusLibraries[index].Entries = append(a.settings.CorpusLibraries[index].Entries, entry)
				changed = true
			}
			continue
		}
		a.settings.CorpusLibraries = append(a.settings.CorpusLibraries, imported)
		byID[imported.ID] = len(a.settings.CorpusLibraries) - 1
		changed = true
	}
	if node.Enabled && !a.settings.CorpusEnabled {
		a.settings.CorpusEnabled = true
		changed = true
	}
	if !changed {
		return nil
	}
	a.settings.Normalize()
	return a.store.SaveSettings(a.settings)
}

func mergeUniverseJSON(localValue, archivedValue any) any {
	local, _ := localValue.([]any)
	archived, _ := archivedValue.([]any)
	seen := map[string]bool{}
	out := make([]any, 0, len(local)+len(archived))
	for _, item := range local {
		out = append(out, item)
		if entry, ok := item.(map[string]any); ok {
			if id, ok := entry["id"].(string); ok {
				seen[id] = true
			}
		}
	}
	for _, item := range archived {
		if entry, ok := item.(map[string]any); ok {
			if id, ok := entry["id"].(string); ok && id != "" && seen[id] {
				continue
			}
			if id, ok := entry["id"].(string); ok && id != "" {
				seen[id] = true
			}
		}
		out = append(out, item)
	}
	return out
}

func corpusHasEntries(items []any) bool {
	for _, item := range items {
		if library, ok := item.(map[string]any); ok {
			if entries, ok := library["entries"].([]any); ok && len(entries) > 0 {
				return true
			}
		}
	}
	return false
}

func containsProviderID(value any, id string) bool {
	items, _ := value.([]any)
	for _, item := range items {
		if provider, ok := item.(map[string]any); ok {
			if provider["id"] == id {
				return true
			}
		}
	}
	return false
}

func firstProviderID(value any) string {
	items, _ := value.([]any)
	for _, item := range items {
		if provider, ok := item.(map[string]any); ok {
			if id, ok := provider["id"].(string); ok {
				return id
			}
		}
	}
	return ""
}

// mergeAndroidProviderAliases copies the flat provider block onto the active provider.
// It fills only what is missing: an archive that carries both a provider array and the
// flat block keeps its richer records, while a record with no base URL or model gains
// the connection details instead of importing a provider that cannot be called.
func (a *App) mergeAndroidProviderAliases(local, archived map[string]any) {
	providers, _ := local["providers"].([]any)
	if len(providers) == 0 {
		return
	}
	activeID, _ := local["activeProviderID"].(string)
	for i, item := range providers {
		provider, ok := item.(map[string]any)
		if !ok || provider["id"] != activeID {
			continue
		}
		if value, ok := archived["baseUrl"].(string); ok && value != "" && emptyString(provider["baseURL"]) {
			provider["baseURL"] = value
		}
		if value, ok := archived["primaryModel"].(string); ok && value != "" && emptyString(provider["model"]) {
			provider["model"] = value
		}
		if value, ok := archived["temperature"].(float64); ok && missingOrZero(provider["temperature"]) {
			provider["temperature"] = value
		}
		if value, ok := archived["maxTokens"].(float64); ok && missingOrZero(provider["maxTokens"]) {
			provider["maxTokens"] = int(value)
		}
		if value, ok := archived["useStream"].(bool); ok {
			if _, exists := provider["stream"]; !exists {
				provider["stream"] = value
			}
		}
		providers[i] = provider
	}
	local["providers"] = providers
}

// emptyString reports a missing or blank string field.
func emptyString(value any) bool {
	text, ok := value.(string)
	return !ok || strings.TrimSpace(text) == ""
}

// missingOrZero reports a missing number, or a zero that means unset.
func missingOrZero(value any) bool {
	number, ok := value.(float64)
	return !ok || number == 0
}
