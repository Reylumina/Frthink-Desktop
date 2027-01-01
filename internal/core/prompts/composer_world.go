package prompts

import (
	"strconv"
	"strings"

	"frthink/internal/core/models"
)

// WorldRefreshMessages builds the character extraction request.
func WorldRefreshMessages(existingCharacters []models.CharacterCard, existingStyleTemplate, digest string, incremental, wholeText bool, segment *Segment, targetCharacter, worldBuildInstruction string) []models.LLMMessage {
	in := newWorldRefreshPromptInput(existingCharacters, existingStyleTemplate, digest, incremental, wholeText, segment, targetCharacter, worldBuildInstruction)
	messages := make([]models.LLMMessage, 0, 2)
	if system := SystemPrompt(in.systemBlocks()); system != "" {
		messages = append(messages, models.SystemMessage(system))
	}
	messages = append(messages, models.UserMessage(in.userInstruction()))
	return messages
}

type worldRefreshPromptInput struct {
	existingStyleTemplate string
	digest                string
	digestHash            string
	segment               *Segment
	segmentSuffix         string
	incremental           bool
	wholeText             bool
	characterLines        []string
	targetCharacter       string
	worldBuildInstruction string
}

func newWorldRefreshPromptInput(existingCharacters []models.CharacterCard, existingStyleTemplate, digest string, incremental, wholeText bool, segment *Segment, targetCharacter, worldBuildInstruction string) worldRefreshPromptInput {
	in := worldRefreshPromptInput{
		existingStyleTemplate: existingStyleTemplate,
		digest:                digest,
		segment:               segment,
		segmentSuffix:         "1",
		incremental:           incremental,
		wholeText:             wholeText,
		targetCharacter:       targetCharacter,
		worldBuildInstruction: worldBuildInstruction,
	}
	if segment != nil {
		in.segmentSuffix = strconv.Itoa(segment.Index)
	}
	if digest != "" || len(existingCharacters) > 0 {
		in.digestHash = ShortHash(digest)
	}
	in.characterLines = make([]string, 0, len(existingCharacters))
	for _, card := range existingCharacters {
		in.characterLines = append(in.characterLines, CharacterBaseline(card))
	}
	return in
}

func (in worldRefreshPromptInput) systemBlocks() []PromptBlock {
	var blocks []PromptBlock
	blocks = append(blocks, in.contractBlock())
	if block, ok := in.instructionBlock(); ok {
		blocks = append(blocks, block)
	}
	if block, ok := in.incrementalBaselineBlock(); ok {
		blocks = append(blocks, block)
	}
	if block, ok := in.digestBlock(); ok {
		blocks = append(blocks, block)
	}
	if block, ok := in.existingCharactersBlock(); ok {
		blocks = append(blocks, block)
	}
	return blocks
}

func (in worldRefreshPromptInput) contractBlock() PromptBlock {
	return PromptBlock{
		Key:      TaskOutputContractKey,
		Category: CategoryAgentPrompt,
		Title:    TaskOutputContractTitle,
		Body:     CharacterJSONContract(false, in.targetCharacter, in.incremental),
		Locked:   true,
	}
}

func (in worldRefreshPromptInput) instructionBlock() (PromptBlock, bool) {
	instruction := in.worldBuildInstruction
	if instruction == "" {
		instruction = WorldBuildInstructionDefault
	}
	if instruction == "" {
		return PromptBlock{}, false
	}
	return PromptBlock{
		Key:      "setting:world-build-instruction",
		Category: CategoryAgentPrompt,
		Title:    "世界建立要求",
		Body:     instruction,
		Locked:   true,
	}, true
}

func (in worldRefreshPromptInput) incrementalBaselineBlock() (PromptBlock, bool) {
	if !in.incremental {
		return PromptBlock{}, false
	}
	baseline := make([]string, 0, 2)
	if len(in.characterLines) > 0 {
		baseline = append(baseline, strings.Join(in.characterLines, "\n"))
	}
	if in.existingStyleTemplate != "" {
		baseline = append(baseline, in.existingStyleTemplate)
	}
	if len(baseline) == 0 {
		return PromptBlock{}, false
	}
	return PromptBlock{
		Key:      ReadonlyIncrementalBaselineKey,
		Category: CategoryWorldbook,
		Title:    ReadonlyIncrementalBaselineTitle,
		Body:     strings.Join(baseline, "\n\n"),
		Locked:   true,
	}, true
}

func (in worldRefreshPromptInput) digestBlock() (PromptBlock, bool) {
	if in.digest == "" {
		return PromptBlock{}, false
	}
	key := "task:character-extraction:" + in.digestHash + ":" + in.segmentSuffix
	body := SegmentBody(in.digest, in.segment)
	if in.wholeText {
		key = "task:whole-manuscript:" + in.digestHash
		body = in.digest
	}
	return PromptBlock{
		Key:      key,
		Category: CategoryAuthoritativeBody,
		Title:    "正文",
		Body:     body,
		Locked:   true,
	}, true
}

func (in worldRefreshPromptInput) existingCharactersBlock() (PromptBlock, bool) {
	if len(in.characterLines) == 0 {
		return PromptBlock{}, false
	}
	return PromptBlock{
		Key:      "task:existing-character-cards:" + in.digestHash + ":" + in.segmentSuffix,
		Category: CategoryCharacter,
		Title:    ExistingCharacterCardsTitle,
		Body:     strings.Join(in.characterLines, "\n"),
		Locked:   true,
	}, true
}

func (in worldRefreshPromptInput) userInstruction() string {
	if !in.wholeText {
		return SegmentExtractionMessage(in.incremental, in.segment)
	}
	instruction := WholeTextWorldRefreshInstruction
	if in.incremental {
		instruction += IncrementalRefreshClause
	}
	return instruction
}
