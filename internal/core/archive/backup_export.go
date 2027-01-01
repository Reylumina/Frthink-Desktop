package archive

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"frthink/internal/core/models"
)

// SnapshotSchemaVersion is the archive snapshot schema written by this build.
const SnapshotSchemaVersion = 20

func snapshotFrom(project models.Project, payload models.ProjectPayload) snapshot {
	world := payload.World
	summaryKeys := world.SummarySourceMessageKeys
	if len(summaryKeys) == 0 {
		contentByID := map[string]string{}
		for _, message := range payload.Messages {
			contentByID[message.ID] = message.Content()
		}
		for _, id := range world.SummarizedMessageIDs {
			if content, ok := contentByID[id]; ok {
				summaryKeys = append(summaryKeys, (models.SummaryKey{}).MessageKey(id, content))
			}
		}
	}
	summaryHash := world.SummarySourceHash
	if summaryHash == "" && len(summaryKeys) > 0 {
		summaryHash = (models.SummaryKey{}).SourceHash(summaryKeys)
	}
	localSources := payload.LocalSourceDocuments
	if localSources == nil {
		localSources = []models.LocalSourceDocument{}
	}
	snapshot := snapshot{
		SchemaVersion:                SnapshotSchemaVersion,
		AuthoritativeBody:            payload.Manuscript,
		Chapters:                     payload.Chapters,
		Messages:                     archiveMessages(payload.Messages),
		World:                        archiveWorldFrom(world),
		ProjectAssistantPrompt:       payload.AssistantSupplement,
		CharacterCards:               archiveCharacters(world.Characters),
		Worldbooks:                   archiveWorldbooks(world.WorldbookEntries),
		ConversationSummary:          archiveSummaryFrom(world, summaryKeys, summaryHash),
		LocalSourceDocuments:         localSources,
		ContinuationAnchorOffset:     payload.ContinuationAnchor,
		ContinuationAnchorPrefixHash: payload.ContinuationAnchorPrefixHash,
		SceneBoundaryOffset:          payload.SceneBoundaryOffset,
		BodyPromptSendWhole:          payload.BodyPromptSendWhole,
		BodyPromptTailCodePoints:     payload.BodyPromptTailCodePoints,
		BodyPromptStartCodePoint:     payload.BodyPromptStartCodePoint,
		BodyPromptEndCodePoint:       payload.BodyPromptEndCodePoint,
		ReaderOffset:                 payload.ReaderOffset,
		ReaderBookmarkOffset:         payload.ReaderBookmarkOffset,
		ReaderBookmarks:              slices.Clone(payload.ReaderBookmarks),
		NarrativeSyncOffset:          payload.NarrativeSyncOffset,
		EnabledUniverseEntryIDs:      payload.EnabledUniverseEntryIDs,
		ComposerDraft:                payload.ComposerDraft,
		DeletedChatMessageIDs:        payload.DeletedChatMessageIDs,
		RequestSnapshots:             archiveRequestSnapshots(payload.RequestSnapshots),
		BodyAppendReceipts:           payload.BodyAppendReceipts,
		LastBodyAppendUndo:           payload.LastBodyAppendUndo,
		LastBodyAppendRedo:           payload.LastBodyAppendRedo,
		GeneratingMessageID:          cloneArchivePtr(payload.GeneratingMessageID),
		InterruptedMessageIDs:        slices.Clone(payload.InterruptedMessageIDs),
		OnlineDistillationCheckpoint: payload.OnlineDistillationCheckpoint,
		WorldVersions:                cloneArchiveWorldVersions(payload.WorldVersions),
		TranslationManualMode:        payload.TranslationManualMode,
		TranslationTypeset:           cloneArchivePtr(payload.TranslationTypeset),
		TranslationChineseQuotes:     payload.TranslationChineseQuotes,
		TranslationBookmarkRow:       cloneArchivePtr(payload.TranslationBookmarkRow),
		CharacterGroups:              world.CharacterGroups,
		SharedSourceIDs:              append([]string(nil), payload.SharedSourceIDs...),
		TranslationGlossary:          archiveGlossary(payload.TranslationGlossary),
		SelectedStyleSkillID:         payload.SelectedStyleSkillID,
		WritingPlan:                  payload.WritingPlan,
		WritingPlans:                 payload.WritingPlans,
	}
	_ = project
	return snapshot
}

// archiveGlossary encodes as Android's newline-delimited "source=target" string
// on export, and decodes both Android's string format and desktop's array
// format on import.
type archiveGlossary []models.TranslationGlossaryEntry

func (g archiveGlossary) MarshalJSON() ([]byte, error) {
	if len(g) == 0 {
		return []byte(`""`), nil
	}
	lines := make([]string, 0, len(g))
	for _, entry := range g {
		if !entry.IsEnabled() {
			continue
		}
		src := strings.TrimSpace(entry.Source)
		dst := strings.TrimSpace(entry.Target)
		if src == "" || dst == "" {
			continue
		}
		lines = append(lines, src+"="+dst)
	}
	return json.Marshal(strings.Join(lines, "\n"))
}

func (g *archiveGlossary) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*g = nil
		return nil
	}
	if trimmed[0] == '"' {
		var raw string
		if err := json.Unmarshal(data, &raw); err != nil {
			return err
		}
		*g = models.ParseGlossaryText(raw)
		return nil
	}
	var entries []models.TranslationGlossaryEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return err
	}
	*g = entries
	return nil
}

// snapshot is the backup wire DTO. The Android v0.8.405 projection keeps its
// existing key names and omitempty/default behavior; desktop-only state follows
// as optional extension keys at the end.
type snapshot struct {
	SchemaVersion                int                                  `json:"schemaVersion"`
	AuthoritativeBody            string                               `json:"authoritativeBody"`
	Manuscript                   string                               `json:"manuscript,omitempty"`
	Chapters                     []models.Chapter                     `json:"chapters"`
	Messages                     []archiveMessage                     `json:"messages"`
	World                        archiveWorld                         `json:"world"`
	ProjectAssistantPrompt       string                               `json:"projectAssistantPrompt"`
	AssistantSupplement          string                               `json:"assistantSupplement,omitempty"`
	CharacterCards               []archiveCharacter                   `json:"characterCards"`
	Worldbooks                   []archiveWorldbook                   `json:"worldbooks"`
	ConversationSummary          archiveSummaryJSON                   `json:"conversationSummary"`
	LocalSourceDocuments         []models.LocalSourceDocument         `json:"localSourceDocuments"`
	ContinuationAnchorOffset     *int                                 `json:"continuationAnchorOffset,omitempty"`
	ContinuationAnchorPrefixHash string                               `json:"continuationAnchorPrefixHash,omitempty"`
	SceneBoundaryOffset          *int                                 `json:"sceneBoundaryOffset,omitempty"`
	BodyPromptSendWhole          bool                                 `json:"bodyPromptSendWhole"`
	BodyPromptTailCodePoints     int                                  `json:"bodyPromptTailCodePoints"`
	BodyPromptStartCodePoint     *int                                 `json:"bodyPromptStartCodePoint,omitempty"`
	BodyPromptEndCodePoint       *int                                 `json:"bodyPromptEndCodePoint,omitempty"`
	ReaderOffset                 int                                  `json:"readerOffset"`
	ReaderBookmarkOffset         int                                  `json:"readerBookmarkOffset"`
	NarrativeSyncOffset          int                                  `json:"narrativeSyncOffset,omitempty"`
	EnabledUniverseEntryIDs      []string                             `json:"enabledUniverseEntryIds"`
	ComposerDraft                string                               `json:"composerDraft"`
	DeletedChatMessageIDs        []string                             `json:"deletedChatMessageIds"`
	RequestSnapshots             []archiveRequestSnapshot             `json:"requestSnapshots"`
	BodyAppendReceipts           []models.BodyAppendReceipt           `json:"bodyAppendReceipts"`
	LastBodyAppendUndo           *models.BodyAppendReceipt            `json:"lastBodyAppendUndo,omitempty"`
	LastBodyAppendRedo           *models.BodyAppendReceipt            `json:"lastBodyAppendRedo,omitempty"`
	OnlineDistillationCheckpoint *models.OnlineDistillationCheckpoint `json:"onlineDistillationCheckpoint,omitempty"`
	WorldVersions                []models.WorldVersionSnapshot        `json:"worldVersions,omitempty"`
	TranslationManualMode        bool                                 `json:"translationManualMode,omitempty"`
	TranslationTypeset           *bool                                `json:"translationTypeset,omitempty"`
	TranslationChineseQuotes     bool                                 `json:"translationChineseQuotes,omitempty"`
	TranslationBookmarkRow       *int                                 `json:"translationBookmarkRow,omitempty"`
	CharacterGroups              []models.CharacterGroup              `json:"characterGroups"`
	SharedSourceIDs              []string                             `json:"sharedSourceIds,omitempty"`
	TranslationGlossary          archiveGlossary                      `json:"translationGlossary,omitempty"`
	SelectedStyleSkillID         string                               `json:"selectedStyleSkillId,omitempty"`
	WritingPlan                  *models.WritingPlan                  `json:"writingPlan,omitempty"`
	WritingPlans                 []models.WritingPlan                 `json:"writingPlans,omitempty"`

	// Desktop-only extensions. Android v0.8.405 ignores unknown JSON keys;
	// older backups omit these fields and still import with their legacy
	// semantics intact.
	ReaderBookmarks       []models.ReaderBookmark `json:"readerBookmarks,omitempty"`
	GeneratingMessageID   *string                 `json:"generatingMessageID,omitempty"`
	InterruptedMessageIDs []string                `json:"interruptedMessageIDs,omitempty"`
}

type archiveMessage struct {
	ID                string                    `json:"id"`
	Kind              string                    `json:"kind"`
	Title             string                    `json:"title"`
	Content           string                    `json:"content"`
	IsAccepted        bool                      `json:"isAccepted"`
	Versions          []archiveVersion          `json:"versions"`
	ActiveVersionID   string                    `json:"activeVersionId"`
	ModelID           string                    `json:"modelId,omitempty"`
	Model             *string                   `json:"model,omitempty"`
	VariantReasonings []string                  `json:"variantReasonings,omitempty"`
	ContextMode       models.MessageContextMode `json:"contextMode,omitempty"`
	PrunedSummary     string                    `json:"prunedSummary,omitempty"`
	Enhanced          bool                      `json:"enhanced,omitempty"`
	NPCNotes          []string                  `json:"npcNotes,omitempty"`
	WritingPlanDraft  *models.WritingPlan       `json:"writingPlanDraft,omitempty"`
}

type archiveVersion struct {
	ID        string   `json:"id"`
	Content   string   `json:"content"`
	Source    string   `json:"source"`
	RequestID string   `json:"requestId"`
	Status    string   `json:"status"`
	CreatedAt int64    `json:"createdAt"`
	ModelID   string   `json:"modelId,omitempty"`
	NPCNotes  []string `json:"npcNotes,omitempty"`
}

type archiveWorld struct {
	Setting                         string                                   `json:"setting,omitempty"`
	CurrentState                    string                                   `json:"currentState"`
	PlotOutline                     string                                   `json:"plotOutline"`
	ImitationTemplate               string                                   `json:"imitationTemplate"`
	StyleNotes                      string                                   `json:"styleNotes"`
	Characters                      []string                                 `json:"characters"`
	Relationships                   []string                                 `json:"relationships"`
	Events                          []any                                    `json:"events"`
	PlotEvents                      []models.EventCard                       `json:"plotEvents"`
	CharacterGroups                 []models.CharacterGroup                  `json:"characterGroups"`
	OpenThreads                     []models.PlotThread                      `json:"openThreads,omitempty"`
	ActiveEpistemicGaps             []string                                 `json:"activeEpistemicGaps,omitempty"`
	LastStateSyncOffset             *int                                     `json:"lastStateSyncOffset,omitempty"`
	Corpus                          []models.CorpusEntry                     `json:"corpus,omitempty"`
	CharacterSummaries              []string                                 `json:"characterSummaries,omitempty"`
	MaterialChunkHashes             map[string]string                        `json:"materialChunkHashes"`
	MaterialSourceProgress          map[string]models.MaterialSourceProgress `json:"materialSourceProgress"`
	LastRefreshedAt                 *models.Date                             `json:"lastRefreshedAt,omitempty"`
	RefreshedUpTo                   int                                      `json:"refreshedUpTo,omitempty"`
	AnalysisSourceHash              string                                   `json:"analysisSourceHash,omitempty"`
	AnalysisSegmentCount            int                                      `json:"analysisSegmentCount,omitempty"`
	CompletedAnalysisSegments       []int                                    `json:"completedAnalysisSegments,omitempty"`
	AnalysisSourceCodePointCount    int                                      `json:"analysisSourceCodePointCount,omitempty"`
	AnalysisSegments                []models.CharacterAnalysisSegment        `json:"analysisSegments,omitempty"`
	AnalysisMergedDraft             *models.CharacterDraft                   `json:"analysisMergedDraft,omitempty"`
	AnalysisMergedCards             []models.CharacterCard                   `json:"analysisMergedCards,omitempty"`
	AnalysisCharacterBaselineSHA256 string                                   `json:"analysisCharacterBaselineSHA256,omitempty"`
	AnalysisWorldMaterialSHA256     string                                   `json:"analysisWorldMaterialSHA256,omitempty"`
	AnalysisWorldRefreshComplete    bool                                     `json:"analysisWorldRefreshComplete,omitempty"`
	DistillInstruction              string                                   `json:"distillInstruction,omitempty"`
	EvidenceFacts                   []models.WorldEvidenceFact               `json:"evidenceFacts,omitempty"`
}

type archiveCharacter struct {
	ID                    string                           `json:"id"`
	Name                  string                           `json:"name"`
	Identity              string                           `json:"identity"`
	Personality           string                           `json:"personality"`
	Voice                 string                           `json:"voice"`
	VoiceSamples          []string                         `json:"voiceSamples,omitempty"`
	Goals                 string                           `json:"goals"`
	Boundaries            string                           `json:"boundaries"`
	Aliases               []string                         `json:"aliases"`
	PersonalMemory        string                           `json:"personalMemory,omitempty"`
	RelationshipAttitudes string                           `json:"relationshipAttitudes,omitempty"`
	Memories              []models.CharacterMemory         `json:"memories"`
	DynamicSnapshot       *models.CharacterDynamicSnapshot `json:"dynamicSnapshot,omitempty"`
	SnapshotConflicts     []string                         `json:"snapshotConflicts,omitempty"`
	UpdatedAt             models.Date                      `json:"updatedAt,omitzero"`
	Enabled               bool                             `json:"enabled"`
	GroupID               string                           `json:"groupId"`
	PortraitPath          string                           `json:"portraitPath,omitempty"`
	PortraitVariants      []models.PortraitVariant         `json:"portraitVariants,omitempty"`
	Schedule              []models.CharacterScheduleSlot   `json:"schedule,omitempty"`
	InitialIntent         string                           `json:"initialIntent,omitempty"`
	SocialTendency        string                           `json:"socialTendency,omitempty"`
	Initiative            string                           `json:"initiative,omitempty"`
	InitialImpression     string                           `json:"initialImpression,omitempty"`
	CustomEntries         []archiveCharacterCustomEntry    `json:"customEntries"`
}

type archiveCharacterCustomEntry struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Content string `json:"content"`
}

type archiveWorldbook struct {
	ID                         string      `json:"id"`
	Title                      string      `json:"title"`
	Keywords                   string      `json:"keywords"`
	Content                    string      `json:"content"`
	Enabled                    bool        `json:"enabled"`
	Dynamic                    bool        `json:"dynamic"`
	Order                      *int        `json:"order,omitempty"`
	UpdatedAt                  models.Date `json:"updatedAt,omitzero"`
	RoleplayMountMode          string      `json:"roleplayMountMode,omitempty"`
	RoleplaySummary            string      `json:"roleplaySummary,omitempty"`
	RoleplayKeywords           []string    `json:"roleplayKeywords,omitempty"`
	RoleplayLocationIDs        []string    `json:"roleplayLocationIds,omitempty"`
	RoleplayCharacterIDs       []string    `json:"roleplayCharacterIds,omitempty"`
	RoleplayStickyTurns        int         `json:"roleplayStickyTurns,omitempty"`
	RoleplayTriggerProbability int         `json:"roleplayTriggerProbability,omitempty"`
}

type archiveSummaryJSON struct {
	Content           string                   `json:"content"`
	SourceMessageKeys []string                 `json:"sourceMessageKeys"`
	SourceHash        string                   `json:"sourceHash"`
	Enabled           *bool                    `json:"enabled"`
	UpdatedAt         int64                    `json:"updatedAt"`
	PreviousRevisions []models.SummaryRevision `json:"previousRevisions"`
	RulesVersion      int                      `json:"rulesVersion"`
}

type archiveRequestSnapshot struct {
	ID                       string              `json:"id"`
	CreatedAt                int64               `json:"createdAt"`
	ModelID                  string              `json:"modelId"`
	SourceIDs                []string            `json:"sourceIds"`
	Messages                 []archiveLLMMessage `json:"messages"`
	EstimatedInputTokens     int                 `json:"estimatedInputTokens"`
	InputBudgetTokens        int                 `json:"inputBudgetTokens"`
	ModelContextWindowTokens int                 `json:"modelContextWindowTokens"`
	OutputReserveTokens      int                 `json:"outputReserveTokens"`
	OmittedHistoryMessages   int                 `json:"omittedHistoryMessages"`
}

// archiveLLMMessage keeps the Android PromptMessageSnapshot role/content keys
// and carries desktop LLM fields as optional extension keys. Android v0.8.405
// ignores unknown keys, so the extra fields stay forward-compatible.
type archiveLLMMessage struct {
	Role             string               `json:"role"`
	Content          string               `json:"content"`
	ReasoningContent string               `json:"reasoningContent,omitempty"`
	IsPrefix         bool                 `json:"isPrefix,omitempty"`
	ToolCalls        []models.LLMToolCall `json:"toolCalls,omitempty"`
	ToolCallID       string               `json:"toolCallID,omitempty"`
}

func archiveMessages(messages []models.ChatMessage) []archiveMessage {
	out := make([]archiveMessage, 0, len(messages))
	for _, message := range messages {
		kind := "USER"
		title := "你"
		switch message.Role {
		case models.RoleAssistant:
			kind = "ASSISTANT"
			title = "码字机"
		case models.RoleSystem:
			kind = "SYSTEM"
			title = "系统"
		default:
		}
		createdAt := message.CreatedAt.UnixMilli()
		modelID := ""
		if message.Model != nil {
			modelID = *message.Model
		}
		versions := make([]archiveVersion, 0, len(message.Variants))
		for index, content := range message.Variants {
			versions = append(versions, archiveVersion{
				ID:        fmt.Sprintf("%s-v%d", message.ID, index),
				Content:   content,
				Source:    "legacy",
				RequestID: "",
				Status:    "completed",
				CreatedAt: createdAt,
				ModelID:   modelID,
				NPCNotes:  append([]string(nil), message.NPCNotes...),
			})
		}
		active := 0
		if message.SelectedVariant >= 0 && message.SelectedVariant < len(versions) {
			active = message.SelectedVariant
		}
		activeID := ""
		if len(versions) > 0 {
			activeID = versions[active].ID
		}
		out = append(out, archiveMessage{
			ID:                message.ID,
			Kind:              kind,
			Title:             title,
			Content:           message.Content(),
			IsAccepted:        false,
			Versions:          versions,
			ActiveVersionID:   activeID,
			ModelID:           modelID,
			VariantReasonings: append([]string(nil), message.VariantReasonings...),
			ContextMode:       message.ContextMode,
			PrunedSummary:     message.PrunedSummary,
			Enhanced:          message.Enhanced,
			NPCNotes:          append([]string(nil), message.NPCNotes...),
			WritingPlanDraft:  models.ClonePlan(message.WritingPlanDraft),
		})
	}
	return out
}

func archiveWorldFrom(world models.WorldBook) archiveWorld {
	lines := make([]string, 0, len(world.Characters))
	for _, card := range world.Characters {
		identity := strings.TrimSpace(card.Identity)
		if identity == "" {
			lines = append(lines, card.Name)
		} else {
			lines = append(lines, card.Name+" · "+identity)
		}
	}
	return archiveWorld{
		Setting:                         world.Setting,
		CurrentState:                    world.CurrentState,
		PlotOutline:                     world.PlotOutline,
		ImitationTemplate:               world.StyleTemplate,
		StyleNotes:                      world.StyleNotes,
		Characters:                      lines,
		Relationships:                   world.Relationships,
		Events:                          []any{},
		PlotEvents:                      world.Events,
		CharacterGroups:                 world.CharacterGroups,
		OpenThreads:                     world.OpenThreads,
		ActiveEpistemicGaps:             world.ActiveEpistemicGaps,
		LastStateSyncOffset:             world.LastStateSyncOffset,
		Corpus:                          world.Corpus,
		CharacterSummaries:              world.CharacterSummaries,
		MaterialChunkHashes:             world.MaterialChunkHashes,
		MaterialSourceProgress:          world.MaterialSourceProgress,
		LastRefreshedAt:                 world.LastRefreshedAt,
		RefreshedUpTo:                   world.RefreshedUpTo,
		AnalysisSourceHash:              world.AnalysisSourceHash,
		AnalysisSegmentCount:            world.AnalysisSegmentCount,
		CompletedAnalysisSegments:       world.CompletedAnalysisSegments,
		AnalysisSourceCodePointCount:    world.AnalysisSourceCodePointCount,
		AnalysisSegments:                world.AnalysisSegments,
		AnalysisMergedDraft:             world.AnalysisMergedDraft,
		AnalysisMergedCards:             world.AnalysisMergedCards,
		AnalysisCharacterBaselineSHA256: world.AnalysisCharacterBaselineSHA256,
		AnalysisWorldMaterialSHA256:     world.AnalysisWorldMaterialSHA256,
		AnalysisWorldRefreshComplete:    world.AnalysisWorldRefreshComplete,
		DistillInstruction:              world.DistillInstruction,
		EvidenceFacts:                   models.CloneWorldEvidenceFacts(world.EvidenceFacts),
	}
}

func archiveCharacters(cards []models.CharacterCard) []archiveCharacter {
	out := make([]archiveCharacter, 0, len(cards))
	for _, card := range cards {
		entries := make([]archiveCharacterCustomEntry, 0, len(card.CustomEntries))
		for _, entry := range card.CustomEntries {
			entries = append(entries, archiveCharacterCustomEntry{ID: entry.ID, Name: entry.Title, Content: entry.Body})
		}
		out = append(out, archiveCharacter{
			ID:                    card.ID,
			Name:                  card.Name,
			Identity:              card.Identity,
			Personality:           card.Personality,
			Voice:                 card.Voice,
			VoiceSamples:          slices.Clone(card.VoiceSamples),
			Goals:                 card.Goals,
			Boundaries:            card.Boundaries,
			Aliases:               card.Aliases,
			PersonalMemory:        card.PersonalMemory,
			RelationshipAttitudes: card.RelationshipAttitudes,
			Memories:              card.Memories,
			DynamicSnapshot:       card.DynamicSnapshot,
			SnapshotConflicts:     card.SnapshotConflicts,
			UpdatedAt:             card.UpdatedAt,
			Enabled:               card.IsEnabled(),
			GroupID:               card.GroupID,
			PortraitPath:          card.PortraitPath,
			PortraitVariants:      slices.Clone(card.PortraitVariants),
			Schedule:              slices.Clone(card.Schedule),
			InitialIntent:         card.InitialIntent,
			SocialTendency:        card.SocialTendency,
			Initiative:            card.Initiative,
			InitialImpression:     card.InitialImpression,
			CustomEntries:         entries,
		})
	}
	return out
}

func archiveWorldbooks(entries []models.WorldbookEntry) []archiveWorldbook {
	out := make([]archiveWorldbook, 0, len(entries))
	for _, entry := range entries {
		out = append(out, archiveWorldbook{
			ID:                         entry.ID,
			Title:                      entry.Title,
			Keywords:                   strings.Join(entry.Keys, ","),
			Content:                    entry.Body,
			Enabled:                    entry.Enabled,
			Dynamic:                    entry.ResolvedActivationMode() == models.WorldbookKeyword,
			Order:                      entry.Order,
			UpdatedAt:                  entry.UpdatedAt,
			RoleplayMountMode:          entry.RoleplayMountMode,
			RoleplaySummary:            entry.RoleplaySummary,
			RoleplayKeywords:           slices.Clone(entry.RoleplayKeywords),
			RoleplayLocationIDs:        slices.Clone(entry.RoleplayLocationIDs),
			RoleplayCharacterIDs:       slices.Clone(entry.RoleplayCharacterIDs),
			RoleplayStickyTurns:        entry.RoleplayStickyTurns,
			RoleplayTriggerProbability: entry.RoleplayTriggerProbability,
		})
	}
	return out
}

func archiveSummaryFrom(world models.WorldBook, keys []string, hash string) archiveSummaryJSON {
	updatedAt := world.SummaryUpdatedAt
	if updatedAt <= 0 {
		updatedAt = models.Now().UnixMilli()
	}
	return archiveSummaryJSON{
		Content:           world.LongTermRules,
		SourceMessageKeys: keys,
		SourceHash:        hash,
		Enabled:           &world.SummaryEnabled,
		UpdatedAt:         updatedAt,
		PreviousRevisions: world.SummaryPreviousRevisions,
		RulesVersion:      world.SummaryRulesVersion,
	}
}

func archiveRequestSnapshots(snapshots []models.RequestSnapshot) []archiveRequestSnapshot {
	out := make([]archiveRequestSnapshot, 0, len(snapshots))
	for _, snap := range snapshots {
		messages := make([]archiveLLMMessage, 0, len(snap.Messages))
		for _, message := range snap.Messages {
			messages = append(messages, archiveLLMMessage{
				Role:             message.Role,
				Content:          message.Content,
				ReasoningContent: message.ReasoningContent,
				IsPrefix:         message.IsPrefix,
				ToolCalls:        slices.Clone(message.ToolCalls),
				ToolCallID:       message.ToolCallID,
			})
		}
		out = append(out, archiveRequestSnapshot{
			ID:                       snap.ID,
			CreatedAt:                snap.CreatedAt.UnixMilli(),
			ModelID:                  snap.ModelID,
			SourceIDs:                slices.Clone(snap.SourceIDs),
			Messages:                 messages,
			EstimatedInputTokens:     snap.EstimatedInputTokens,
			InputBudgetTokens:        snap.InputBudgetTokens,
			ModelContextWindowTokens: snap.ModelContextWindowTokens,
			OutputReserveTokens:      snap.OutputReserveTokens,
			OmittedHistoryMessages:   snap.OmittedHistoryMessages,
		})
	}
	return out
}

func cloneArchiveWorldVersions(src []models.WorldVersionSnapshot) []models.WorldVersionSnapshot {
	if len(src) == 0 {
		return nil
	}
	out := make([]models.WorldVersionSnapshot, len(src))
	for i, snap := range src {
		out[i] = snap
		out[i].World = snap.World.Clone()
	}
	return out
}

func cloneArchivePtr[T any](src *T) *T {
	if src == nil {
		return nil
	}
	return new(*src)
}
