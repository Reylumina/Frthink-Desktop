package prompts

import (
	"slices"
	"strings"

	"frthink/internal/core/models"
)

// ActiveSkillProfiles returns enabled SkillProfile items that apply to agentID
// (either unbound global skills or explicitly bound to agentID).
func ActiveSkillProfiles(skills []models.SkillProfile, agentID string) []models.SkillProfile {
	var out []models.SkillProfile
	for _, sk := range skills {
		if !sk.Enabled || strings.TrimSpace(sk.Prompt) == "" {
			continue
		}
		if len(sk.BoundAgentIDs) == 0 || (agentID != "" && slices.Contains(sk.BoundAgentIDs, agentID)) {
			out = append(out, sk)
		}
	}
	return out
}

// AgentSystemPrompt formats the system prompt for a writing agent together with
// its active SkillProfile instructions and approval constraints.
func AgentSystemPrompt(agent models.AgentProfile, skills []models.SkillProfile, requireApproval, requireWorldApproval bool) string {
	var b strings.Builder
	if strings.TrimSpace(agent.SystemPrompt) != "" {
		b.WriteString(strings.TrimSpace(agent.SystemPrompt))
	}
	if active := ActiveSkillProfiles(skills, agent.ID); len(active) > 0 {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("## 技能规范\n")
		for _, sk := range active {
			b.WriteString("### ")
			b.WriteString(sk.Name)
			b.WriteString("\n")
			b.WriteString(strings.TrimSpace(sk.Prompt))
			b.WriteString("\n")
		}
	}
	if requireApproval || requireWorldApproval {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("## 审批约束\n")
		if requireApproval {
			b.WriteString("- 对正文进行直接修改或重写前，先给出修改方案并等待用户确认。\n")
		}
		if requireWorldApproval {
			b.WriteString("- 对人物卡、事件或世界书进行变更前，先说明变更依据并等待用户确认。\n")
		}
	}
	return strings.TrimSpace(b.String())
}
