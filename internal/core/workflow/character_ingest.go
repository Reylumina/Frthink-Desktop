// Package workflow holds UI-free LLM and domain workflows shared by desktop
// screens and headless tests.
package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

// MinCharacterIngestTokens reserves enough output budget for a single
// structured character card tool call.
const MinCharacterIngestTokens = 4096

// characterDraft is the arguments of the create_character_card tool, using
// the same snake_case keys the Android prompt requests.
type characterDraft struct {
	Name                  string   `json:"name"`
	Identity              string   `json:"identity"`
	Personality           string   `json:"personality"`
	Voice                 string   `json:"voice"`
	Goals                 string   `json:"goals"`
	Boundaries            string   `json:"boundaries"`
	PersonalMemory        string   `json:"personal_memory"`
	RelationshipAttitudes string   `json:"relationship_attitudes"`
	Aliases               []string `json:"aliases"`
	CustomEntries         []struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	} `json:"custom_entries"`
}

// CharacterIngestRequest builds the single-shot tool call request for
// character card extraction. Thinking is left to the provider default on the
// initial attempt and only disabled on a thinking/tool_choice 400 retry.
func CharacterIngestRequest(model, content string, providerMaxTokens int) llm.Request {
	request := llm.NewRequest(model, prompts.CharacterIngestMessages(content))
	request.Stream = false
	request.Tools = []models.LLMToolDefinition{prompts.CreateCharacterCardTool}
	request.ToolChoiceName = prompts.CreateCharacterCardTool.Name
	request.MaxTokens = max(providerMaxTokens, MinCharacterIngestTokens)
	if request.AttemptID == "" {
		request.AttemptID = models.NewID()
	}
	request.FailOnLength = true
	return request
}

// ExtractCharacterCard runs the single-shot character card extraction request
// against client and parses the returned tool call into a CharacterCard.
func ExtractCharacterCard(ctx context.Context, client llm.Client, model, content string, providerMaxTokens int) (models.CharacterCard, error) {
	request := CharacterIngestRequest(model, content, providerMaxTokens)
	calls, err := client.CompleteToolCall(ctx, request)
	if err != nil {
		return models.CharacterCard{}, err
	}
	if len(calls) == 0 {
		return models.CharacterCard{}, errors.New("人物卡工具没有返回调用")
	}
	return CharacterCardFromToolCall(calls[0])
}

// CharacterCardFromToolCall turns the one tool call the character ingest
// prompt may return into a world character card.
func CharacterCardFromToolCall(call models.LLMToolCall) (models.CharacterCard, error) {
	if call.FunctionName != prompts.CreateCharacterCardTool.Name {
		return models.CharacterCard{}, fmt.Errorf("模型返回了未知工具 %q", call.FunctionName)
	}
	raw := strings.TrimSpace(call.Arguments)
	if raw == "" || raw == "{}" {
		return models.CharacterCard{}, errors.New("人物卡工具返回空响应")
	}
	var draft characterDraft
	if err := json.Unmarshal([]byte(raw), &draft); err != nil {
		return models.CharacterCard{}, fmt.Errorf("人物卡 JSON 无法解析：%w", err)
	}
	name := strings.TrimSpace(draft.Name)
	if name == "" {
		return models.CharacterCard{}, errors.New("人物卡姓名不能为空")
	}
	card := models.NewCharacterCard(name)
	card.Identity = strings.TrimSpace(draft.Identity)
	card.Personality = strings.TrimSpace(draft.Personality)
	card.Voice = strings.TrimSpace(draft.Voice)
	card.Goals = strings.TrimSpace(draft.Goals)
	card.Boundaries = strings.TrimSpace(draft.Boundaries)
	card.PersonalMemory = strings.TrimSpace(draft.PersonalMemory)
	card.RelationshipAttitudes = strings.TrimSpace(draft.RelationshipAttitudes)
	card.Aliases = models.AliasesExceptName(models.CleanAliases(draft.Aliases), name)
	for _, entry := range draft.CustomEntries {
		title := strings.TrimSpace(entry.Name)
		body := strings.TrimSpace(entry.Content)
		if title == "" || body == "" {
			continue
		}
		card.CustomEntries = append(card.CustomEntries, models.CharacterCardCustomEntry{
			ID:    models.NewID(),
			Title: title,
			Body:  body,
		})
	}
	return card, nil
}

// MergeCharacterCard adds an extracted card to the book. A card that shares a
// canonical name or alias is updated in place, so its id, memories, dynamic
// snapshot and group survive the refresh; an incoming empty field keeps the
// text the author already had.
func MergeCharacterCard(world *models.WorldBook, card models.CharacterCard) (models.CharacterCard, bool) {
	index := models.WorldCharacterIndex(world.Characters, card.Name, card.Aliases)
	if index < 0 {
		card.Aliases = models.AliasesExceptName(models.CleanAliases(card.Aliases), card.Name)
		card.UpdatedAt = models.Now()
		world.Characters = append(world.Characters, card)
		return card, false
	}
	existing := &world.Characters[index]
	card.ID = existing.ID
	card.Name = existing.Name
	card.Memories = existing.Memories
	card.DynamicSnapshot = existing.DynamicSnapshot
	card.GroupID = existing.GroupID
	card.Enabled = existing.Enabled
	card.Aliases = models.MergeAliases(existing.Aliases, models.AliasesExceptName(models.CleanAliases(card.Aliases), existing.Name))
	card.Identity = preferText(card.Identity, existing.Identity)
	card.Personality = preferText(card.Personality, existing.Personality)
	card.Voice = preferText(card.Voice, existing.Voice)
	card.Goals = preferText(card.Goals, existing.Goals)
	card.Boundaries = preferText(card.Boundaries, existing.Boundaries)
	card.PersonalMemory = preferText(card.PersonalMemory, existing.PersonalMemory)
	card.RelationshipAttitudes = preferText(card.RelationshipAttitudes, existing.RelationshipAttitudes)
	card.CustomEntries = mergeCardEntries(existing.CustomEntries, card.CustomEntries)
	card.UpdatedAt = models.Now()
	*existing = card
	return card, true
}

// preferText keeps the incoming field when the model returned one, and the
// author's existing text when it did not.
func preferText(incoming, existing string) string {
	if strings.TrimSpace(incoming) == "" {
		return existing
	}
	return incoming
}

// mergeCardEntries keeps the author's entry ids and updates an entry whose
// title matches, so a repeated ingest does not duplicate a custom field.
func mergeCardEntries(existing, incoming []models.CharacterCardCustomEntry) []models.CharacterCardCustomEntry {
	out := slices.Clone(existing)
	index := make(map[string]int, len(out))
	for i := range out {
		index[models.NormalizeEntityName(out[i].Title)] = i
	}
	for _, entry := range incoming {
		key := models.NormalizeEntityName(entry.Title)
		if key == "" {
			continue
		}
		if i, ok := index[key]; ok {
			if strings.TrimSpace(entry.Body) != "" {
				out[i].Body = entry.Body
			}
			continue
		}
		index[key] = len(out)
		out = append(out, entry)
	}
	return out
}
