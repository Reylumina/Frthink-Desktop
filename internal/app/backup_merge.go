package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"frthink/internal/core/models"
)

// An archive written by an older client carries field names this build no longer
// uses: the Android output budget, a skill body called prompt, a worldbook list, a
// flat provider block. These helpers fold those names into the current shape before
// the settings document is replaced, so importing an old archive does not silently
// drop the author's configuration.

// normalizeOutputBudget maps the outputBudgetTokens alias onto reservedOutputTokens.
func normalizeOutputBudget(archived, local map[string]any) {
	if value, ok := archived["outputBudgetTokens"]; ok {
		local["reservedOutputTokens"] = value
	}
}

// normalizeSkillEntries keeps both prompt and content spellings populated.
func normalizeSkillEntries(archived map[string]any) {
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

// mergeFlatWorldbooks folds flat worldbook entries into universeEntries without
// duplicating existing IDs.
func mergeFlatWorldbooks(archived, local map[string]any) {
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
			"worldbooks", "corpusLibrary", "activeProjectId",
			"coreDeviceToken", "coreServerEnabled", "coreServerPort", "coreBindMode":
			continue
		case "requireApproval":
			if _, hasDesktopKey := archived["requireAgentApproval"]; !hasDesktopKey {
				local["requireAgentApproval"] = value
			}
		case "promptCacheHitTokens":
			if _, ok := archived["globalPromptCacheHitTokens"]; !ok {
				local["globalPromptCacheHitTokens"] = value
			}
		case "promptCacheMissTokens":
			if _, ok := archived["globalPromptCacheMissTokens"]; !ok {
				local["globalPromptCacheMissTokens"] = value
			}
		case "cacheMetricsRequests":
			if _, ok := archived["globalCacheMetricsRequests"]; !ok {
				local["globalCacheMetricsRequests"] = value
			}
		case "universeEntries":
			local[key] = mergeUniverseJSON(local[key], value)
		case "skills", "agents", "skillProfiles", "chatShortcuts":
			if items, ok := value.([]any); ok && len(items) == 0 {
				continue
			}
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
	merged.CoreServerEnabled = a.settings.CoreServerEnabled
	merged.CoreServerPort = a.settings.CoreServerPort
	merged.CoreBindMode = a.settings.CoreBindMode
	merged.CoreDeviceToken = a.settings.CoreDeviceToken
	merged.Normalize()
	previous := cloneAppSettings(a.settings)
	a.settings = merged
	if err := a.saveSettingsNow(); err != nil {
		a.settings = previous
		return err
	}
	return nil
}

func (a *App) backupCorpusNode() any {
	if len(a.settings.CorpusLibraries) == 0 {
		return nil
	}
	collections := make([]map[string]any, 0, len(a.settings.CorpusLibraries))
	for _, library := range a.settings.CorpusLibraries {
		entries := make([]map[string]any, 0, len(library.Entries))
		for _, entry := range library.Entries {
			tags := slices.Clone(entry.Tags)
			if tags == nil {
				tags = []string{}
			}
			// Android CorpusOrigin is an object {projectId, messageId, versionId},
			// never a bare string. Keep source for Desktop/iOS and emit an empty
			// origins list so kotlinx.serialization decodes cleanly.
			entries = append(entries, map[string]any{
				"id": entry.ID, "source": entry.Source, "origins": []any{},
				"title": entry.Title, "text": entry.Text, "category": entry.Category,
				"tags": tags, "createdAt": 0, "updatedAt": 0,
			})
		}
		processed := slices.Clone(library.ProcessedKeys)
		if processed == nil {
			processed = []string{}
		}
		deleted := slices.Clone(library.DeletedTextKeys)
		if deleted == nil {
			deleted = []string{}
		}
		classified := slices.Clone(library.ClassifiedKeys)
		if classified == nil {
			classified = []string{}
		}
		collections = append(collections, map[string]any{
			"id": library.ID, "name": library.Name, "enabled": library.Enabled,
			"collections": []any{}, "revision": int64(0),
			"rules": library.Rules, "processedKeys": processed,
			"deletedTextKeys": deleted, "classifiedKeys": classified,
			"entries": entries,
		})
	}
	return map[string]any{
		"id": "desktop-corpus", "name": "本机语料库",
		"enabled": a.settings.CorpusEnabled, "collections": collections,
		"revision": int64(0), "rules": "", "entries": []any{},
		"processedKeys": []string{}, "deletedTextKeys": []string{}, "classifiedKeys": []string{},
	}
}

type backupCorpusEntry struct {
	ID       string   `json:"id"`
	Source   string   `json:"source"`
	Title    string   `json:"title"`
	Text     string   `json:"text"`
	Category string   `json:"category"`
	Tags     []string `json:"tags"`
	Origins  []struct {
		ProjectID string `json:"projectId"`
	} `json:"origins"`
}

type backupCorpusNodeJSON struct {
	ID              string                 `json:"id"`
	Name            string                 `json:"name"`
	Enabled         bool                   `json:"enabled"`
	Rules           string                 `json:"rules"`
	ProcessedKeys   []string               `json:"processedKeys"`
	DeletedTextKeys []string               `json:"deletedTextKeys"`
	ClassifiedKeys  []string               `json:"classifiedKeys"`
	Entries         []backupCorpusEntry    `json:"entries"`
	Collections     []backupCorpusNodeJSON `json:"collections"`
}

func (n backupCorpusNodeJSON) toLibraries() []models.CorpusLibrary {
	var out []models.CorpusLibrary
	if len(n.Entries) > 0 || (len(n.Collections) == 0 && (n.ID != "" || n.Name != "")) {
		id := strings.TrimSpace(n.ID)
		if id == "" {
			id = "imported-corpus"
		}
		name := strings.TrimSpace(n.Name)
		if name == "" {
			name = "导入语料库"
		}
		entries := make([]models.CorpusEntry, 0, len(n.Entries))
		for _, raw := range n.Entries {
			source := raw.Source
			if source == "" && len(raw.Origins) > 0 {
				source = raw.Origins[0].ProjectID
			}
			entries = append(entries, models.CorpusEntry{
				ID:       raw.ID,
				Title:    raw.Title,
				Text:     raw.Text,
				Category: raw.Category,
				Tags:     raw.Tags,
				Source:   source,
			})
		}
		out = append(out, models.CorpusLibrary{
			ID:              id,
			Name:            name,
			Entries:         entries,
			Enabled:         n.Enabled,
			Rules:           n.Rules,
			ProcessedKeys:   n.ProcessedKeys,
			DeletedTextKeys: n.DeletedTextKeys,
			ClassifiedKeys:  n.ClassifiedKeys,
		})
	}
	for _, child := range n.Collections {
		out = append(out, child.toLibraries()...)
	}
	return out
}

func (a *App) mergeBackupCorpus(raw json.RawMessage) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var node backupCorpusNodeJSON
	if err := json.Unmarshal(raw, &node); err != nil {
		return fmt.Errorf("corpus: %w", err)
	}
	libraries := node.toLibraries()
	if len(libraries) == 0 {
		return nil
	}
	previous := cloneAppSettings(a.settings)
	next := cloneAppSettings(a.settings)
	byID := map[string]int{}
	for i, library := range next.CorpusLibraries {
		byID[library.ID] = i
	}
	changed := false
	for _, imported := range libraries {
		if imported.ID == "" || len(imported.Entries) == 0 {
			continue
		}
		if imported.Enabled && !next.CorpusEnabled {
			next.CorpusEnabled = true
			changed = true
		}
		if index, ok := byID[imported.ID]; ok {
			seen := map[string]bool{}
			for _, entry := range next.CorpusLibraries[index].Entries {
				seen[entry.ID] = true
			}
			for _, entry := range imported.Entries {
				if entry.ID == "" || seen[entry.ID] {
					continue
				}
				next.CorpusLibraries[index].Entries = append(next.CorpusLibraries[index].Entries, entry)
				changed = true
			}
			continue
		}
		next.CorpusLibraries = append(next.CorpusLibraries, imported)
		byID[imported.ID] = len(next.CorpusLibraries) - 1
		changed = true
	}
	if node.Enabled && !next.CorpusEnabled {
		next.CorpusEnabled = true
		changed = true
	}
	if !changed {
		return nil
	}
	next.Normalize()
	a.settings = next
	if err := a.saveSettingsNow(); err != nil {
		a.settings = previous
		return err
	}
	return nil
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

// mergeFlatProviderFields applies flat baseUrl/model/temperature fields onto
// the active provider when those fields are missing.
func (a *App) mergeFlatProviderFields(local, archived map[string]any) {
	providers, _ := local["providers"].([]any)
	baseURL, _ := archived["baseUrl"].(string)
	primaryModel, _ := archived["primaryModel"].(string)
	if primaryModel == "" {
		primaryModel, _ = archived["writingModel"].(string)
	}
	if len(providers) == 0 {
		if strings.TrimSpace(baseURL) == "" && strings.TrimSpace(primaryModel) == "" {
			return
		}
		id := "android-default"
		providers = []any{map[string]any{
			"id":          id,
			"displayName": "导入配置",
			"kind":        "OPENAI_COMPATIBLE",
		}}
		local["providers"] = providers
		local["activeProviderID"] = id
	}
	activeID, _ := local["activeProviderID"].(string)
	for i, item := range providers {
		provider, ok := item.(map[string]any)
		if !ok || provider["id"] != activeID {
			continue
		}
		if baseURL != "" && emptyString(provider["baseURL"]) {
			provider["baseURL"] = baseURL
		}
		if primaryModel != "" && emptyString(provider["model"]) {
			provider["model"] = primaryModel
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
