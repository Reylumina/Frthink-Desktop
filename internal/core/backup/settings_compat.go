package backup

import (
	"encoding/json"
	"fmt"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
)

// SettingsObject starts from the desktop settings JSON and adds the keys
// Android reads. Extra keys are ignored by both the desktop and Android clients.
func SettingsObject(settings models.AppSettings) map[string]any {
	dict, err := settingsObject(settings)
	if err != nil {
		panic(fmt.Errorf("backup: encode settings: %w", err))
	}
	return dict
}

// settingsObject returns the portable settings map. AppSettings contains only
// JSON-encodable fields, so an error here means a future field broke that
// invariant and must not be silently dropped from a backup.
func settingsObject(settings models.AppSettings) (map[string]any, error) {
	data, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	dict := map[string]any{}
	if err := json.Unmarshal(data, &dict); err != nil {
		return nil, err
	}
	// Strip machine-local PC Core server configuration and device token so a
	// portable backup never leaks credentials or overwrites another device's bind setup.
	for key := range dict {
		if frarchive.IsMachineLocalSettingsKey(key) {
			delete(dict, key)
		}
	}
	provider := settings.ActiveProvider()
	translationProvider := settings.TranslationProvider()
	dict["globalPreset"] = settings.GlobalPreset
	dict["aiFlavorRules"] = settings.AIFlavorRules
	dict["worldBuildInstruction"] = settings.WorldBuildInstruction
	dict["plotOutlineInstruction"] = settings.PlotOutlineInstruction
	dict["imitationInstruction"] = settings.ImitationInstruction
	dict["inputBudgetTokens"] = settings.InputBudgetTokens
	dict["outputBudgetTokens"] = settings.ReservedOutputTokens
	dict["autoConversationSummary"] = settings.AutoConversationSummary
	dict["conversationSummaryThresholdPercent"] = settings.ConversationSummaryThresholdPercent
	dict["excludeAssistantChatHistory"] = settings.ExcludeAssistantChatHistory
	dict["summaryModel"] = settings.SummaryModel
	dict["owner"] = settings.OwnerID
	dict["corpusEnabled"] = settings.CorpusEnabled
	dict["requireApproval"] = settings.RequireAgentApproval
	dict["requireWorldApproval"] = settings.RequireWorldApproval
	dict["supportModel"] = ""
	dict["availableModels"] = []string{}
	dict["modelCapabilities"] = []any{}
	dict["composerDraft"] = ""
	dict["apiConfigured"] = false
	dict["promptTokens"] = int64(0)
	dict["completionTokens"] = int64(0)
	dict["promptCacheHitTokens"] = settings.GlobalPromptCacheHitTokens
	dict["promptCacheMissTokens"] = settings.GlobalPromptCacheMissTokens
	dict["cacheMetricsRequests"] = settings.GlobalCacheMetricsRequests
	dict["credentials"] = []any{}
	dict["activeCredentialId"] = ""
	dict["agents"] = settings.Agents
	dict["skillProfiles"] = settings.SkillProfiles
	dict["readerFont"] = string(settings.ReaderFont)
	dict["aiFlavorRulesDraft"] = settings.AIFlavorRules
	promptBlocks := settings.PromptBlockPreferences
	if promptBlocks == nil {
		promptBlocks = []models.PromptBlockPreference{}
	}
	dict["promptBlocks"] = promptBlocks
	dict["streamingResponses"] = settings.StreamByDefault
	dict["darkThemeEnabled"] = settings.Theme == models.ThemeDark
	motionFPS := string(settings.MotionFrameRate)
	if motionFPS == "" {
		if settings.LimitAnimationFrameRate {
			motionFPS = string(models.MotionFPS60)
		} else {
			motionFPS = string(models.MotionFPS120)
		}
	}
	dict["motionFrameRate"] = motionFPS
	dict["writingFontSize"] = int(settings.BodyFontSize)
	dict["readingFontSize"] = int(settings.BodyFontSize)
	dict["primaryModel"] = settings.PrimaryModel
	dict["writingModel"] = settings.WritingModel
	dict["translationModel"] = settings.TranslationModel
	favoriteModels := settings.FavoriteModelIDs
	if favoriteModels == nil {
		favoriteModels = []string{}
	}
	dict["favoriteModelIds"] = favoriteModels
	dict["structureEditModel"] = settings.StructureEditModel
	dict["styleEditModel"] = settings.StyleEditModel
	dict["worldModel"] = settings.WorldModel
	dict["roleplayModel"] = settings.RoleplayModel
	dict["baseUrl"] = ""
	dict["apiKey"] = ""
	dict["temperature"] = 0.2
	dict["maxTokens"] = 4096
	dict["useStream"] = true
	applyPortableProviderSettings(dict, provider, translationProvider, settings)
	applyPortableCatalogSettings(dict, settings)
	return dict, nil
}

func applyPortableProviderSettings(
	dict map[string]any,
	provider *models.ProviderSetting,
	translationProvider *models.ProviderSetting,
	settings models.AppSettings,
) {
	if provider != nil {
		model := provider.ResolvedModel()
		if settings.PrimaryModel == "" {
			dict["primaryModel"] = model
		}
		if settings.WritingModel == "" {
			dict["writingModel"] = model
		}
		dict["baseUrl"] = provider.BaseURLForDisplay()
		effectiveModel := model
		if settings.PrimaryModel != "" {
			effectiveModel = settings.PrimaryModel
		}
		dict["apiConfigured"] = provider.BaseURLForDisplay() != "" && effectiveModel != ""
		if effectiveModel != "" {
			dict["availableModels"] = []string{effectiveModel}
		}
		dict["temperature"] = provider.Temperature
		dict["maxTokens"] = provider.MaxTokens
		dict["useStream"] = provider.Stream
	}
	if translationProvider != nil {
		tModel := translationProvider.ResolvedModel()
		dict["supportModel"] = tModel
		if settings.TranslationModel == "" {
			dict["translationModel"] = tModel
		}
	}
}

func applyPortableCatalogSettings(dict map[string]any, settings models.AppSettings) {
	skills := make([]map[string]any, 0, len(settings.Skills))
	for _, skill := range settings.Skills {
		skills = append(skills, map[string]any{
			"id": skill.ID, "name": skill.Name, "content": skill.Content,
			"prompt": skill.Content, "category": skill.Category, "enabled": skill.Enabled,
		})
	}
	dict["skills"] = skills
	worldbooks := make([]map[string]any, 0)
	for _, entry := range settings.UniverseEntries {
		if entry.Kind != models.UniverseWorldbook {
			continue
		}
		worldbooks = append(worldbooks, map[string]any{
			"id": entry.ID, "title": entry.Title, "content": entry.Body,
			"keywords": "", "enabled": entry.Enabled, "dynamic": false,
		})
	}
	dict["worldbooks"] = worldbooks
}
