package archive

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"frthink/internal/core/models"
)

// machineLocalSettingsKeys lists the per-device PC Core keys that a portable
// backup must not carry and an import must never overwrite.
var machineLocalSettingsKeys = []string{
	"coreDeviceToken", "coreServerEnabled", "coreServerPort", "coreBindMode",
}

// IsMachineLocalSettingsKey reports whether key names per-device state that
// backups never export and imports never apply.
func IsMachineLocalSettingsKey(key string) bool {
	return slices.Contains(machineLocalSettingsKeys, key)
}

func decodeString(raw json.RawMessage) (string, bool) {
	var value *string
	if err := json.Unmarshal(raw, &value); err != nil || value == nil {
		return "", false
	}
	return *value, true
}

func decodeBool(raw json.RawMessage) (bool, bool) {
	var value *bool
	if err := json.Unmarshal(raw, &value); err != nil || value == nil {
		return false, false
	}
	return *value, true
}

func decodeSlice(raw json.RawMessage) ([]json.RawMessage, bool) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil || items == nil {
		return nil, false
	}
	return items, true
}

func decodeMap(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	var item map[string]json.RawMessage
	if err := json.Unmarshal(raw, &item); err != nil || item == nil {
		return nil, false
	}
	return item, true
}

func decodeEntryID(raw json.RawMessage) (string, bool) {
	entry, ok := decodeMap(raw)
	if !ok {
		return "", false
	}
	return decodeString(entry["id"])
}

func marshalRaw(v any) json.RawMessage {
	data, _ := json.Marshal(v)
	return data
}

// An archive written by an older client carries field names this build no longer
// uses: the Android output budget, a skill body called prompt, a worldbook list, a
// flat provider block. These helpers fold those names into the current shape before
// the settings document is replaced, so importing an old archive does not silently
// drop the author's configuration.

// normalizeOutputBudget maps the outputBudgetTokens alias onto reservedOutputTokens.
func normalizeOutputBudget(archived, local map[string]json.RawMessage) {
	if value, ok := archived["outputBudgetTokens"]; ok {
		local["reservedOutputTokens"] = value
	}
}

// normalizeSkillEntries keeps both prompt and content spellings populated.
func normalizeSkillEntries(archived map[string]json.RawMessage) {
	items, ok := decodeSlice(archived["skills"])
	if !ok {
		return
	}
	for i, item := range items {
		skill, ok := decodeMap(item)
		if !ok {
			continue
		}
		content, hasContent := skill["content"]
		prompt, hasPrompt := skill["prompt"]
		changed := false
		if !hasContent && hasPrompt {
			skill["content"] = prompt
			changed = true
		}
		if !hasPrompt && hasContent {
			skill["prompt"] = content
			changed = true
		}
		if changed {
			items[i] = marshalRaw(skill)
		}
	}
	archived["skills"] = marshalRaw(items)
}

// mergeFlatWorldbooks folds flat worldbook entries into universeEntries without
// duplicating existing IDs.
func mergeFlatWorldbooks(archived, local map[string]json.RawMessage) {
	items, ok := decodeSlice(archived["worldbooks"])
	if !ok {
		return
	}
	entries, _ := decodeSlice(local["universeEntries"])
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if id, ok := decodeEntryID(entry); ok {
			seen[id] = true
		}
	}
	for _, item := range items {
		source, ok := decodeMap(item)
		if !ok {
			continue
		}
		title, _ := decodeString(source["title"])
		content, _ := decodeString(source["content"])
		if strings.TrimSpace(title) == "" || strings.TrimSpace(content) == "" {
			continue
		}
		id, _ := decodeString(source["id"])
		if id == "" {
			id = models.NewID()
		}
		if seen[id] {
			continue
		}
		enabled, ok := decodeBool(source["enabled"])
		if !ok {
			enabled = true
		}
		entries = append(entries, marshalRaw(map[string]any{
			"id": id, "title": title, "body": content, "kind": string(models.UniverseWorldbook),
			"enabled": enabled, "updatedAt": models.Now(),
		}))
		seen[id] = true
	}
	local["universeEntries"] = marshalRaw(entries)
}

var ignoredArchiveKeys = []string{
	"ownerID", "owner", "theme", "darkThemeEnabled", "bodyFontSize", "readingFontSize",
	"limitAnimationFrameRate", "hapticsEnabled", "outputBudgetTokens",
	"worldbooks", "corpusLibrary", "activeProjectId",
}

var legacyArchiveAliases = map[string]string{
	"requireApproval":       "requireAgentApproval",
	"promptCacheHitTokens":  "globalPromptCacheHitTokens",
	"promptCacheMissTokens": "globalPromptCacheMissTokens",
	"cacheMetricsRequests":  "globalCacheMetricsRequests",
	"promptBlocks":          "promptBlockPreferences",
	"streamingResponses":    "streamByDefault",
}

var nonEmptySliceKeys = []string{
	"skills", "agents", "skillProfiles", "chatShortcuts", "providers",
	"globalPresetItems", "aiFlavorRuleItems",
}

// replaceArchivedSlice keeps the local list unless the archive carries entries.
// Providers only land from a non-empty list; other list keys still pass through
// unexpected scalar values.
func replaceArchivedSlice(local map[string]json.RawMessage, key string, value json.RawMessage) {
	items, ok := decodeSlice(value)
	if key == "providers" && !ok {
		return
	}
	if ok && len(items) == 0 {
		return
	}
	local[key] = value
}

// MergeArchivedKeys copies the archive's settings onto the local
// map[string]json.RawMessage, key by key. This is where a backup's data can or
// cannot win: local-only appearance settings are kept, universe entries and
// skills are merged rather than replaced, and a corpus library or provider list
// only lands when it carries something.
func MergeArchivedKeys(archived, local map[string]json.RawMessage) {
	for key, value := range archived {
		if IsMachineLocalSettingsKey(key) || slices.Contains(ignoredArchiveKeys, key) {
			continue
		}
		if target, ok := legacyArchiveAliases[key]; ok {
			if _, exists := archived[target]; !exists {
				local[target] = value
			}
			continue
		}
		switch {
		case key == "universeEntries":
			local[key] = mergeUniverseJSON(local[key], value)
		case key == "corpusLibraries":
			if items, ok := decodeSlice(value); ok && !corpusHasEntries(items) {
				continue
			}
			local[key] = value
		case slices.Contains(nonEmptySliceKeys, key):
			replaceArchivedSlice(local, key, value)
		case key == "activeProviderID":
			if id, ok := decodeString(value); ok && id != "" {
				local[key] = value
			}
		default:
			local[key] = value
		}
	}
}

// reconcileActiveProvider keeps the active provider pointing at a provider that
// exists: the archive's choice first, the local one second, the first available
// last, so a merge cannot leave the app with no model to call.
func reconcileActiveProvider(local map[string]json.RawMessage, localProviderID string) {
	id, ok := decodeString(local["activeProviderID"])
	if ok && containsProviderID(local["providers"], id) {
		return
	}
	if containsProviderID(local["providers"], localProviderID) {
		local["activeProviderID"] = marshalRaw(localProviderID)
		return
	}
	local["activeProviderID"] = marshalRaw(firstProviderID(local["providers"]))
}

// SettingsFromMergedMap decodes a merged map[string]json.RawMessage into
// AppSettings and restores the local values that describe this machine rather
// than the one that made the backup.
func SettingsFromMergedMap(local map[string]json.RawMessage, machine models.AppSettings) (models.AppSettings, error) {
	mergedData, err := json.Marshal(local)
	if err != nil {
		return models.AppSettings{}, err
	}
	var merged models.AppSettings
	if err := json.Unmarshal(mergedData, &merged); err != nil {
		return models.AppSettings{}, fmt.Errorf("settings merge: %w", err)
	}
	merged.OwnerID = machine.OwnerID
	merged.Theme = machine.Theme
	merged.BodyFontSize = machine.BodyFontSize
	merged.LimitAnimationFrameRate = machine.LimitAnimationFrameRate
	merged.HapticsEnabled = machine.HapticsEnabled
	merged.CoreServerEnabled = machine.CoreServerEnabled
	merged.CoreServerPort = machine.CoreServerPort
	merged.CoreBindMode = machine.CoreBindMode
	merged.CoreDeviceToken = machine.CoreDeviceToken
	merged.Normalize()
	return merged, nil
}

// BackupCorpusNode renders the desktop corpus libraries in the shared Android
// backup node shape. It returns nil when there is nothing to export.
func BackupCorpusNode(settings models.AppSettings) any {
	if len(settings.CorpusLibraries) == 0 {
		return nil
	}
	collections := make([]map[string]any, 0, len(settings.CorpusLibraries))
	for _, library := range settings.CorpusLibraries {
		entries := make([]map[string]any, 0, len(library.Entries))
		for _, entry := range library.Entries {
			tags := slices.Clone(entry.Tags)
			if tags == nil {
				tags = []string{}
			}
			// Android CorpusOrigin is an object {projectId, messageId, versionId},
			// never a bare string. Keep source for Desktop and emit an empty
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
		"enabled": settings.CorpusEnabled, "collections": collections,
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
			ID:              cmp.Or(strings.TrimSpace(n.ID), "imported-corpus"),
			Name:            cmp.Or(strings.TrimSpace(n.Name), "导入语料库"),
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

// ApplyBackupSettings overlays one archive settings object onto dst without
// writing the settings file. Secrets and credential ids stay local, legacy
// aliases fold into the current shape, flat providers are filled in, and the
// active provider is reconciled. The caller commits the result once.
func ApplyBackupSettings(dst *models.AppSettings, raw json.RawMessage) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	archived := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &archived); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	localData, err := json.Marshal(*dst)
	if err != nil {
		return err
	}
	local := map[string]json.RawMessage{}
	if err := json.Unmarshal(localData, &local); err != nil {
		return err
	}

	// Secrets never travel in an archive, and credential ids are machine-local,
	// so the import keeps this machine's credential list and lets the migration
	// below attach any provider the archive brought in.
	delete(archived, "credentials")
	delete(archived, "credentialSecrets")
	delete(archived, "activeCredentialId")
	delete(archived, "activeCredentialID")

	normalizeOutputBudget(archived, local)
	normalizeSkillEntries(archived)
	mergeFlatWorldbooks(archived, local)
	MergeArchivedKeys(archived, local)

	// Structured provider records keep their own fields; flat Android aliases
	// only fill what a provider record is missing, so an archive that only
	// carries flat aliases still arrives with a provider that can be called.
	mergeFlatProviderFields(local, archived)
	reconcileActiveProvider(local, dst.ActiveProviderID)
	merged, err := SettingsFromMergedMap(local, *dst)
	if err != nil {
		return err
	}
	_, hasArchivedPresetItems := archived["globalPresetItems"]
	if !hasArchivedPresetItems && strings.TrimSpace(merged.GlobalPreset) != "" &&
		(len(merged.GlobalPresetItems) == 0 || (len(merged.GlobalPresetItems) == 1 && merged.GlobalPresetItems[0].ID == "official-compliance-default")) {
		merged.GlobalPresetItems = models.MigrateLegacyGlobalPreset(merged.GlobalPreset)
	} else if len(merged.GlobalPresetItems) == 0 {
		merged.GlobalPresetItems = models.MigrateLegacyGlobalPreset(merged.GlobalPreset)
	}
	_, hasArchivedFlavorItems := archived["aiFlavorRuleItems"]
	if !hasArchivedFlavorItems && len(merged.AIFlavorRuleItems) == 0 && strings.TrimSpace(merged.AIFlavorRules) != "" {
		merged.AIFlavorRuleItems = models.MigrateLegacyAIFlavorRules(merged.AIFlavorRules)
	}
	*dst = merged
	return nil
}

// MergeUniverseEntries appends entries whose ids are not already present in dst
// and reports whether dst changed.
func MergeUniverseEntries(dst *models.AppSettings, entries []models.UniverseEntry) bool {
	if len(entries) == 0 {
		return false
	}
	existing := make(map[string]bool, len(dst.UniverseEntries))
	for _, entry := range dst.UniverseEntries {
		existing[entry.ID] = true
	}
	changed := false
	for _, entry := range entries {
		if existing[entry.ID] {
			continue
		}
		dst.UniverseEntries = append(dst.UniverseEntries, entry)
		existing[entry.ID] = true
		changed = true
	}
	return changed
}

// MergeBackupCorpus folds one archived corpus node into dst. A library with a
// new id is appended; a library with an existing id only gains entries whose ids
// are new. It reports whether dst changed and normalizes dst only when it did.
func MergeBackupCorpus(dst *models.AppSettings, raw json.RawMessage) (bool, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return false, nil
	}
	var node backupCorpusNodeJSON
	if err := json.Unmarshal(raw, &node); err != nil {
		return false, fmt.Errorf("corpus: %w", err)
	}
	libraries := node.toLibraries()
	if len(libraries) == 0 {
		return false, nil
	}
	byID := make(map[string]int, len(dst.CorpusLibraries))
	for i, library := range dst.CorpusLibraries {
		byID[library.ID] = i
	}
	changed := false
	for _, imported := range libraries {
		if imported.ID == "" || len(imported.Entries) == 0 {
			continue
		}
		if imported.Enabled && !dst.CorpusEnabled {
			dst.CorpusEnabled = true
			changed = true
		}
		if index, ok := byID[imported.ID]; ok {
			seen := make(map[string]bool, len(dst.CorpusLibraries[index].Entries))
			for _, entry := range dst.CorpusLibraries[index].Entries {
				seen[entry.ID] = true
			}
			for _, entry := range imported.Entries {
				if entry.ID == "" || seen[entry.ID] {
					continue
				}
				dst.CorpusLibraries[index].Entries = append(dst.CorpusLibraries[index].Entries, entry)
				seen[entry.ID] = true
				changed = true
			}
			continue
		}
		dst.CorpusLibraries = append(dst.CorpusLibraries, imported)
		byID[imported.ID] = len(dst.CorpusLibraries) - 1
		changed = true
	}
	if node.Enabled && !dst.CorpusEnabled {
		dst.CorpusEnabled = true
		changed = true
	}
	if !changed {
		return false, nil
	}
	dst.Normalize()
	return true, nil
}

func mergeUniverseJSON(localRaw, archivedRaw json.RawMessage) json.RawMessage {
	local, _ := decodeSlice(localRaw)
	archived, _ := decodeSlice(archivedRaw)
	out := make([]json.RawMessage, 0, len(local)+len(archived))
	seen := make(map[string]bool, len(local))
	for _, item := range local {
		out = append(out, item)
		if id, ok := decodeEntryID(item); ok {
			seen[id] = true
		}
	}
	for _, item := range archived {
		if id, ok := decodeEntryID(item); ok && id != "" {
			if seen[id] {
				continue
			}
			seen[id] = true
		}
		out = append(out, item)
	}
	return marshalRaw(out)
}

func corpusHasEntries(items []json.RawMessage) bool {
	for _, item := range items {
		library, ok := decodeMap(item)
		if !ok {
			continue
		}
		if entries, ok := decodeSlice(library["entries"]); ok && len(entries) > 0 {
			return true
		}
	}
	return false
}

func containsProviderID(raw json.RawMessage, id string) bool {
	items, _ := decodeSlice(raw)
	for _, item := range items {
		provider, ok := decodeMap(item)
		if !ok {
			continue
		}
		if providerID, ok := decodeString(provider["id"]); ok && providerID == id {
			return true
		}
	}
	return false
}

func firstProviderID(raw json.RawMessage) string {
	items, _ := decodeSlice(raw)
	for _, item := range items {
		provider, ok := decodeMap(item)
		if !ok {
			continue
		}
		if id, ok := decodeString(provider["id"]); ok {
			return id
		}
	}
	return ""
}

// mergeFlatProviderFields applies flat baseUrl/model/temperature fields onto
// the active provider when those fields are missing.
func mergeFlatProviderFields(local, archived map[string]json.RawMessage) {
	providers, _ := decodeSlice(local["providers"])
	baseURL, _ := decodeString(archived["baseUrl"])
	primaryModel, _ := decodeString(archived["primaryModel"])
	if primaryModel == "" {
		primaryModel, _ = decodeString(archived["writingModel"])
	}
	if len(providers) == 0 {
		if strings.TrimSpace(baseURL) == "" && strings.TrimSpace(primaryModel) == "" {
			return
		}
		id := "android-default"
		providers = []json.RawMessage{marshalRaw(map[string]any{
			"id":          id,
			"displayName": "导入配置",
			"kind":        "OPENAI_COMPATIBLE",
		})}
		local["providers"] = marshalRaw(providers)
		local["activeProviderID"] = marshalRaw(id)
	}
	activeID, _ := decodeString(local["activeProviderID"])
	for i, item := range providers {
		provider, ok := decodeMap(item)
		if !ok {
			continue
		}
		if id, ok := decodeString(provider["id"]); !ok || id != activeID {
			continue
		}
		changed := false
		noCreds := emptyString(provider["credentialId"])
		kindStr, _ := decodeString(provider["kind"])
		kind := models.ProviderKind(kindStr)
		defaultBase := strings.TrimRight(kind.DefaultBaseURL(), "/")
		defaultModel := kind.DefaultModel()
		currentBase, _ := decodeString(provider["baseURL"])
		currentBase = strings.TrimRight(strings.TrimSpace(currentBase), "/")
		isDefaultBase := currentBase == "" || (defaultBase != "" && strings.EqualFold(currentBase, defaultBase))
		currentModel, _ := decodeString(provider["model"])
		currentModel = strings.TrimSpace(currentModel)
		isDefaultModel := currentModel == "" || (defaultModel != "" && currentModel == defaultModel)

		if baseURL != "" && (emptyString(provider["baseURL"]) || (noCreds && isDefaultBase)) {
			provider["baseURL"] = marshalRaw(baseURL)
			changed = true
		}
		if primaryModel != "" && (emptyString(provider["model"]) || (noCreds && isDefaultModel)) {
			provider["model"] = marshalRaw(primaryModel)
			changed = true
		}
		var temperature *float64
		if err := json.Unmarshal(archived["temperature"], &temperature); err == nil && temperature != nil &&
			missingOrZero(provider["temperature"]) {
			provider["temperature"] = marshalRaw(*temperature)
			changed = true
		}
		var maxTokens *float64
		if err := json.Unmarshal(archived["maxTokens"], &maxTokens); err == nil && maxTokens != nil &&
			missingOrZero(provider["maxTokens"]) {
			provider["maxTokens"] = marshalRaw(int(*maxTokens))
			changed = true
		}
		if value, ok := decodeBool(archived["useStream"]); ok {
			if _, exists := provider["stream"]; !exists {
				provider["stream"] = marshalRaw(value)
				changed = true
			}
		}
		if changed {
			providers[i] = marshalRaw(provider)
		}
	}
	local["providers"] = marshalRaw(providers)
}

// emptyString reports a missing or blank string field.
func emptyString(raw json.RawMessage) bool {
	text, ok := decodeString(raw)
	return !ok || strings.TrimSpace(text) == ""
}

// missingOrZero reports a missing number, or a zero that means unset.
func missingOrZero(raw json.RawMessage) bool {
	var number *float64
	if err := json.Unmarshal(raw, &number); err != nil || number == nil {
		return true
	}
	return *number == 0
}
