package prompts

import (
	"strconv"
	"strings"

	"frthink/internal/core/models"
)

// WorldRefreshMessages builds the character extraction request.
func WorldRefreshMessages(existingCharacters []models.CharacterCard, existingStyleTemplate, digest string, incremental, wholeText bool, segment *Segment, targetCharacter, worldBuildInstruction string) []models.LLMMessage {
	segmentSuffix := "1"
	if segment != nil {
		segmentSuffix = strconv.Itoa(segment.Index)
	}
	var digestHash string
	if digest != "" || len(existingCharacters) > 0 {
		digestHash = ShortHash(digest)
	}
	characterLines := make([]string, 0, len(existingCharacters))
	for _, card := range existingCharacters {
		characterLines = append(characterLines, CharacterBaseline(card))
	}
	var blocks []PromptBlock
	blocks = append(blocks, PromptBlock{
		Key:      TaskOutputContractKey,
		Category: CategoryAgentPrompt,
		Title:    TaskOutputContractTitle,
		Body:     CharacterJSONContract(false, targetCharacter, incremental),
		Locked:   true,
	})
	instruction := worldBuildInstruction
	if instruction == "" {
		instruction = WorldBuildInstructionDefault
	}
	if instruction != "" {
		blocks = append(blocks, PromptBlock{
			Key:      "setting:world-build-instruction",
			Category: CategoryAgentPrompt,
			Title:    "世界建立要求",
			Body:     instruction,
			Locked:   true,
		})
	}
	if incremental {
		baseline := make([]string, 0, 2)
		if len(characterLines) > 0 {
			baseline = append(baseline, strings.Join(characterLines, "\n"))
		}
		if existingStyleTemplate != "" {
			baseline = append(baseline, existingStyleTemplate)
		}
		if len(baseline) > 0 {
			blocks = append(blocks, PromptBlock{
				Key:      ReadonlyIncrementalBaselineKey,
				Category: CategoryWorldbook,
				Title:    ReadonlyIncrementalBaselineTitle,
				Body:     strings.Join(baseline, "\n\n"),
				Locked:   true,
			})
		}
	}
	if digest != "" {
		key := "task:character-extraction:" + digestHash + ":" + segmentSuffix
		if wholeText {
			key = "task:whole-manuscript:" + digestHash
		}
		body := SegmentBody(digest, segment)
		if wholeText {
			body = digest
		}
		blocks = append(blocks, PromptBlock{
			Key:      key,
			Category: CategoryAuthoritativeBody,
			Title:    "正文",
			Body:     body,
			Locked:   true,
		})
	}
	if len(characterLines) > 0 {
		blocks = append(blocks, PromptBlock{
			Key:      "task:existing-character-cards:" + digestHash + ":" + segmentSuffix,
			Category: CategoryCharacter,
			Title:    ExistingCharacterCardsTitle,
			Body:     strings.Join(characterLines, "\n"),
			Locked:   true,
		})
	}

	instructionText := ""
	if wholeText {
		instructionText = WholeTextWorldRefreshInstruction
		if incremental {
			instructionText += IncrementalRefreshClause
		}
	} else {
		instructionText = SegmentExtractionMessage(incremental, segment)
	}

	messages := make([]models.LLMMessage, 0, 2)
	if system := SystemPrompt(blocks); system != "" {
		messages = append(messages, models.SystemMessage(system))
	}
	messages = append(messages, models.UserMessage(instructionText))
	return messages
}
