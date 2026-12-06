package prompts

import (
	"fmt"
	"strings"

	"frthink/internal/core/models"
)

// WorldRefreshMessages builds the character extraction request.
func WorldRefreshMessages(existingCharacters []models.CharacterCard, existingStyleTemplate, digest string, incremental, wholeText bool, segment *Segment, targetCharacter, worldBuildInstruction string) []models.LLMMessage {
	segmentSuffix := "1"
	if segment != nil {
		segmentSuffix = fmt.Sprintf("%d", segment.Index)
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
		if len(existingCharacters) > 0 {
			lines := make([]string, 0, len(existingCharacters))
			for _, card := range existingCharacters {
				lines = append(lines, CharacterBaseline(card))
			}
			baseline = append(baseline, strings.Join(lines, "\n"))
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
		key := "task:character-extraction:" + ShortHash(digest) + ":" + segmentSuffix
		if wholeText {
			key = "task:whole-manuscript:" + ShortHash(digest)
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
	if len(existingCharacters) > 0 {
		lines := make([]string, 0, len(existingCharacters))
		for _, card := range existingCharacters {
			lines = append(lines, CharacterBaseline(card))
		}
		blocks = append(blocks, PromptBlock{
			Key:      "task:existing-character-cards:" + ShortHash(digest) + ":" + segmentSuffix,
			Category: CategoryCharacter,
			Title:    ExistingCharacterCardsTitle,
			Body:     strings.Join(lines, "\n"),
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
