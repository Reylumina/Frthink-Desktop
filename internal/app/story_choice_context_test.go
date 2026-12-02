package app

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

// The branch request is only as good as the baseline it carries, so the app has to
// hand over the preset, the enabled skills, the flavor rules and the shared world the
// author switched on for this book.
func TestStoryChoiceContextCarriesTheBaseline(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("分支上下文")
	s := a.session
	a.settings.GlobalPreset = "冷硬现实主义"
	a.settings.AIFlavorRules = "少用成语"
	a.settings.Skills = []models.Skill{
		{ID: "s1", Name: "语气", Content: "短句为主", Enabled: true},
		{ID: "s2", Name: "停用的技能", Content: "不该出现", Enabled: false},
	}
	a.settings.UniverseEntries = []models.UniverseEntry{
		{ID: "u1", Title: "北境", Body: "常年落雪", Enabled: true},
	}
	s.Payload.EnabledUniverseEntryIDs = []string{"u1"}
	s.Payload.World.StyleTemplate = "克制，留白"
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "让这一场收得更冷"),
	}

	context := a.storyChoiceContext(s)
	baseline := strings.Join(context.CreativeBaseline, "\n")
	for _, want := range []string{"冷硬现实主义", "# 语气", "用户确认的写作偏好：", "# 宇宙共享：北境", "仿写模板：", "克制，留白"} {
		if !strings.Contains(baseline, want) {
			t.Fatalf("baseline missing %q: %s", want, baseline)
		}
	}
	if strings.Contains(baseline, "不该出现") {
		t.Fatalf("a disabled skill reached the baseline: %s", baseline)
	}
	if len(context.RecentDialogue) != 1 {
		t.Fatalf("transcript = %d messages, want the dialog", len(context.RecentDialogue))
	}
}
