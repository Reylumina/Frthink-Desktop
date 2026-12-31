package prompts

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestAgentSystemPromptAndBoundSkills(t *testing.T) {
	agent := models.DefaultAgentProfiles()[0]
	skills := []models.SkillProfile{
		{ID: "s1", Name: "全局文风", Prompt: "保持克制白描。", Enabled: true},
		{ID: "s2", Name: "专属润色", Prompt: "检查动作描写。", Enabled: true, BoundAgentIDs: []string{agent.ID}},
		{ID: "s3", Name: "其他Agent", Prompt: "不应对当前Agent生效。", Enabled: true, BoundAgentIDs: []string{"other-agent"}},
		{ID: "s4", Name: "已停用", Prompt: "不应出现。", Enabled: false},
	}

	got := AgentSystemPrompt(agent, skills, true, true)
	for _, want := range []string{"全局文风", "保持克制白描。", "专属润色", "检查动作描写。", "审批约束"} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in AgentSystemPrompt, got:\n%s", want, got)
		}
	}
	if agent.ID != "writer-agent" || agent.SystemPrompt != "" || agent.ModelRole != "写作模型" {
		t.Fatalf("unexpected default agent profile: %+v", agent)
	}
	for _, unwanted := range []string{"不应对当前Agent生效", "不应出现"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("unexpected %q in AgentSystemPrompt", unwanted)
		}
	}

	msgs := AgentWritingMessages(PromptAssembly{}, agent, models.AppSettings{
		SkillProfiles:        skills,
		RequireAgentApproval: true,
	}, nil, "润色第一章")
	if len(msgs) < 2 || msgs[0].Role != "system" || !strings.Contains(msgs[0].Content, "全局文风") {
		t.Fatalf("unexpected AgentWritingMessages: %+v", msgs)
	}
}
