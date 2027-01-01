package archive

import (
	"fmt"
	"slices"
	"strings"

	"frthink/internal/core/models"
)

func validateSnapshotSchemaVersion(version int) error {
	if version < 0 || version > SnapshotSchemaVersion {
		return fmt.Errorf("项目数据版本不受支持：%d", version)
	}
	return nil
}

func importProject(item ProjectBackup) Backup {
	project := models.NewProject(item.Title)
	return importProjectInto(project, item)
}

func importProjectWithID(item ProjectBackup, id string) Backup {
	project := models.NewProject(item.Title)
	project.ID = id
	project.BranchRootID = id
	return importProjectInto(project, item)
}

func importProjectInto(project models.Project, item ProjectBackup) Backup {
	project.Synopsis = item.Synopsis
	project.BranchOrder = item.BranchOrder
	if item.TrashedAt > 0 {
		project.TrashedAt = new(models.DateFromMillis(item.TrashedAt))
	}
	if item.CoverImageBase64 != "" {
		project.CoverImagePayload = new(item.CoverImageBase64)
	}
	payload := models.NewProjectPayload()
	payload.Manuscript = item.Snapshot.AuthoritativeBody
	if payload.Manuscript == "" {
		payload.Manuscript = item.Snapshot.Manuscript
	}
	payload.Chapters = item.Snapshot.Chapters
	payload.Messages = importMessages(item.Snapshot.Messages, item.Snapshot.DeletedChatMessageIDs)
	payload.World = importWorld(item.Snapshot)
	payload.AssistantSupplement = item.Snapshot.ProjectAssistantPrompt
	if payload.AssistantSupplement == "" {
		payload.AssistantSupplement = item.Snapshot.AssistantSupplement
	}
	payload.ContinuationAnchor = item.Snapshot.ContinuationAnchorOffset
	payload.ContinuationAnchorPrefixHash = item.Snapshot.ContinuationAnchorPrefixHash
	payload.SceneBoundaryOffset = item.Snapshot.SceneBoundaryOffset
	payload.BodyPromptSendWhole = item.Snapshot.BodyPromptSendWhole
	if item.Snapshot.BodyPromptTailCodePoints > 0 {
		payload.BodyPromptTailCodePoints = item.Snapshot.BodyPromptTailCodePoints
	}
	payload.BodyPromptStartCodePoint = item.Snapshot.BodyPromptStartCodePoint
	payload.BodyPromptEndCodePoint = item.Snapshot.BodyPromptEndCodePoint
	payload.ReaderOffset = item.Snapshot.ReaderOffset
	payload.ReaderBookmarkOffset = item.Snapshot.ReaderBookmarkOffset
	payload.ReaderBookmarks = slices.Clone(item.Snapshot.ReaderBookmarks)
	payload.NarrativeSyncOffset = item.Snapshot.NarrativeSyncOffset
	payload.EnabledUniverseEntryIDs = item.Snapshot.EnabledUniverseEntryIDs
	payload.SharedSourceIDs = slices.Clone(item.Snapshot.SharedSourceIDs)
	payload.LocalSourceDocuments = slices.Clone(item.Snapshot.LocalSourceDocuments)
	payload.ComposerDraft = item.Snapshot.ComposerDraft
	payload.DeletedChatMessageIDs = item.Snapshot.DeletedChatMessageIDs
	payload.RequestSnapshots = importRequestSnapshots(item.Snapshot.RequestSnapshots)
	payload.BodyAppendReceipts = item.Snapshot.BodyAppendReceipts
	payload.LastBodyAppendUndo = item.Snapshot.LastBodyAppendUndo
	payload.LastBodyAppendRedo = item.Snapshot.LastBodyAppendRedo
	payload.GeneratingMessageID = cloneArchivePtr(item.Snapshot.GeneratingMessageID)
	payload.InterruptedMessageIDs = slices.Clone(item.Snapshot.InterruptedMessageIDs)
	payload.OnlineDistillationCheckpoint = item.Snapshot.OnlineDistillationCheckpoint
	payload.WorldVersions = cloneArchiveWorldVersions(item.Snapshot.WorldVersions)
	for i := range payload.WorldVersions {
		payload.WorldVersions[i].World.Normalize()
	}
	payload.TranslationManualMode = item.Snapshot.TranslationManualMode
	payload.TranslationTypeset = cloneArchivePtr(item.Snapshot.TranslationTypeset)
	payload.TranslationChineseQuotes = item.Snapshot.TranslationChineseQuotes
	payload.TranslationBookmarkRow = cloneArchivePtr(item.Snapshot.TranslationBookmarkRow)
	payload.TranslationGlossary = models.CloneGlossary([]models.TranslationGlossaryEntry(item.Snapshot.TranslationGlossary))
	payload.SelectedStyleSkillID = item.Snapshot.SelectedStyleSkillID
	payload.WritingPlan = models.ClonePlan(item.Snapshot.WritingPlan)
	payload.WritingPlans = models.ClonePlans(item.Snapshot.WritingPlans)
	payload.Normalize()
	translations := make([]models.TranslationSegment, 0, len(item.Translations))
	for _, raw := range item.Translations {
		if segment, ok := importArchivedTranslation(raw); ok {
			segment.Project = project.ID
			translations = append(translations, segment)
		}
	}
	return Backup{
		Project:         project,
		Payload:         payload,
		UniverseEntries: importUniverse(item.UniverseEntries),
		SourceText:      item.SourceText,
		Translations:    translations,
		Narrative:       item.Narrative,
		StoryGraph:      item.StoryGraph,
		RoleplayArchive: item.RoleplayArchive,
	}
}

func importMessages(messages []archiveMessage, deleted []string) []models.ChatMessage {
	tombstones := make(map[string]bool, len(deleted))
	for _, id := range deleted {
		tombstones[id] = true
	}
	out := make([]models.ChatMessage, 0, len(messages))
	for _, raw := range messages {
		if raw.ID == "" || tombstones[raw.ID] {
			continue
		}
		out = append(out, importMessage(raw))
	}
	return out
}

func importMessage(raw archiveMessage) models.ChatMessage {
	variants, selected := importMessageVariants(raw)
	return models.ChatMessage{
		ID:                raw.ID,
		Role:              importMessageRole(raw.Kind),
		Variants:          variants,
		SelectedVariant:   selected,
		CreatedAt:         importMessageCreatedAt(raw),
		Model:             importMessageModel(raw, selected),
		VariantReasonings: append([]string(nil), raw.VariantReasonings...),
		ContextMode:       raw.ContextMode,
		PrunedSummary:     raw.PrunedSummary,
		Enhanced:          raw.Enhanced,
		NPCNotes:          importMessageNPCNotes(raw, selected),
		WritingPlanDraft:  models.ClonePlan(raw.WritingPlanDraft),
	}
}

func importMessageRole(kind string) models.ChatRole {
	switch strings.ToUpper(kind) {
	case "ASSISTANT":
		return models.RoleAssistant
	case "SYSTEM":
		return models.RoleSystem
	default:
		return models.RoleUser
	}
}

func importMessageVariants(raw archiveMessage) ([]string, int) {
	variants := make([]string, 0, len(raw.Versions))
	selected := 0
	for index, version := range raw.Versions {
		if version.ID == raw.ActiveVersionID {
			selected = index
		}
		variants = append(variants, version.Content)
	}
	if len(variants) == 0 {
		return []string{raw.Content}, 0
	}
	if selected >= len(variants) {
		selected = len(variants) - 1
	}
	return variants, selected
}

func importMessageCreatedAt(raw archiveMessage) models.Date {
	if len(raw.Versions) > 0 && raw.Versions[0].CreatedAt > 0 {
		return models.DateFromMillis(raw.Versions[0].CreatedAt)
	}
	return models.Now()
}

func importMessageNPCNotes(raw archiveMessage, selected int) []string {
	npcNotes := append([]string(nil), raw.NPCNotes...)
	if selected >= 0 && selected < len(raw.Versions) && raw.Versions[selected].NPCNotes != nil {
		npcNotes = append([]string(nil), raw.Versions[selected].NPCNotes...)
	}
	return npcNotes
}

func importMessageModel(raw archiveMessage, selected int) *string {
	switch {
	case raw.ModelID != "":
		return new(raw.ModelID)
	case selected >= 0 && selected < len(raw.Versions) && raw.Versions[selected].ModelID != "":
		return new(raw.Versions[selected].ModelID)
	case raw.Model != nil:
		return new(*raw.Model)
	default:
		return nil
	}
}

func importWorld(s snapshot) models.WorldBook {
	world := models.NewWorldBook()
	world.Setting = s.World.Setting
	world.CurrentState = s.World.CurrentState
	world.PlotOutline = s.World.PlotOutline
	world.StyleTemplate = s.World.ImitationTemplate
	world.StyleNotes = s.World.StyleNotes
	world.Relationships = s.World.Relationships
	world.OpenThreads = s.World.OpenThreads
	world.ActiveEpistemicGaps = s.World.ActiveEpistemicGaps
	world.LastStateSyncOffset = s.World.LastStateSyncOffset
	world.Corpus = s.World.Corpus
	world.CharacterSummaries = s.World.CharacterSummaries
	world.MaterialChunkHashes = s.World.MaterialChunkHashes
	world.MaterialSourceProgress = s.World.MaterialSourceProgress
	world.LastRefreshedAt = s.World.LastRefreshedAt
	world.RefreshedUpTo = s.World.RefreshedUpTo
	world.AnalysisSourceHash = s.World.AnalysisSourceHash
	world.AnalysisSegmentCount = s.World.AnalysisSegmentCount
	world.CompletedAnalysisSegments = s.World.CompletedAnalysisSegments
	world.AnalysisSourceCodePointCount = s.World.AnalysisSourceCodePointCount
	world.AnalysisSegments = s.World.AnalysisSegments
	world.AnalysisMergedDraft = s.World.AnalysisMergedDraft
	world.AnalysisMergedCards = s.World.AnalysisMergedCards
	world.AnalysisCharacterBaselineSHA256 = s.World.AnalysisCharacterBaselineSHA256
	world.AnalysisWorldMaterialSHA256 = s.World.AnalysisWorldMaterialSHA256
	world.AnalysisWorldRefreshComplete = s.World.AnalysisWorldRefreshComplete
	world.DistillInstruction = s.World.DistillInstruction
	world.EvidenceFacts = models.CloneWorldEvidenceFacts(s.World.EvidenceFacts)
	if len(s.CharacterGroups) > 0 {
		world.CharacterGroups = s.CharacterGroups
	} else {
		world.CharacterGroups = s.World.CharacterGroups
	}
	world.Characters = importCharacters(s.CharacterCards, s.World.Characters)
	world.WorldbookEntries = importWorldbooks(s.Worldbooks)
	world.Events = s.World.PlotEvents
	world.LongTermRules = s.ConversationSummary.Content
	world.SummarySourceMessageKeys = s.ConversationSummary.SourceMessageKeys
	world.SummarySourceHash = s.ConversationSummary.SourceHash
	world.SummaryEnabled = s.ConversationSummary.Content != ""
	if s.ConversationSummary.Enabled != nil {
		world.SummaryEnabled = *s.ConversationSummary.Enabled
	}
	world.SummaryUpdatedAt = s.ConversationSummary.UpdatedAt
	world.SummaryRulesVersion = s.ConversationSummary.RulesVersion
	world.SummaryPreviousRevisions = s.ConversationSummary.PreviousRevisions
	for _, key := range world.SummarySourceMessageKeys {
		if id := (models.SummaryKey{}).MessageID(key); id != "" {
			world.SummarizedMessageIDs = append(world.SummarizedMessageIDs, id)
		}
	}
	world.Normalize()
	return world
}

func importCharacters(cards []archiveCharacter, fallback []string) []models.CharacterCard {
	if len(cards) == 0 {
		out := make([]models.CharacterCard, 0, len(fallback))
		for _, line := range fallback {
			name := strings.TrimSpace(strings.SplitN(line, "·", 2)[0])
			if name == "" {
				continue
			}
			out = append(out, models.NewCharacterCard(name))
		}
		return out
	}
	out := make([]models.CharacterCard, 0, len(cards))
	for _, raw := range cards {
		if strings.TrimSpace(raw.Name) == "" {
			continue
		}
		card := models.NewCharacterCard(raw.Name)
		card.ID = raw.ID
		if card.ID == "" {
			card.ID = models.NewID()
		}
		card.Identity = raw.Identity
		card.Personality = raw.Personality
		card.Voice = raw.Voice
		card.VoiceSamples = slices.Clone(raw.VoiceSamples)
		card.Goals = raw.Goals
		card.Boundaries = raw.Boundaries
		card.Aliases = raw.Aliases
		card.PersonalMemory = raw.PersonalMemory
		card.RelationshipAttitudes = raw.RelationshipAttitudes
		card.Memories = raw.Memories
		card.DynamicSnapshot = raw.DynamicSnapshot
		card.SnapshotConflicts = raw.SnapshotConflicts
		if !raw.UpdatedAt.IsZero() {
			card.UpdatedAt = raw.UpdatedAt
		}
		card.GroupID = raw.GroupID
		card.PortraitPath = raw.PortraitPath
		card.PortraitVariants = slices.Clone(raw.PortraitVariants)
		card.Schedule = slices.Clone(raw.Schedule)
		card.InitialIntent = raw.InitialIntent
		card.SocialTendency = raw.SocialTendency
		card.Initiative = raw.Initiative
		card.InitialImpression = raw.InitialImpression
		card.Enabled = new(raw.Enabled)
		card.CustomEntries = make([]models.CharacterCardCustomEntry, 0, len(raw.CustomEntries))
		for _, entry := range raw.CustomEntries {
			card.CustomEntries = append(card.CustomEntries, models.CharacterCardCustomEntry{
				ID: entry.ID, Title: entry.Name, Body: entry.Content,
			})
		}
		out = append(out, card)
	}
	return out
}

func importWorldbooks(entries []archiveWorldbook) []models.WorldbookEntry {
	out := make([]models.WorldbookEntry, 0, len(entries))
	for _, raw := range entries {
		if strings.TrimSpace(raw.Title) == "" {
			continue
		}
		entry := models.WorldbookEntry{
			ID:                         raw.ID,
			Title:                      raw.Title,
			Body:                       raw.Content,
			Enabled:                    raw.Enabled,
			Order:                      raw.Order,
			UpdatedAt:                  models.Now(),
			RoleplayMountMode:          raw.RoleplayMountMode,
			RoleplaySummary:            raw.RoleplaySummary,
			RoleplayKeywords:           slices.Clone(raw.RoleplayKeywords),
			RoleplayLocationIDs:        slices.Clone(raw.RoleplayLocationIDs),
			RoleplayCharacterIDs:       slices.Clone(raw.RoleplayCharacterIDs),
			RoleplayStickyTurns:        raw.RoleplayStickyTurns,
			RoleplayTriggerProbability: raw.RoleplayTriggerProbability,
		}
		if !raw.UpdatedAt.IsZero() {
			entry.UpdatedAt = raw.UpdatedAt
		}
		if entry.ID == "" {
			entry.ID = models.NewID()
		}
		if raw.Dynamic {
			entry.ActivationMode = new(models.WorldbookKeyword)
		}
		if raw.Keywords != "" {
			entry.Keys = strings.Split(raw.Keywords, ",")
		}
		out = append(out, entry)
	}
	return out
}

func importRequestSnapshots(items []archiveRequestSnapshot) []models.RequestSnapshot {
	out := make([]models.RequestSnapshot, 0, len(items))
	for _, raw := range items {
		messages := make([]models.LLMMessage, 0, len(raw.Messages))
		for _, message := range raw.Messages {
			messages = append(messages, models.LLMMessage{
				Role:             message.Role,
				Content:          message.Content,
				ReasoningContent: message.ReasoningContent,
				IsPrefix:         message.IsPrefix,
				ToolCalls:        slices.Clone(message.ToolCalls),
				ToolCallID:       message.ToolCallID,
			})
		}
		out = append(out, models.RequestSnapshot{
			ID:                       raw.ID,
			CreatedAt:                models.DateFromMillis(raw.CreatedAt),
			ModelID:                  raw.ModelID,
			SourceIDs:                slices.Clone(raw.SourceIDs),
			Messages:                 messages,
			EstimatedInputTokens:     raw.EstimatedInputTokens,
			InputBudgetTokens:        raw.InputBudgetTokens,
			ModelContextWindowTokens: raw.ModelContextWindowTokens,
			OutputReserveTokens:      raw.OutputReserveTokens,
			OmittedHistoryMessages:   raw.OmittedHistoryMessages,
		})
	}
	return out
}
