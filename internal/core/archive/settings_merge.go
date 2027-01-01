package archive

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	jsonv2 "encoding/json/v2"

	"frthink/internal/core/models"
)

type skillPatch struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Content  *string `json:"content"`
	Prompt   *string `json:"prompt"`
	Category string  `json:"category"`
	Enabled  bool    `json:"enabled"`
}

type worldbookPatch struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Content string `json:"content"`
	Enabled *bool  `json:"enabled"`
}

type settingsBase models.AppSettings

// settingsOverlay starts from the local settings prototype so a missing JSON
// member keeps the local value while an explicit false, zero or empty value
// wins. Fields with aliases, presence-sensitive lists or custom merge rules
// decode through typed pointers; unknown future members are ignored.
type settingsOverlay struct {
	settingsBase
	Providers                   *[]PortableProvider             `json:"providers"`
	ActiveProviderID            *string                         `json:"activeProviderID"`
	Skills                      *[]skillPatch                   `json:"skills"`
	StyleLibrary                *models.StyleLibrary            `json:"styleLibrary"`
	CorpusLibraries             *[]models.CorpusLibrary         `json:"corpusLibraries"`
	UniverseEntries             *[]models.UniverseEntry         `json:"universeEntries"`
	Worldbooks                  *[]worldbookPatch               `json:"worldbooks"`
	UsageResetFloors            *map[string]int                 `json:"usageResetFloors"`
	GlobalPresetItems           *[]models.GlobalPresetItem      `json:"globalPresetItems"`
	AIFlavorRuleItems           *[]models.AIFlavorRule          `json:"aiFlavorRuleItems"`
	PromptBlockPreferences      *[]models.PromptBlockPreference `json:"promptBlockPreferences"`
	PromptBlocks                *[]models.PromptBlockPreference `json:"promptBlocks"`
	StreamByDefault             *bool                           `json:"streamByDefault"`
	StreamingResponses          *bool                           `json:"streamingResponses"`
	RequireAgentApproval        *bool                           `json:"requireAgentApproval"`
	RequireApproval             *bool                           `json:"requireApproval"`
	ReservedOutputTokens        *int                            `json:"reservedOutputTokens"`
	OutputBudgetTokens          *int                            `json:"outputBudgetTokens"`
	GlobalPromptCacheHitTokens  *int64                          `json:"globalPromptCacheHitTokens"`
	PromptCacheHitTokens        *int64                          `json:"promptCacheHitTokens"`
	GlobalPromptCacheMissTokens *int64                          `json:"globalPromptCacheMissTokens"`
	PromptCacheMissTokens       *int64                          `json:"promptCacheMissTokens"`
	GlobalCacheMetricsRequests  *int64                          `json:"globalCacheMetricsRequests"`
	CacheMetricsRequests        *int64                          `json:"cacheMetricsRequests"`
	PrimaryModel                *string                         `json:"primaryModel"`
	WritingModel                *string                         `json:"writingModel"`
	BaseURL                     *string                         `json:"baseUrl"`
	Temperature                 *float64                        `json:"temperature"`
	MaxTokens                   *float64                        `json:"maxTokens"`
	UseStream                   *bool                           `json:"useStream"`
}

// ApplyBackupSettings overlays one archive settings object onto dst without
// writing the settings file. Secrets and credential ids stay local, legacy
// aliases fold into the current shape, flat providers are filled in, and the
// active provider is reconciled. The caller commits the result once.
func ApplyBackupSettings(dst *models.AppSettings, raw []byte) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	machine := dst.Clone()
	overlay := settingsOverlay{settingsBase: settingsBase(dst.Clone())}
	if err := jsonv2.Unmarshal(raw, &overlay); err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	next := models.AppSettings(overlay.settingsBase)
	if len(next.Agents) == 0 {
		next.Agents = machine.Agents
	}
	if len(next.SkillProfiles) == 0 {
		next.SkillProfiles = machine.SkillProfiles
	}
	if len(next.ChatShortcuts) == 0 {
		next.ChatShortcuts = machine.ChatShortcuts
	}
	applyAliases(&next, &overlay)
	applyLegacyLists(&next, &overlay)
	applyProviderSettings(&next, &overlay, &machine)
	restoreMachineLocal(&next, &machine)
	next.Normalize()
	applyLegacyRuleItems(&next, &overlay)
	*dst = next
	return nil
}

func applyAliases(dst *models.AppSettings, patch *settingsOverlay) {
	if patch.ActiveProviderID != nil && *patch.ActiveProviderID != "" {
		dst.ActiveProviderID = *patch.ActiveProviderID
	}
	applyAlias(&dst.StreamByDefault, patch.StreamByDefault, patch.StreamingResponses)
	applyAlias(&dst.RequireAgentApproval, patch.RequireAgentApproval, patch.RequireApproval)
	applyAlias(&dst.ReservedOutputTokens, patch.ReservedOutputTokens, patch.OutputBudgetTokens)
	applyAlias(&dst.GlobalPromptCacheHitTokens, patch.GlobalPromptCacheHitTokens, patch.PromptCacheHitTokens)
	applyAlias(&dst.GlobalPromptCacheMissTokens, patch.GlobalPromptCacheMissTokens, patch.PromptCacheMissTokens)
	applyAlias(&dst.GlobalCacheMetricsRequests, patch.GlobalCacheMetricsRequests, patch.CacheMetricsRequests)
	if patch.PromptBlockPreferences != nil {
		dst.PromptBlockPreferences = slices.Clone(*patch.PromptBlockPreferences)
	} else if patch.PromptBlocks != nil {
		dst.PromptBlockPreferences = slices.Clone(*patch.PromptBlocks)
	}
	applyPtr(&dst.PrimaryModel, patch.PrimaryModel)
	applyPtr(&dst.WritingModel, patch.WritingModel)
}

func applyLegacyLists(dst *models.AppSettings, patch *settingsOverlay) {
	applyLegacyContentLists(dst, patch)
	applyLegacyLibraryLists(dst, patch)
}

func applyLegacyContentLists(dst *models.AppSettings, patch *settingsOverlay) {
	if patch.Skills != nil && len(*patch.Skills) > 0 {
		dst.Skills = convertLegacySkills(*patch.Skills)
	}
	if patch.GlobalPresetItems != nil && len(*patch.GlobalPresetItems) > 0 {
		dst.GlobalPresetItems = slices.Clone(*patch.GlobalPresetItems)
	}
	if patch.AIFlavorRuleItems != nil && len(*patch.AIFlavorRuleItems) > 0 {
		dst.AIFlavorRuleItems = slices.Clone(*patch.AIFlavorRuleItems)
	}
}

func convertLegacySkills(items []skillPatch) []models.Skill {
	skills := make([]models.Skill, 0, len(items))
	for _, item := range items {
		content := ""
		if item.Content != nil {
			content = *item.Content
		} else if item.Prompt != nil {
			content = *item.Prompt
		}
		skills = append(skills, models.Skill{
			ID: item.ID, Name: item.Name, Category: item.Category,
			Content: content, Enabled: item.Enabled,
		})
	}
	return skills
}

func applyLegacyLibraryLists(dst *models.AppSettings, patch *settingsOverlay) {
	if patch.StyleLibrary != nil {
		dst.StyleLibrary = patch.StyleLibrary.Clone()
	}
	if patch.UsageResetFloors != nil {
		dst.UsageResetFloors = *patch.UsageResetFloors
	}
	if patch.CorpusLibraries != nil && corpusHasEntries(*patch.CorpusLibraries) {
		dst.CorpusLibraries = slices.Clone(*patch.CorpusLibraries)
	}
	if patch.Worldbooks != nil {
		mergeWorldbooks(&dst.UniverseEntries, *patch.Worldbooks)
	}
	if patch.UniverseEntries != nil {
		mergeUniverseEntries(&dst.UniverseEntries, *patch.UniverseEntries)
	}
}

func applyProviderSettings(dst *models.AppSettings, patch *settingsOverlay, machine *models.AppSettings) {
	local := dst.Providers
	var archived []PortableProvider
	if patch.Providers != nil {
		archived = *patch.Providers
	}
	providers := mergeProviders(local, archived)
	baseURL := valueOrZero(patch.BaseURL)
	primaryModel := valueOrZero(patch.PrimaryModel)
	if primaryModel == "" && patch.WritingModel != nil {
		primaryModel = valueOrZero(patch.WritingModel)
	}
	if len(providers) == 0 && (strings.TrimSpace(baseURL) != "" || strings.TrimSpace(primaryModel) != "") {
		providers = []PortableProvider{{ID: "android-default", Kind: models.ProviderOpenAICompatible}}
		dst.ActiveProviderID = "android-default"
	}
	applyFlatProviders(providers, dst.ActiveProviderID, local, patch, baseURL, primaryModel)
	dst.Providers = BindLocalCredentials(providers, local)
	dst.ActiveProviderID = reconcileActiveProvider(dst.Providers, dst.ActiveProviderID, machine.ActiveProviderID)
}

func applyFlatProviders(
	providers []PortableProvider,
	activeID string,
	local []models.ProviderSetting,
	patch *settingsOverlay,
	baseURL, primaryModel string,
) {
	for i := range providers {
		provider := &providers[i]
		if provider.ID != activeID {
			continue
		}
		applyFlatProviderEndpoint(provider, local, baseURL, primaryModel)
		applyFlatProviderOptions(provider, patch)
	}
}

func applyFlatProviderEndpoint(provider *PortableProvider, local []models.ProviderSetting, baseURL, primaryModel string) {
	noCreds := localCredentialID(local, provider.ID) == ""
	if flatEndpointShouldOverride(baseURL, provider.BaseURL, noCreds, isDefaultProviderBaseURL(provider.Kind, provider.BaseURL)) {
		provider.BaseURL = baseURL
	}
	if flatEndpointShouldOverride(primaryModel, provider.Model, noCreds, isDefaultProviderModel(provider.Kind, provider.Model)) {
		provider.Model = primaryModel
	}
}

func isDefaultProviderBaseURL(kind models.ProviderKind, raw string) bool {
	current := strings.TrimRight(strings.TrimSpace(raw), "/")
	if current == "" {
		return true
	}
	defaultBase := strings.TrimRight(kind.DefaultBaseURL(), "/")
	return defaultBase != "" && strings.EqualFold(current, defaultBase)
}

func isDefaultProviderModel(kind models.ProviderKind, raw string) bool {
	current := strings.TrimSpace(raw)
	if current == "" {
		return true
	}
	defaultModel := kind.DefaultModel()
	return defaultModel != "" && current == defaultModel
}

func flatEndpointShouldOverride(incoming, current string, noCreds, isDefault bool) bool {
	if incoming == "" {
		return false
	}
	if strings.TrimSpace(current) == "" {
		return true
	}
	return noCreds && isDefault
}

func applyFlatProviderOptions(provider *PortableProvider, patch *settingsOverlay) {
	if patch.Temperature != nil && valueOrZero(provider.Temperature) == 0 {
		provider.Temperature = new(*patch.Temperature)
	}
	if patch.MaxTokens != nil && valueOrZero(provider.MaxTokens) == 0 {
		provider.MaxTokens = new(int(*patch.MaxTokens))
	}
	if patch.UseStream != nil && provider.Stream == nil {
		provider.Stream = new(*patch.UseStream)
	}
}

// mergeProviders replaces the local provider list with the archive's portable
// records, or projects the local records when the archive carries none.
func mergeProviders(local []models.ProviderSetting, archived []PortableProvider) []PortableProvider {
	if len(archived) > 0 {
		return slices.Clone(archived)
	}
	out := make([]PortableProvider, len(local))
	for i, provider := range local {
		out[i] = newPortableProvider(provider)
	}
	return out
}

// BindLocalCredentials attaches each machine-local credential id to the
// provider with the same stable id; foreign bindings are dropped and new
// providers stay unbound.
func BindLocalCredentials(providers []PortableProvider, local []models.ProviderSetting) []models.ProviderSetting {
	out := make([]models.ProviderSetting, len(providers))
	for i, portable := range providers {
		provider := portable.providerSetting()
		provider.CredentialID = ""
		if provider.ID != "" {
			provider.CredentialID = localCredentialID(local, provider.ID)
		}
		out[i] = provider
	}
	return out
}

func localCredentialID(local []models.ProviderSetting, id string) string {
	if id == "" {
		return ""
	}
	credentialID := ""
	for _, provider := range local {
		if provider.ID == id && provider.CredentialID != "" {
			credentialID = provider.CredentialID
		}
	}
	return credentialID
}

func reconcileActiveProvider(providers []models.ProviderSetting, active, local string) string {
	contains := func(id string) bool {
		return slices.ContainsFunc(providers, func(provider models.ProviderSetting) bool {
			return provider.ID == id
		})
	}
	if contains(active) {
		return active
	}
	if contains(local) {
		return local
	}
	if len(providers) > 0 {
		return providers[0].ID
	}
	return ""
}

func restoreMachineLocal(dst, machine *models.AppSettings) {
	dst.OwnerID, dst.Theme, dst.BodyFontSize = machine.OwnerID, machine.Theme, machine.BodyFontSize
	dst.LimitAnimationFrameRate, dst.HapticsEnabled = machine.LimitAnimationFrameRate, machine.HapticsEnabled
	dst.CoreServerEnabled, dst.CoreServerPort = machine.CoreServerEnabled, machine.CoreServerPort
	dst.CoreBindMode, dst.CoreDeviceToken = machine.CoreBindMode, machine.CoreDeviceToken
	dst.Credentials = slices.Clone(machine.Credentials)
}

func applyLegacyRuleItems(dst *models.AppSettings, patch *settingsOverlay) {
	if patch.GlobalPresetItems == nil && strings.TrimSpace(dst.GlobalPreset) != "" &&
		(len(dst.GlobalPresetItems) == 0 ||
			(len(dst.GlobalPresetItems) == 1 && dst.GlobalPresetItems[0].ID == "official-compliance-default")) {
		dst.GlobalPresetItems = models.MigrateLegacyGlobalPreset(dst.GlobalPreset)
	} else if len(dst.GlobalPresetItems) == 0 {
		dst.GlobalPresetItems = models.MigrateLegacyGlobalPreset(dst.GlobalPreset)
	}
	if patch.AIFlavorRuleItems == nil && len(dst.AIFlavorRuleItems) == 0 && strings.TrimSpace(dst.AIFlavorRules) != "" {
		dst.AIFlavorRuleItems = models.MigrateLegacyAIFlavorRules(dst.AIFlavorRules)
	}
}

func mergeWorldbooks(dst *[]models.UniverseEntry, items []worldbookPatch) {
	for _, item := range items {
		if strings.TrimSpace(item.Title) == "" || strings.TrimSpace(item.Content) == "" {
			continue
		}
		id := item.ID
		if id == "" {
			id = models.NewID()
		}
		if slices.ContainsFunc(*dst, func(entry models.UniverseEntry) bool { return entry.ID == id }) {
			continue
		}
		enabled := true
		if item.Enabled != nil {
			enabled = *item.Enabled
		}
		*dst = append(*dst, models.UniverseEntry{
			ID: id, Title: item.Title, Body: item.Content,
			Kind: models.UniverseWorldbook, Enabled: enabled, UpdatedAt: models.Now(),
		})
	}
}

func mergeUniverseEntries(dst *[]models.UniverseEntry, incoming []models.UniverseEntry) {
	for _, entry := range incoming {
		if entry.ID != "" && slices.ContainsFunc(*dst, func(existing models.UniverseEntry) bool {
			return existing.ID == entry.ID
		}) {
			continue
		}
		*dst = append(*dst, entry)
	}
}

// MergeUniverseEntries appends entries whose ids are not already present in dst
// and reports whether dst changed.
func MergeUniverseEntries(dst *models.AppSettings, entries []models.UniverseEntry) bool {
	changed := false
	for _, entry := range entries {
		if slices.ContainsFunc(dst.UniverseEntries, func(existing models.UniverseEntry) bool {
			return existing.ID == entry.ID
		}) {
			continue
		}
		dst.UniverseEntries = append(dst.UniverseEntries, entry)
		changed = true
	}
	return changed
}

func applyPtr[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}

func applyAlias[T any](dst *T, primary, alias *T) {
	if primary != nil {
		*dst = *primary
	} else if alias != nil {
		*dst = *alias
	}
}

func corpusHasEntries(libraries []models.CorpusLibrary) bool {
	return slices.ContainsFunc(libraries, func(library models.CorpusLibrary) bool {
		return len(library.Entries) > 0
	})
}

func (n PortableCorpusNode) toLibraries() []models.CorpusLibrary {
	var out []models.CorpusLibrary
	if len(n.Entries) > 0 || (len(n.Collections) == 0 && (n.ID != "" || n.Name != "")) {
		entries := make([]models.CorpusEntry, 0, len(n.Entries))
		for _, raw := range n.Entries {
			source := raw.Source
			if source == "" && len(raw.Origins) > 0 {
				source = raw.Origins[0].ProjectID
			}
			entries = append(entries, models.CorpusEntry{
				ID: raw.ID, Title: raw.Title, Text: raw.Text, Category: raw.Category,
				Tags: raw.Tags, Source: source,
			})
		}
		out = append(out, models.CorpusLibrary{
			ID:      cmp.Or(strings.TrimSpace(n.ID), "imported-corpus"),
			Name:    cmp.Or(strings.TrimSpace(n.Name), "导入语料库"),
			Entries: entries, Enabled: n.Enabled, Rules: n.Rules,
			ProcessedKeys: n.ProcessedKeys, DeletedTextKeys: n.DeletedTextKeys,
			ClassifiedKeys: n.ClassifiedKeys,
		})
	}
	for _, child := range n.Collections {
		out = append(out, child.toLibraries()...)
	}
	return out
}

// MergeBackupCorpus folds one archived corpus node into dst. A library with a
// new id is appended; a library with an existing id only gains entries whose ids
// are new. It reports whether dst changed and normalizes dst only when it did.
func MergeBackupCorpus(dst *models.AppSettings, raw []byte) (bool, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return false, nil
	}
	var node PortableCorpusNode
	if err := jsonv2.Unmarshal(raw, &node); err != nil {
		return false, fmt.Errorf("corpus: %w", err)
	}
	libraries := node.toLibraries()
	if len(libraries) == 0 {
		return false, nil
	}
	changed := false
	for _, imported := range libraries {
		if mergeCorpusLibrary(dst, imported) {
			changed = true
		}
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

func mergeCorpusLibrary(dst *models.AppSettings, imported models.CorpusLibrary) bool {
	if imported.ID == "" || len(imported.Entries) == 0 {
		return false
	}
	changed := false
	if imported.Enabled && !dst.CorpusEnabled {
		dst.CorpusEnabled = true
		changed = true
	}
	index := slices.IndexFunc(dst.CorpusLibraries, func(library models.CorpusLibrary) bool {
		return library.ID == imported.ID
	})
	if index < 0 {
		dst.CorpusLibraries = append(dst.CorpusLibraries, imported)
		return true
	}
	merged := mergeCorpusEntries(dst, index, imported.Entries)
	return changed || merged
}

func mergeCorpusEntries(dst *models.AppSettings, libraryIndex int, entries []models.CorpusEntry) bool {
	changed := false
	for _, entry := range entries {
		if entry.ID == "" || slices.ContainsFunc(dst.CorpusLibraries[libraryIndex].Entries, func(existing models.CorpusEntry) bool {
			return existing.ID == entry.ID
		}) {
			continue
		}
		dst.CorpusLibraries[libraryIndex].Entries = append(dst.CorpusLibraries[libraryIndex].Entries, entry)
		changed = true
	}
	return changed
}
