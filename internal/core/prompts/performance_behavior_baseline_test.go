package prompts_test

import (
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

func TestBaselineSystemPromptConcatenation(t *testing.T) {
	blocks := []prompts.PromptBlock{
		{Key: "empty", Title: "空", Body: ""},
		{Key: "plain", Title: "标题", Body: "正文一"},
		{Key: "own", Title: "不会显示", Body: "正文二", HasOwnHeading: true},
		{Key: "untitled", Body: "正文三"},
		{Key: "tail", Title: "末项", Body: "正文四"},
	}
	want := "# 标题\n正文一\n\n正文二\n\n正文三\n\n# 末项\n正文四"
	if got := prompts.SystemPrompt(blocks); got != want {
		t.Fatalf("SystemPrompt() = %q, want %q", got, want)
	}
}

func TestBaselineFromWorldbooksNilWhenNoneIncluded(t *testing.T) {
	worlds := []models.WorldBook{
		{},
		{WorldbookEntries: []models.WorldbookEntry{{Title: "停用词条", Body: "正文"}}},
		{WorldbookEntries: []models.WorldbookEntry{{Title: "演绎剧本", Body: "正文", Enabled: true}}},
	}
	for _, world := range worlds {
		got := prompts.From(world, "", "", models.AppSettings{}, "project", nil, prompts.FullBodyRange())
		if got.Worldbooks != nil {
			t.Fatalf("From(...).Worldbooks = %#v, want nil", got.Worldbooks)
		}
	}
}
