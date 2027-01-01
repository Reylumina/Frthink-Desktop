package runtime

import (
	"strings"

	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
	"frthink/internal/core/revision"
)

// WritingInstructionReset selects which world-build instruction defaults to restore.
type WritingInstructionReset uint8

const (
	// ResetAllWritingInstructions restores all three world-build instructions.
	ResetAllWritingInstructions WritingInstructionReset = iota
	// ResetPlotOutlineInstruction restores the plot-outline instruction only.
	ResetPlotOutlineInstruction
	// ResetImitationInstruction restores the imitation-template instruction only.
	ResetImitationInstruction
)

// WritingInstructionsCustomized reports whether any world-build instruction
// differs from the shipped defaults.
func WritingInstructionsCustomized(settings models.AppSettings) bool {
	return (strings.TrimSpace(settings.WorldBuildInstruction) != "" &&
		settings.WorldBuildInstruction != prompts.WorldBuildInstructionDefault) ||
		(strings.TrimSpace(settings.PlotOutlineInstruction) != "" &&
			settings.PlotOutlineInstruction != prompts.PlotOutlineInstructionDefault) ||
		(strings.TrimSpace(settings.ImitationInstruction) != "" &&
			settings.ImitationInstruction != prompts.ImitationInstructionDefault)
}

// ResetWritingInstructions restores the selected world-build instruction
// defaults. A nil settings pointer is a no-op.
func ResetWritingInstructions(settings *models.AppSettings, target WritingInstructionReset) {
	if settings == nil {
		return
	}
	switch target {
	case ResetPlotOutlineInstruction:
		settings.PlotOutlineInstruction = prompts.PlotOutlineInstructionDefault
	case ResetImitationInstruction:
		settings.ImitationInstruction = prompts.ImitationInstructionDefault
	default:
		settings.WorldBuildInstruction = prompts.WorldBuildInstructionDefault
		settings.PlotOutlineInstruction = prompts.PlotOutlineInstructionDefault
		settings.ImitationInstruction = prompts.ImitationInstructionDefault
	}
}

// WritingPOVNote returns the P11/POV note injected into a writing request.
func WritingPOVNote(instruction string, world models.WorldBook) string {
	active := prompts.ActiveCharacters(world)
	return prompts.WritingPOVBlock(prompts.ResolveNarrativePOV(prompts.ParseNarrativePOV(instruction), active)).Body
}

// RevisionCharacterVoices returns trimmed voice references for enabled
// characters, preserving active-card order.
func RevisionCharacterVoices(world models.WorldBook) []revision.CharacterVoice {
	active := prompts.ActiveCharacters(world)
	voices := make([]revision.CharacterVoice, 0, len(active))
	for _, character := range active {
		if voice := strings.TrimSpace(character.Voice); voice != "" {
			voices = append(voices, revision.CharacterVoice{Name: character.Name, Voice: voice})
		}
	}
	return voices
}
