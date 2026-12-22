package app

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

func (a *App) agentModeSettings() {
	settingSwitch(&a.agentMode, "启用写作 Agent 模式", func() {
		a.Toast(map[bool]string{true: "已启用写作 Agent 模式", false: "已切换为标准对话模式"}[a.agentMode])
		a.Invalidate()
	})
	divider()
	settingSwitch(&a.settings.RequireAgentApproval, "正文修改需人工确认", func() {
		a.scheduleSettingsSave()
		a.Invalidate()
	})
	divider()
	settingSwitch(&a.settings.RequireWorldApproval, "世界观/人物变更需人工确认", func() {
		a.scheduleSettingsSave()
		a.Invalidate()
	})
}

func (a *App) agentProfileEditor(active models.AgentProfile) models.AgentProfile {
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
		a.agentProfileSelector(&active)
		a.agentProfileFields(active.ID)
	})
	return active
}

func (a *App) agentProfileSelector(active *models.AgentProfile) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
		agentLabels := make([]string, len(a.settings.Agents))
		currentAgentLabel := active.Name
		for i, ag := range a.settings.Agents {
			agentLabels[i] = ag.Name
		}
		selectedAgent := currentAgentLabel
		ui.Column().Style(style.Width(200)).Children(func() {
			settingSelect(&selectedAgent, agentLabels)
		})
		for _, ag := range a.settings.Agents {
			if ag.Name == selectedAgent && ag.ID != active.ID {
				a.activeAgentID = ag.ID
				*active = ag
				break
			}
		}
		ui.Spacer().Style(style.Grow(1))
		textAction("新增 Agent").OnClick(func() {
			a.addAgentProfile()
		})
		if len(a.settings.Agents) > 1 {
			textAction("删除").OnClick(func() {
				a.deleteAgentProfile(active.ID)
			})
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
	a.Invalidate()
}

func (a *App) deleteAgentProfile(agentID string) {
	for idx, ag := range a.settings.Agents {
		if ag.ID == agentID {
			a.settings.Agents = append(a.settings.Agents[:idx], a.settings.Agents[idx+1:]...)
			a.activeAgentID = a.settings.Agents[0].ID
			a.scheduleSettingsSave()
			a.Invalidate()
			break
		}
	}
}

func (a *App) agentProfileFields(agentID string) {
	for i := range a.settings.Agents {
		if a.settings.Agents[i].ID != agentID {
			continue
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(PanelGutter)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Gap(Space1)).Children(func() {
				settingLabel("Agent 名称")
				settingTextInput(&a.settings.Agents[i].Name, "Agent 名称", "Agent 名称", false, func() {
					a.scheduleSettingsSave()
				})
			})
			ui.Column().Style(style.Grow(1), style.Gap(Space1)).Children(func() {
				settingLabel("角色定位")
				settingTextInput(&a.settings.Agents[i].Role, "角色定位", "角色定位", false, func() {
					a.scheduleSettingsSave()
				})
			})
		})
		kit.TextArea(&a.settings.Agents[i].SystemPrompt).Style(style.Height(84)).Placeholder(
			"输入 Agent 系统规范…",
		).OnChange(func() {
			a.scheduleSettingsSave()
		})
		break
	}
}

func (a *App) skillProfilesEditor(activeAgentID string) {
	c := ui.Current()
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
		ui.Textf("SkillProfile（%d 个）", len(a.settings.SkillProfiles)).Style(
			style.FontSize(TypeSmallSize),
			style.FontWeight(600),
			style.Grow(1),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
		)
		textAction("新增 Skill").OnClick(func() {
			a.addSkillProfile(activeAgentID)
		})
	})
	for i := range a.settings.SkillProfiles {
		a.skillProfileRow(i, activeAgentID)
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
	a.Invalidate()
}

func (a *App) deleteSkillProfile(index int) {
	a.settings.SkillProfiles = append(a.settings.SkillProfiles[:index], a.settings.SkillProfiles[index+1:]...)
	a.scheduleSettingsSave()
	a.Invalidate()
}

func (a *App) skillProfileRow(index int, activeAgentID string) {
	sk := &a.settings.SkillProfiles[index]
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space2), style.Padding(Space2, 0)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
			kit.TextInput(&sk.Name).Placeholder("Skill 名称").Style(style.Grow(1)).OnChange(func() {
				a.scheduleSettingsSave()
			})
			bound := slices.Contains(sk.BoundAgentIDs, activeAgentID)
			bindLabel := "绑定当前"
			if bound {
				bindLabel = "已绑定当前"
			}
			textAction(bindLabel).OnClick(func() {
				a.toggleSkillBinding(sk, activeAgentID)
			})
			compactSwitch(&sk.Enabled, "启用 "+sk.Name, func() {
				a.scheduleSettingsSave()
			})
			textAction("删除").OnClick(func() {
				a.deleteSkillProfile(index)
			})
		})
		kit.TextArea(&sk.Prompt).Style(style.Height(64)).Placeholder(
			"Skill 提示词（对绑定的 Agent 与写作请求生效）…",
		).OnChange(func() {
			a.scheduleSettingsSave()
		})
	})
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
	a.Invalidate()
}
