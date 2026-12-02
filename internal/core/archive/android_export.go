package archive

import (
	"fmt"
	"strings"

	"frthink/internal/core/models"
)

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
		SchemaVersion:            20,
		AuthoritativeBody:        payload.Manuscript,
		Manuscript:               payload.Manuscript,
		Chapters:                 payload.Chapters,
		Messages:                 androidMessages(payload.Messages),
		World:                    androidWorldFrom(world),
		ProjectAssistantPrompt:   payload.AssistantSupplement,
		AssistantSupplement:      payload.AssistantSupplement,
		CharacterCards:           androidCharacters(world.Characters),
		Worldbooks:               androidWorldbooks(world.WorldbookEntries),
		ConversationSummary:      androidSummaryFrom(world, summaryKeys, summaryHash),
		LocalSourceDocuments:     localSources,
		ContinuationAnchorOffset: payload.ContinuationAnchor,
		BodyPromptSendWhole:      payload.BodyPromptSendWhole,
		BodyPromptTailCodePoints: payload.BodyPromptTailCodePoints,
		ReaderOffset:             payload.ReaderOffset,
		ReaderBookmarkOffset:     payload.ReaderBookmarkOffset,
		EnabledUniverseEntryIDs:  payload.EnabledUniverseEntryIDs,
		ComposerDraft:            payload.ComposerDraft,
		DeletedChatMessageIDs:    payload.DeletedChatMessageIDs,
		RequestSnapshots:         androidRequestSnapshots(payload.RequestSnapshots),
		BodyAppendReceipts:       payload.BodyAppendReceipts,
		LastBodyAppendUndo:       payload.LastBodyAppendUndo,
		CharacterGroups:          world.CharacterGroups,
	}
	_ = project
	return snapshot
}

type snapshot struct {
	SchemaVersion            int                          `json:"schemaVersion"`
	AuthoritativeBody        string                       `json:"authoritativeBody"`
	Manuscript               string                       `json:"manuscript"`
	Chapters                 []models.Chapter             `json:"chapters"`
	Messages                 []androidMessage             `json:"messages"`
	World                    androidWorld                 `json:"world"`
	ProjectAssistantPrompt   string                       `json:"projectAssistantPrompt"`
	AssistantSupplement      string                       `json:"assistantSupplement,omitempty"`
	CharacterCards           []androidCharacter           `json:"characterCards"`
	Worldbooks               []androidWorldbook           `json:"worldbooks"`
	ConversationSummary      androidSummaryJSON           `json:"conversationSummary"`
	LocalSourceDocuments     []models.LocalSourceDocument `json:"localSourceDocuments"`
	ContinuationAnchorOffset *int                         `json:"continuationAnchorOffset,omitempty"`
	BodyPromptSendWhole      bool                         `json:"bodyPromptSendWhole"`
	BodyPromptTailCodePoints int                          `json:"bodyPromptTailCodePoints"`
	ReaderOffset             int                          `json:"readerOffset"`
	ReaderBookmarkOffset     int                          `json:"readerBookmarkOffset"`
	EnabledUniverseEntryIDs  []string                     `json:"enabledUniverseEntryIds"`
	ComposerDraft            string                       `json:"composerDraft"`
	DeletedChatMessageIDs    []string                     `json:"deletedChatMessageIds"`
	RequestSnapshots         []androidRequestSnapshot     `json:"requestSnapshots"`
	BodyAppendReceipts       []models.BodyAppendReceipt   `json:"bodyAppendReceipts"`
	LastBodyAppendUndo       *models.BodyAppendReceipt    `json:"lastBodyAppendUndo,omitempty"`
	CharacterGroups          []models.CharacterGroup      `json:"characterGroups"`
}

type androidMessage struct {
	ID              string           `json:"id"`
	Kind            string           `json:"kind"`
	Title           string           `json:"title"`
	Content         string           `json:"content"`
	IsAccepted      bool             `json:"isAccepted"`
	Versions        []androidVersion `json:"versions"`
	ActiveVersionID string           `json:"activeVersionId"`
}

type androidVersion struct {
	ID        string `json:"id"`
	Content   string `json:"content"`
	Source    string `json:"source"`
	RequestID string `json:"requestId"`
	Status    string `json:"status"`
	CreatedAt int64  `json:"createdAt"`
}

type androidWorld struct {
	CurrentState           string                                   `json:"currentState"`
	PlotOutline            string                                   `json:"plotOutline"`
	ImitationTemplate      string                                   `json:"imitationTemplate"`
	StyleNotes             string                                   `json:"styleNotes"`
	Characters             []string                                 `json:"characters"`
	Relationships          []string                                 `json:"relationships"`
	Events                 []any                                    `json:"events"`
	PlotEvents             []models.EventCard                       `json:"plotEvents"`
	CharacterGroups        []models.CharacterGroup                  `json:"characterGroups"`
	MaterialChunkHashes    map[string]string                        `json:"materialChunkHashes"`
	MaterialSourceProgress map[string]models.MaterialSourceProgress `json:"materialSourceProgress"`
}

type androidCharacter struct {
	ID                    string                        `json:"id"`
	Name                  string                        `json:"name"`
	Identity              string                        `json:"identity"`
	Personality           string                        `json:"personality"`
	Voice                 string                        `json:"voice"`
	Goals                 string                        `json:"goals"`
	Boundaries            string                        `json:"boundaries"`
	Aliases               []string                      `json:"aliases"`
	PersonalMemory        string                        `json:"personalMemory,omitempty"`
	RelationshipAttitudes string                        `json:"relationshipAttitudes,omitempty"`
	Memories              []models.CharacterMemory      `json:"memories"`
	Enabled               bool                          `json:"enabled"`
	GroupID               string                        `json:"groupId"`
	CustomEntries         []androidCharacterCustomEntry `json:"customEntries"`
}

type androidCharacterCustomEntry struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Content string `json:"content"`
}

type androidWorldbook struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Keywords string `json:"keywords"`
	Content  string `json:"content"`
	Enabled  bool   `json:"enabled"`
	Dynamic  bool   `json:"dynamic"`
}

type androidSummaryJSON struct {
	Content           string                   `json:"content"`
	SourceMessageKeys []string                 `json:"sourceMessageKeys"`
	SourceHash        string                   `json:"sourceHash"`
	Enabled           *bool                    `json:"enabled"`
	UpdatedAt         int64                    `json:"updatedAt"`
	PreviousRevisions []models.SummaryRevision `json:"previousRevisions"`
	RulesVersion      int                      `json:"rulesVersion"`
}

type androidRequestSnapshot struct {
	ID                       string              `json:"id"`
	CreatedAt                int64               `json:"createdAt"`
	ModelID                  string              `json:"modelId"`
	SourceIDs                []string            `json:"sourceIds"`
	Messages                 []androidLLMMessage `json:"messages"`
	EstimatedInputTokens     int                 `json:"estimatedInputTokens"`
	InputBudgetTokens        int                 `json:"inputBudgetTokens"`
	ModelContextWindowTokens int                 `json:"modelContextWindowTokens"`
	OutputReserveTokens      int                 `json:"outputReserveTokens"`
	OmittedHistoryMessages   int                 `json:"omittedHistoryMessages"`
}

type androidLLMMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func androidMessages(messages []models.ChatMessage) []androidMessage {
	out := make([]androidMessage, 0, len(messages))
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
		}
		createdAt := message.CreatedAt.UnixMilli()
		versions := make([]androidVersion, 0, len(message.Variants))
		for index, content := range message.Variants {
			versions = append(versions, androidVersion{
				ID:        fmt.Sprintf("%s-v%d", message.ID, index),
				Content:   content,
				Source:    "legacy",
				RequestID: "",
				Status:    "completed",
				CreatedAt: createdAt,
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
		out = append(out, androidMessage{
			ID:              message.ID,
			Kind:            kind,
			Title:           title,
			Content:         message.Content(),
			IsAccepted:      false,
			Versions:        versions,
			ActiveVersionID: activeID,
		})
	}
	return out
}

func androidWorldFrom(world models.WorldBook) androidWorld {
	lines := make([]string, 0, len(world.Characters))
	for _, card := range world.Characters {
		identity := strings.TrimSpace(card.Identity)
		if identity == "" {
			lines = append(lines, card.Name)
		} else {
			lines = append(lines, card.Name+" · "+identity)
		}
	}
	return androidWorld{
		CurrentState:           world.CurrentState,
		PlotOutline:            world.PlotOutline,
		ImitationTemplate:      world.StyleTemplate,
		StyleNotes:             world.StyleNotes,
		Characters:             lines,
		Relationships:          world.Relationships,
		Events:                 []any{},
		PlotEvents:             world.Events,
		CharacterGroups:        world.CharacterGroups,
		MaterialChunkHashes:    world.MaterialChunkHashes,
		MaterialSourceProgress: world.MaterialSourceProgress,
	}
}

func androidCharacters(cards []models.CharacterCard) []androidCharacter {
	out := make([]androidCharacter, 0, len(cards))
	for _, card := range cards {
		entries := make([]androidCharacterCustomEntry, 0, len(card.CustomEntries))
		for _, entry := range card.CustomEntries {
			entries = append(entries, androidCharacterCustomEntry{ID: entry.ID, Name: entry.Title, Content: entry.Body})
		}
		out = append(out, androidCharacter{
			ID:                    card.ID,
			Name:                  card.Name,
			Identity:              card.Identity,
			Personality:           card.Personality,
			Voice:                 card.Voice,
			Goals:                 card.Goals,
			Boundaries:            card.Boundaries,
			Aliases:               card.Aliases,
			PersonalMemory:        card.PersonalMemory,
			RelationshipAttitudes: card.RelationshipAttitudes,
			Memories:              card.Memories,
			Enabled:               card.IsEnabled(),
			GroupID:               card.GroupID,
			CustomEntries:         entries,
		})
	}
	return out
}

func androidWorldbooks(entries []models.WorldbookEntry) []androidWorldbook {
	out := make([]androidWorldbook, 0, len(entries))
	for _, entry := range entries {
		out = append(out, androidWorldbook{
			ID:       entry.ID,
			Title:    entry.Title,
			Keywords: strings.Join(entry.Keys, ","),
			Content:  entry.Body,
			Enabled:  entry.Enabled,
			Dynamic:  entry.ResolvedActivationMode() == models.WorldbookKeyword,
		})
	}
	return out
}

func androidSummaryFrom(world models.WorldBook, keys []string, hash string) androidSummaryJSON {
	updatedAt := world.SummaryUpdatedAt
	if updatedAt <= 0 {
		updatedAt = models.Now().UnixMilli()
	}
	return androidSummaryJSON{
		Content:           world.LongTermRules,
		SourceMessageKeys: keys,
		SourceHash:        hash,
		Enabled:           &world.SummaryEnabled,
		UpdatedAt:         updatedAt,
		PreviousRevisions: world.SummaryPreviousRevisions,
		RulesVersion:      world.SummaryRulesVersion,
	}
}

func androidRequestSnapshots(snapshots []models.RequestSnapshot) []androidRequestSnapshot {
	out := make([]androidRequestSnapshot, 0, len(snapshots))
	for _, snap := range snapshots {
		messages := make([]androidLLMMessage, 0, len(snap.Messages))
		for _, message := range snap.Messages {
			messages = append(messages, androidLLMMessage{Role: message.Role, Content: message.Content})
		}
		out = append(out, androidRequestSnapshot{
			ID:                       snap.ID,
			CreatedAt:                snap.CreatedAt.UnixMilli(),
			ModelID:                  snap.ModelID,
			SourceIDs:                snap.SourceIDs,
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
