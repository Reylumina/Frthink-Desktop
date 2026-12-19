package app

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

func (a *App) agentModeSettings(c *ui.Context) {
	if compactSwitchRow(c, &a.agentMode, "启用写作 Agent 模式") {
		a.Toast(map[bool]string{true: "已启用写作 Agent 模式", false: "已切换为标准对话模式"}[a.agentMode])
	}
	divider(c)
	if compactSwitchRow(c, &a.settings.RequireAgentApproval, "正文修改需人工确认") {
		a.scheduleSettingsSave()
	}
	divider(c)
	if compactSwitchRow(c, &a.settings.RequireWorldApproval, "世界观/人物变更需人工确认") {
		a.scheduleSettingsSave()
	}
}

func (a *App) agentProfileEditor(c *ui.Context, active models.AgentProfile) models.AgentProfile {
	ui.Column(c).FillWidth().Gap(Space2).Children(func() {
		a.agentProfileSelector(c, &active)
		a.agentProfileFields(c, active.ID)
	})
	return active
}

func (a *App) agentProfileSelector(c *ui.Context, active *models.AgentProfile) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
		agentLabels := make([]string, len(a.settings.Agents))
		currentAgentLabel := active.Name
		for i, ag := range a.settings.Agents {
			agentLabels[i] = ag.Name
		}
		selectedAgent := currentAgentLabel
		ui.Column(c).Width(200).Children(func() {
			settingSelect(c, &selectedAgent, agentLabels)
		})
		for _, ag := range a.settings.Agents {
			if ag.Name == selectedAgent && ag.ID != active.ID {
				a.activeAgentID = ag.ID
				*active = ag
				break
			}
		}
		ui.Spacer(c).Grow(1)
		if textAction(c, "新增 Agent").Clicked() {
			a.addAgentProfile()
		}
		if len(a.settings.Agents) > 1 && textAction(c, "删除").Clicked() {
			a.deleteAgentProfile(active.ID)
		}
	})
}

func (a *App) addAgentProfile() {
	newAg := models.AgentProfile{
		ID:           models.NewID(),
		Name:         fmt.Sprintf("Agent %d", len(a.settings.Agents)+1),
		Role:         "自定义写作角色",
		SystemPrompt: "你是一个专注于长篇小说创作的写作 Agent。",
		ModelRole:    "writing",
		Enabled:      true,
	}
	a.settings.Agents = append(a.settings.Agents, newAg)
	a.activeAgentID = newAg.ID
	a.scheduleSettingsSave()
}

func (a *App) deleteAgentProfile(agentID string) {
	for idx, ag := range a.settings.Agents {
		if ag.ID == agentID {
			a.settings.Agents = append(a.settings.Agents[:idx], a.settings.Agents[idx+1:]...)
			a.activeAgentID = a.settings.Agents[0].ID
			a.scheduleSettingsSave()
			break
		}
	}
}

func (a *App) agentProfileFields(c *ui.Context, agentID string) {
	for i := range a.settings.Agents {
		if a.settings.Agents[i].ID != agentID {
			continue
		}
		ui.Row(c).FillWidth().Gap(PanelGutter).Children(func() {
			ui.Column(c).Grow(1).Gap(Space1).Children(func() {
				settingLabel(c, "Agent 名称")
				prevName := a.settings.Agents[i].Name
				settingTextInput(c, &a.settings.Agents[i].Name, "Agent 名称", "Agent 名称", false)
				if a.settings.Agents[i].Name != prevName {
					a.scheduleSettingsSave()
				}
			})
			ui.Column(c).Grow(1).Gap(Space1).Children(func() {
				settingLabel(c, "角色定位")
				prevRole := a.settings.Agents[i].Role
				settingTextInput(c, &a.settings.Agents[i].Role, "角色定位", "角色定位", false)
				if a.settings.Agents[i].Role != prevRole {
					a.scheduleSettingsSave()
				}
			})
		})
		if kit.TextArea(c, &a.settings.Agents[i].SystemPrompt).Height(84).
			Placeholder("输入 Agent 系统规范…").Changed() {
			a.scheduleSettingsSave()
		}
		break
	}
}

func (a *App) skillProfilesEditor(c *ui.Context, p palette, activeAgentID string) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
		ui.Text(c, fmt.Sprintf("SkillProfile（%d 个）", len(a.settings.SkillProfiles))).
			FontSize(TypeSmallSize).FontWeight(600).TextColor(p.Ink).Grow(1)
		if textAction(c, "新增 Skill").Clicked() {
			a.addSkillProfile(activeAgentID)
		}
	})
	deleteSkillIdx := -1
	for i := range a.settings.SkillProfiles {
		if a.skillProfileRow(c, i, activeAgentID) {
			deleteSkillIdx = i
		}
	}
	if deleteSkillIdx >= 0 && deleteSkillIdx < len(a.settings.SkillProfiles) {
		a.deleteSkillProfile(deleteSkillIdx)
	}
}

func (a *App) addSkillProfile(agentID string) {
	a.settings.SkillProfiles = append(a.settings.SkillProfiles, models.SkillProfile{
		ID:            models.NewID(),
		Name:          "新 Skill",
		Prompt:        "",
		Enabled:       true,
		BoundAgentIDs: []string{agentID},
	})
	a.scheduleSettingsSave()
}

func (a *App) deleteSkillProfile(index int) {
	a.settings.SkillProfiles = append(a.settings.SkillProfiles[:index], a.settings.SkillProfiles[index+1:]...)
	a.scheduleSettingsSave()
}

func (a *App) skillProfileRow(c *ui.Context, index int, activeAgentID string) bool {
	sk := &a.settings.SkillProfiles[index]
	deleteClicked := false
	ui.Column(c).FillWidth().Gap(Space2).Padding(Space2, 0).Children(func() {
		ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
			if kit.TextInput(c, &sk.Name).Placeholder("Skill 名称").Grow(1).Changed() {
				a.scheduleSettingsSave()
			}
			bound := slices.Contains(sk.BoundAgentIDs, activeAgentID)
			bindLabel := "绑定当前"
			if bound {
				bindLabel = "已绑定当前"
			}
			if textAction(c, bindLabel).Clicked() {
				a.toggleSkillBinding(sk, activeAgentID)
			}
			if compactSwitch(c, &sk.Enabled, "启用 "+sk.Name).Clicked() {
				a.scheduleSettingsSave()
			}
			if textAction(c, "删除").Clicked() {
				deleteClicked = true
			}
		})
		if kit.TextArea(c, &sk.Prompt).Height(64).
			Placeholder("Skill 提示词（对绑定的 Agent 与写作请求生效）…").Changed() {
			a.scheduleSettingsSave()
		}
	})
	return deleteClicked
}

func (a *App) toggleSkillBinding(sk *models.SkillProfile, agentID string) {
	if slices.Contains(sk.BoundAgentIDs, agentID) {
		var next []string
		for _, id := range sk.BoundAgentIDs {
			if id != agentID {
				next = append(next, id)
			}
		}
		sk.BoundAgentIDs = next
	} else {
		sk.BoundAgentIDs = append(sk.BoundAgentIDs, agentID)
	}
	a.scheduleSettingsSave()
}
