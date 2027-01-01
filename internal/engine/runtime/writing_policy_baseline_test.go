package runtime

import (
	"reflect"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
	"frthink/internal/core/revision"
)

func TestBaselineWritingInstructionsCustomized(t *testing.T) {
	tests := []struct {
		name     string
		settings models.AppSettings
		want     bool
	}{
		{name: "zero value", want: false},
		{
			name: "explicit defaults",
			settings: models.AppSettings{
				WorldBuildInstruction:  prompts.WorldBuildInstructionDefault,
				PlotOutlineInstruction: prompts.PlotOutlineInstructionDefault,
				ImitationInstruction:   prompts.ImitationInstructionDefault,
			},
			want: false,
		},
		{
			name: "whitespace only",
			settings: models.AppSettings{
				WorldBuildInstruction:  " \t ",
				PlotOutlineInstruction: "\n",
				ImitationInstruction:   "  ",
			},
			want: false,
		},
		{
			name:     "custom world build",
			settings: models.AppSettings{WorldBuildInstruction: "自定义世界建立"},
			want:     true,
		},
		{
			name:     "custom plot outline",
			settings: models.AppSettings{PlotOutlineInstruction: "自定义剧情提取"},
			want:     true,
		},
		{
			name:     "custom imitation",
			settings: models.AppSettings{ImitationInstruction: "自定义仿写模板"},
			want:     true,
		},
		{
			name:     "default with surrounding whitespace",
			settings: models.AppSettings{WorldBuildInstruction: " " + prompts.WorldBuildInstructionDefault + " "},
			want:     true,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := WritingInstructionsCustomized(testCase.settings); got != testCase.want {
				t.Fatalf("WritingInstructionsCustomized() = %v, want %v", got, testCase.want)
			}
		})
	}
}

func TestBaselineResetWritingInstructions(t *testing.T) {
	for _, target := range []WritingInstructionReset{
		ResetAllWritingInstructions,
		ResetPlotOutlineInstruction,
		ResetImitationInstruction,
	} {
		ResetWritingInstructions(nil, target)
	}
	tests := []struct {
		name                 string
		target               WritingInstructionReset
		wantWorldBuild       string
		wantPlotOutline      string
		wantImitation        string
		wantUnrelatedSetting bool
	}{
		{
			name:                 "all",
			target:               ResetAllWritingInstructions,
			wantWorldBuild:       prompts.WorldBuildInstructionDefault,
			wantPlotOutline:      prompts.PlotOutlineInstructionDefault,
			wantImitation:        prompts.ImitationInstructionDefault,
			wantUnrelatedSetting: true,
		},
		{
			name:                 "plot outline only",
			target:               ResetPlotOutlineInstruction,
			wantWorldBuild:       "自定义世界建立",
			wantPlotOutline:      prompts.PlotOutlineInstructionDefault,
			wantImitation:        "自定义仿写模板",
			wantUnrelatedSetting: true,
		},
		{
			name:                 "imitation only",
			target:               ResetImitationInstruction,
			wantWorldBuild:       "自定义世界建立",
			wantPlotOutline:      "自定义剧情提取",
			wantImitation:        prompts.ImitationInstructionDefault,
			wantUnrelatedSetting: true,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			settings := models.AppSettings{
				WorldBuildInstruction:  "自定义世界建立",
				PlotOutlineInstruction: "自定义剧情提取",
				ImitationInstruction:   "自定义仿写模板",
				StreamByDefault:        true,
			}
			ResetWritingInstructions(&settings, testCase.target)
			if settings.WorldBuildInstruction != testCase.wantWorldBuild ||
				settings.PlotOutlineInstruction != testCase.wantPlotOutline ||
				settings.ImitationInstruction != testCase.wantImitation ||
				settings.StreamByDefault != testCase.wantUnrelatedSetting {
				t.Fatalf("ResetWritingInstructions() = %+v", settings)
			}
		})
	}
}

func TestBaselineWritingPOVNote(t *testing.T) {
	enabled := true
	disabled := false
	tests := []struct {
		name        string
		instruction string
		world       models.WorldBook
	}{
		{name: "zero value world and empty instruction"},
		{
			name:        "unresolved empty world",
			instruction: "以陌生人的视角续写",
		},
		{
			name:        "resolved enabled character",
			instruction: "以林舟的视角续写",
			world: models.WorldBook{Characters: []models.CharacterCard{
				{ID: "c1", Name: "林舟", Enabled: &enabled},
			}},
		},
		{
			name:        "resolved by alias",
			instruction: "从阿舟的视角写",
			world: models.WorldBook{Characters: []models.CharacterCard{
				{ID: "c1", Name: "林舟", Aliases: []string{"阿舟"}, Enabled: &enabled},
			}},
		},
		{
			name:        "disabled character is unresolved",
			instruction: "以林舟的视角续写",
			world: models.WorldBook{Characters: []models.CharacterCard{
				{ID: "c1", Name: "林舟", Enabled: &disabled},
			}},
		},
		{
			name:        "ambiguous active characters",
			instruction: "以林舟的视角续写",
			world: models.WorldBook{Characters: []models.CharacterCard{
				{ID: "c1", Name: "林舟", Enabled: &enabled},
				{ID: "c2", Name: "林舟", Enabled: &enabled},
			}},
		},
		{
			name:        "omniscient reset",
			instruction: "以林舟的视角续写，然后改为全知视角",
			world: models.WorldBook{Characters: []models.CharacterCard{
				{ID: "c1", Name: "林舟", Enabled: &enabled},
			}},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := WritingPOVNote(testCase.instruction, testCase.world)
			active := prompts.ActiveCharacters(testCase.world)
			want := prompts.WritingPOVBlock(
				prompts.ResolveNarrativePOV(prompts.ParseNarrativePOV(testCase.instruction), active),
			).Body
			if got != want {
				t.Fatalf("WritingPOVNote() = %q, want %q", got, want)
			}
			if got == "" {
				t.Fatal("WritingPOVNote() returned an empty note")
			}
		})
	}
}

func TestBaselineRevisionCharacterVoices(t *testing.T) {
	enabled := true
	disabled := false
	tests := []struct {
		name  string
		world models.WorldBook
		want  []revision.CharacterVoice
	}{
		{
			name: "zero value world",
			want: []revision.CharacterVoice{},
		},
		{
			name:  "empty collections",
			world: models.WorldBook{Characters: []models.CharacterCard{}, CharacterGroups: []models.CharacterGroup{}},
			want:  []revision.CharacterVoice{},
		},
		{
			name: "filters inactive and blank voices",
			world: models.WorldBook{
				CharacterGroups: []models.CharacterGroup{
					{ID: "enabled", Name: "在场", Enabled: true},
					{ID: "disabled", Name: "离场", Enabled: false},
				},
				Characters: []models.CharacterCard{
					{ID: "c1", Name: "  林舟  ", Voice: "  低沉、克制  ", Enabled: &enabled},
					{ID: "c2", Name: "停用角色", Voice: "不应出现", Enabled: &disabled},
					{ID: "c3", Name: "群组停用", Voice: "不应出现", GroupID: "disabled", Enabled: &enabled},
					{ID: "c4", Name: "空白声线", Voice: " \t\n ", Enabled: &enabled},
					{ID: "c5", Name: "沈雾", Voice: "\t冷静\n", GroupID: "enabled", Enabled: &enabled},
				},
			},
			want: []revision.CharacterVoice{
				{Name: "  林舟  ", Voice: "低沉、克制"},
				{Name: "沈雾", Voice: "冷静"},
			},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := RevisionCharacterVoices(testCase.world); !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("RevisionCharacterVoices() = %#v, want %#v", got, testCase.want)
			}
		})
	}
}
