package archive

import (
	"cmp"
	"slices"

	"frthink/internal/core/models"
)

// PortableProvider is the only provider shape that enters or leaves a backup.
// Scalar pointers distinguish missing fields from explicit zero values on
// import, while EncodePortableSettings always fills them so the wire shape
// stays explicit. Credential slots are deliberately absent from this type.
type PortableProvider struct {
	ID                string                         `json:"id"`
	Kind              models.ProviderKind            `json:"kind"`
	BaseURL           string                         `json:"baseURL"`
	Model             string                         `json:"model"`
	Temperature       *float64                       `json:"temperature,omitempty"`
	MaxTokens         *int                           `json:"maxTokens,omitempty"`
	Stream            *bool                          `json:"stream,omitempty"`
	Enabled           *bool                          `json:"enabled,omitempty"`
	Thinking          *bool                          `json:"thinking,omitempty"`
	ThinkingLevel     *models.ThinkingLevel          `json:"thinkingLevel,omitempty"`
	ReasoningOffStyle *models.ReasoningOffStyle      `json:"reasoningOffStyle,omitempty"`
	Preset            *models.OpenAICompatiblePreset `json:"preset,omitempty"`
	WireProtocol      *models.OpenAIWireProtocol     `json:"wireProtocol,omitempty"`
}

// PortableSkill carries both the current content key and the legacy Android
// prompt spelling.
type PortableSkill struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Content  string `json:"content"`
	Prompt   string `json:"prompt"`
	Category string `json:"category"`
	Enabled  bool   `json:"enabled"`
}

// PortableWorldbook is the flat Android worldbook alias projection.
type PortableWorldbook struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Content  string `json:"content"`
	Keywords string `json:"keywords"`
	Enabled  bool   `json:"enabled"`
	Dynamic  bool   `json:"dynamic"`
}

// portableSettingsBase holds the AppSettings fields whose portable wire name,
// type and omission rules already match desktop storage.
type portableSettingsBase models.AppSettings

// PortableSettings is the typed Android 405 / desktop portable settings
// document. Fields whose portable tag or projection differs from AppSettings
// are shadowed below; credentials and PC Core bindings never enter the wire.
type PortableSettings struct {
	portableSettingsBase
	CoreServerEnabled           bool                           `json:"coreServerEnabled,omitzero"`
	CoreServerPort              int                            `json:"coreServerPort,omitzero"`
	CoreDeviceToken             string                         `json:"coreDeviceToken,omitzero"`
	CoreBindMode                string                         `json:"coreBindMode,omitzero"`
	Providers                   []PortableProvider             `json:"providers"`
	Credentials                 []any                          `json:"credentials"`
	ActiveCredentialID          string                         `json:"activeCredentialId"`
	APIKey                      string                         `json:"apiKey"`
	Owner                       string                         `json:"owner"`
	PrimaryModel                string                         `json:"primaryModel"`
	WritingModel                string                         `json:"writingModel"`
	TranslationModel            string                         `json:"translationModel"`
	StructureEditModel          string                         `json:"structureEditModel"`
	StyleEditModel              string                         `json:"styleEditModel"`
	WorldModel                  string                         `json:"worldModel"`
	RoleplayModel               string                         `json:"roleplayModel"`
	ReaderFont                  models.ReaderFontChoice        `json:"readerFont"`
	FavoriteModelIDs            []string                       `json:"favoriteModelIds"`
	Agents                      []models.AgentProfile          `json:"agents"`
	SkillProfiles               []models.SkillProfile          `json:"skillProfiles"`
	RequireAgentApproval        bool                           `json:"requireAgentApproval,omitzero"`
	RequireApproval             bool                           `json:"requireApproval"`
	RequireWorldApproval        bool                           `json:"requireWorldApproval"`
	MotionFrameRate             string                         `json:"motionFrameRate"`
	Skills                      []PortableSkill                `json:"skills"`
	OutputBudgetTokens          int                            `json:"outputBudgetTokens"`
	StreamingResponses          bool                           `json:"streamingResponses"`
	PromptCacheHitTokens        int64                          `json:"promptCacheHitTokens"`
	PromptCacheMissTokens       int64                          `json:"promptCacheMissTokens"`
	CacheMetricsRequests        int64                          `json:"cacheMetricsRequests"`
	PromptBlocks                []models.PromptBlockPreference `json:"promptBlocks"`
	DarkThemeEnabled            bool                           `json:"darkThemeEnabled"`
	WritingFontSize             int                            `json:"writingFontSize"`
	ReadingFontSize             int                            `json:"readingFontSize"`
	AIFlavorRulesDraft          string                         `json:"aiFlavorRulesDraft"`
	SupportModel                string                         `json:"supportModel"`
	AvailableModels             []string                       `json:"availableModels"`
	ModelCapabilities           []any                          `json:"modelCapabilities"`
	ComposerDraft               string                         `json:"composerDraft"`
	APIConfigured               bool                           `json:"apiConfigured"`
	PromptTokens                int64                          `json:"promptTokens"`
	CompletionTokens            int64                          `json:"completionTokens"`
	BaseURL                     string                         `json:"baseUrl"`
	Temperature                 float64                        `json:"temperature"`
	MaxTokens                   int                            `json:"maxTokens"`
	UseStream                   bool                           `json:"useStream"`
	Worldbooks                  []PortableWorldbook            `json:"worldbooks"`
	DisableAutoUpdateCheck      bool                           `json:"disableAutoUpdateCheck,omitzero"`
	ReaderDisplayFontSize       float64                        `json:"readerDisplayFontSize,omitzero"`
	ReaderDisplayLineHeight     float64                        `json:"readerDisplayLineHeight,omitzero"`
	ReaderDisplayParagraphGap   float64                        `json:"readerDisplayParagraphGap,omitzero"`
	GlobalPromptCacheHitTokens  int64                          `json:"globalPromptCacheHitTokens,omitzero"`
	GlobalPromptCacheMissTokens int64                          `json:"globalPromptCacheMissTokens,omitzero"`
	GlobalCacheMetricsRequests  int64                          `json:"globalCacheMetricsRequests,omitzero"`
}

// EncodePortableSettings projects desktop settings into the typed portable
// wire document. It never carries keyring ids, credentials or machine-local PC
// Core bindings.
func EncodePortableSettings(settings models.AppSettings) PortableSettings {
	base := settings
	base.Providers, base.Credentials = nil, nil
	base.CoreServerEnabled, base.CoreServerPort, base.CoreDeviceToken, base.CoreBindMode = false, 0, "", ""
	provider := settings.ActiveProvider()
	translationProvider := settings.TranslationProvider()
	primaryModel, writingModel, translationModel := settings.PrimaryModel, settings.WritingModel, settings.TranslationModel
	baseURL, supportModel := "", ""
	temperature, maxTokens, useStream, apiConfigured := 0.2, 4096, true, false
	availableModels := []string{}
	if provider != nil {
		model := provider.ResolvedModel()
		primaryModel = cmp.Or(primaryModel, model)
		writingModel = cmp.Or(writingModel, model)
		baseURL = provider.BaseURLForDisplay()
		effectiveModel := cmp.Or(settings.PrimaryModel, model)
		apiConfigured = baseURL != "" && effectiveModel != ""
		if effectiveModel != "" {
			availableModels = []string{effectiveModel}
		}
		temperature, maxTokens, useStream = provider.Temperature, provider.MaxTokens, provider.Stream
	}
	if translationProvider != nil {
		tModel := translationProvider.ResolvedModel()
		supportModel = tModel
		translationModel = cmp.Or(translationModel, tModel)
	}
	promptBlocks := settings.PromptBlockPreferences
	if promptBlocks == nil {
		promptBlocks = []models.PromptBlockPreference{}
	}
	favoriteModels := nonNilStrings(settings.FavoriteModelIDs)
	motionFPS := settings.MotionFrameRate
	if motionFPS == "" {
		motionFPS = models.MotionFPS120
		if settings.LimitAnimationFrameRate {
			motionFPS = models.MotionFPS60
		}
	}
	providers := make([]PortableProvider, 0, len(settings.Providers))
	for _, item := range settings.Providers {
		providers = append(providers, newPortableProvider(item))
	}
	skills := make([]PortableSkill, 0, len(settings.Skills))
	for _, skill := range settings.Skills {
		skills = append(skills, PortableSkill{
			ID: skill.ID, Name: skill.Name, Content: skill.Content, Prompt: skill.Content,
			Category: skill.Category, Enabled: skill.Enabled,
		})
	}
	worldbooks := make([]PortableWorldbook, 0)
	for _, entry := range settings.UniverseEntries {
		if entry.Kind != models.UniverseWorldbook {
			continue
		}
		worldbooks = append(worldbooks, PortableWorldbook{
			ID: entry.ID, Title: entry.Title, Content: entry.Body, Enabled: entry.Enabled,
		})
	}
	return PortableSettings{
		portableSettingsBase: portableSettingsBase(base),
		Providers:            providers, Credentials: []any{},
		ActiveCredentialID: "", APIKey: "", Owner: settings.OwnerID,
		PrimaryModel: primaryModel, WritingModel: writingModel, TranslationModel: translationModel,
		StructureEditModel: settings.StructureEditModel, StyleEditModel: settings.StyleEditModel,
		WorldModel: settings.WorldModel, RoleplayModel: settings.RoleplayModel,
		ReaderFont: settings.ReaderFont, FavoriteModelIDs: favoriteModels, Agents: settings.Agents,
		SkillProfiles:        settings.SkillProfiles,
		RequireAgentApproval: settings.RequireAgentApproval, RequireApproval: settings.RequireAgentApproval,
		RequireWorldApproval: settings.RequireWorldApproval, MotionFrameRate: string(motionFPS),
		Skills: skills, OutputBudgetTokens: settings.ReservedOutputTokens, StreamingResponses: settings.StreamByDefault,
		PromptCacheHitTokens: settings.GlobalPromptCacheHitTokens, PromptCacheMissTokens: settings.GlobalPromptCacheMissTokens,
		CacheMetricsRequests: settings.GlobalCacheMetricsRequests,
		PromptBlocks:         promptBlocks, DarkThemeEnabled: settings.Theme == models.ThemeDark,
		WritingFontSize: int(settings.BodyFontSize), ReadingFontSize: int(settings.BodyFontSize),
		AIFlavorRulesDraft: settings.AIFlavorRules, SupportModel: supportModel, AvailableModels: availableModels,
		ModelCapabilities: []any{}, ComposerDraft: "",
		APIConfigured: apiConfigured, PromptTokens: 0, CompletionTokens: 0,
		BaseURL: baseURL, Temperature: temperature, MaxTokens: maxTokens, UseStream: useStream,
		Worldbooks: worldbooks, DisableAutoUpdateCheck: settings.DisableAutoUpdateCheck,
		ReaderDisplayFontSize: settings.ReaderDisplayFontSize, ReaderDisplayLineHeight: settings.ReaderDisplayLineHeight,
		ReaderDisplayParagraphGap:   settings.ReaderDisplayParagraphGap,
		GlobalPromptCacheHitTokens:  settings.GlobalPromptCacheHitTokens,
		GlobalPromptCacheMissTokens: settings.GlobalPromptCacheMissTokens,
		GlobalCacheMetricsRequests:  settings.GlobalCacheMetricsRequests,
	}
}

func newPortableProvider(provider models.ProviderSetting) PortableProvider {
	return PortableProvider{
		ID: provider.ID, Kind: provider.Kind, BaseURL: provider.BaseURL, Model: provider.Model,
		Temperature: new(provider.Temperature), MaxTokens: new(provider.MaxTokens),
		Stream: new(provider.Stream), Enabled: new(provider.Enabled),
		Thinking: clonePointer(provider.Thinking), ThinkingLevel: clonePointer(provider.ThinkingLevel),
		ReasoningOffStyle: clonePointer(provider.ReasoningOffStyle),
		Preset:            clonePointer(provider.Preset), WireProtocol: clonePointer(provider.WireProtocol),
	}
}

func (p PortableProvider) providerSetting() models.ProviderSetting {
	return models.ProviderSetting{
		ID: p.ID, Kind: p.Kind, BaseURL: p.BaseURL, Model: p.Model,
		Thinking: p.Thinking, ThinkingLevel: p.ThinkingLevel,
		ReasoningOffStyle: p.ReasoningOffStyle, Preset: p.Preset, WireProtocol: p.WireProtocol,
		Temperature: valueOrZero(p.Temperature), MaxTokens: valueOrZero(p.MaxTokens),
		Stream: valueOrZero(p.Stream), Enabled: valueOrZero(p.Enabled),
	}
}

func clonePointer[T any](value *T) *T {
	if value == nil {
		return nil
	}
	return new(*value)
}

func valueOrZero[T any](value *T) T {
	if value == nil {
		var zero T
		return zero
	}
	return *value
}

type corpusOrigin struct {
	ProjectID string `json:"projectId"`
}

// PortableCorpusEntry is one entry in the shared Android corpus node.
type PortableCorpusEntry struct {
	ID        string         `json:"id"`
	Source    string         `json:"source"`
	Origins   []corpusOrigin `json:"origins"`
	Title     string         `json:"title"`
	Text      string         `json:"text"`
	Category  string         `json:"category"`
	Tags      []string       `json:"tags"`
	CreatedAt int64          `json:"createdAt"`
	UpdatedAt int64          `json:"updatedAt"`
}

// PortableCorpusNode is the Android corpusLibrary shape used by full backups.
type PortableCorpusNode struct {
	ID              string                `json:"id"`
	Name            string                `json:"name"`
	Enabled         bool                  `json:"enabled"`
	Collections     []PortableCorpusNode  `json:"collections"`
	Revision        int64                 `json:"revision"`
	Rules           string                `json:"rules"`
	Entries         []PortableCorpusEntry `json:"entries"`
	ProcessedKeys   []string              `json:"processedKeys"`
	DeletedTextKeys []string              `json:"deletedTextKeys"`
	ClassifiedKeys  []string              `json:"classifiedKeys"`
}

// BackupCorpusNode renders desktop corpus libraries in the shared Android node
// shape. It returns nil when there is nothing to export.
func BackupCorpusNode(settings models.AppSettings) *PortableCorpusNode {
	if len(settings.CorpusLibraries) == 0 {
		return nil
	}
	collections := make([]PortableCorpusNode, 0, len(settings.CorpusLibraries))
	for _, library := range settings.CorpusLibraries {
		entries := make([]PortableCorpusEntry, 0, len(library.Entries))
		for _, entry := range library.Entries {
			entries = append(entries, PortableCorpusEntry{
				ID: entry.ID, Source: entry.Source, Origins: []corpusOrigin{},
				Title: entry.Title, Text: entry.Text, Category: entry.Category,
				Tags: nonNilStrings(entry.Tags),
			})
		}
		collections = append(collections, PortableCorpusNode{
			ID: library.ID, Name: library.Name, Enabled: library.Enabled,
			Collections: []PortableCorpusNode{}, Rules: library.Rules,
			ProcessedKeys:   nonNilStrings(library.ProcessedKeys),
			DeletedTextKeys: nonNilStrings(library.DeletedTextKeys),
			ClassifiedKeys:  nonNilStrings(library.ClassifiedKeys),
			Entries:         entries,
		})
	}
	return &PortableCorpusNode{
		ID: "desktop-corpus", Name: "本机语料库", Enabled: settings.CorpusEnabled,
		Collections: collections, Entries: []PortableCorpusEntry{},
		ProcessedKeys: []string{}, DeletedTextKeys: []string{}, ClassifiedKeys: []string{},
	}
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return slices.Clone(values)
}
