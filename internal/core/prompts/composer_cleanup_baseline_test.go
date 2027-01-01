package prompts_test

import (
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

func TestFromConversationSummaryGuardBaseline(t *testing.T) {
	keyA := (models.SummaryKey{}).MessageKey("m1", "用户一")
	keyB := (models.SummaryKey{}).MessageKey("m2", "用户二")
	validHash := (models.SummaryKey{}).SourceHash([]string{keyA, keyB})
	nonUserKey := "assistant:m1"
	tests := []struct {
		name  string
		world models.WorldBook
		want  string
	}{
		{
			name: "valid summary",
			world: baselineSummaryWorld(
				[]string{keyA, keyB},
				validHash,
				"长期规则",
				1,
				true,
			),
			want: "长期规则",
		},
		{
			name: "disabled",
			world: baselineSummaryWorld(
				[]string{keyA},
				(models.SummaryKey{}).SourceHash([]string{keyA}),
				"长期规则",
				1,
				false,
			),
		},
		{
			name: "unsupported rules version",
			world: baselineSummaryWorld(
				[]string{keyA},
				(models.SummaryKey{}).SourceHash([]string{keyA}),
				"长期规则",
				2,
				true,
			),
		},
		{
			name: "blank rules",
			world: baselineSummaryWorld(
				[]string{keyA},
				(models.SummaryKey{}).SourceHash([]string{keyA}),
				" \n\t ",
				1,
				true,
			),
		},
		{
			name: "empty-rules marker",
			world: baselineSummaryWorld(
				[]string{keyA},
				(models.SummaryKey{}).SourceHash([]string{keyA}),
				prompts.MarkerNoLongTermRules,
				1,
				true,
			),
		},
		{
			name:  "hash without source keys",
			world: baselineSummaryWorld(nil, "non-empty", "长期规则", 1, true),
		},
		{
			name: "non-user source key",
			world: baselineSummaryWorld(
				[]string{nonUserKey},
				(models.SummaryKey{}).SourceHash([]string{nonUserKey}),
				"长期规则",
				1,
				true,
			),
		},
		{
			name: "hash mismatch",
			world: baselineSummaryWorld(
				[]string{keyA, keyB},
				"mismatch",
				"长期规则",
				1,
				true,
			),
		},
		{
			name: "raw rules whitespace preserved",
			world: baselineSummaryWorld(
				[]string{keyA},
				(models.SummaryKey{}).SourceHash([]string{keyA}),
				"  长期规则  ",
				1,
				true,
			),
			want: "  长期规则  ",
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := prompts.From(
				testCase.world,
				"稿件",
				"补充",
				models.AppSettings{},
				"proj",
				nil,
				prompts.FullBodyRange(),
			)
			if got.ConversationSummary != testCase.want {
				t.Fatalf("ConversationSummary = %q, want %q", got.ConversationSummary, testCase.want)
			}
			if got.ProjectID != "proj" || got.Body != "稿件" || got.ProjectAssistantInstruction != "补充" {
				t.Fatalf("basic fields changed: %+v", got)
			}
		})
	}
}

func baselineSummaryWorld(
	keys []string,
	hash string,
	rules string,
	version int,
	enabled bool,
) models.WorldBook {
	return models.WorldBook{
		SummarySourceMessageKeys: keys,
		SummarySourceHash:        hash,
		LongTermRules:            rules,
		SummaryRulesVersion:      version,
		SummaryEnabled:           enabled,
	}
}
