package app

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

func (a *App) agentsRevSignal() *ui.Signal[uint64] { return &a.agentsRev }

func (a *App) agentModeSettings() {
	settingSwitch(&a.agentMode, "启用写作 Agent 模式", func() {
		a.Toast(map[bool]string{true: "已启用写作 Agent 模式", false: "已切换为标准对话模式"}[a.agentMode])
	})
	divider()
	settingSwitch(&a.settings.RequireAgentApproval, "正文修改需人工确认", func() {
		a.scheduleSettingsSave()
	})
	divider()
	settingSwitch(&a.settings.RequireWorldApproval, "世界观/人物变更需人工确认", func() {
		a.scheduleSettingsSave()
	})
}

func (a *App) agentProfileSelector(agentSig *ui.Signal[string]) {
	ui.Dynamic(func() {
		a.agentsRevSignal().Get()
		sel := ui.NewSelector(agentSig)
		ui.Row().Style(
			style.Width(style.Fill),
			style.Align(style.Center),
			style.Gap(Space4),
			style.Wrap(true),
		).Children(func() {
			ui.For(a.settings.Agents, func(ag models.AgentProfile) string { return ag.ID }, func(agent models.AgentProfile) {
				tab := underlineTabReactive(agent.Name, func() bool {
					return sel.Is(agent.ID)
				}, TypeUISize, ControlHeightSmall, Space1)
				tab.OnClick(func() {
					a.setActiveAgent(agent.ID)
				})
			})
			ui.Spacer().Style(style.Grow(1))
			textAction("新增 Agent").OnClick(func() {
				a.addAgentProfile()
			})
			if len(a.settings.Agents) > 1 {
				textAction("删除").OnClick(func() {
					a.deleteAgentProfile(a.activeAgent())
				})
			}
		})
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
	a.setActiveAgent(newAg.ID)
	a.scheduleSettingsSave()
	a.bumpAgents()
}

func (a *App) deleteAgentProfile(agentID string) {
	if idx := slices.IndexFunc(a.settings.Agents, func(ag models.AgentProfile) bool { return ag.ID == agentID }); idx >= 0 {
		a.settings.Agents = slices.Delete(a.settings.Agents, idx, idx+1)
		if len(a.settings.Agents) > 0 {
			a.setActiveAgent(a.settings.Agents[0].ID)
		}
		a.scheduleSettingsSave()
		a.bumpAgents()
	}
}

func (a *App) agentProfileFields(agentID string) {
	i := slices.IndexFunc(a.settings.Agents, func(agent models.AgentProfile) bool {
		return agent.ID == agentID
	})
	if i < 0 {
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(PanelGutter)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Gap(Space1)).Children(func() {
			settingLabel("Agent 名称")
			settingTextInput(&a.settings.Agents[i].Name, "Agent 名称", "Agent 名称", false, func() {
				a.scheduleSettingsSave()
				a.bumpAgents()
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
}

func (a *App) skillProfilesEditor(activeAgentID string) {
	ui.Dynamic(func() {
		a.agentsRevSignal().Get()
		c := ui.Current()
		count := a.skillProfiles.Select(func(list *[]models.SkillProfile) int { return len(*list) })
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
			ui.Textf("SkillProfile（%d 个）", count).Style(
				style.FontSize(TypeSmallSize),
				style.FontWeight(600),
				style.Grow(1),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
			)
			textAction("新增 Skill").OnClick(func() {
				a.addSkill(activeAgentID)
			})
		})
		ui.ForStore(a.skillProfiles, func(sk models.SkillProfile) string { return sk.ID }, func(sk *ui.Store[models.SkillProfile]) {
			a.skillProfileRow(sk, activeAgentID)
		})
	})
}

func (a *App) skillProfileRow(sk *ui.Store[models.SkillProfile], activeAgentID string) {
	name := sk.Field(func(s *models.SkillProfile) *string { return &s.Name })
	prompt := sk.Field(func(s *models.SkillProfile) *string { return &s.Prompt })
	enabled := sk.Field(func(s *models.SkillProfile) *bool { return &s.Enabled })
	id := sk.Select(func(s *models.SkillProfile) string { return s.ID })
	bound := sk.Select(func(s *models.SkillProfile) bool {
		return slices.Contains(s.BoundAgentIDs, activeAgentID)
	})
	ui.Column().Style(style.Width(style.Fill), style.Gap(Space2), style.Padding(Space2, 0)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
			kit.TextInput(name).Placeholder("Skill 名称").Style(style.Grow(1)).OnChange(func() {
				a.scheduleSettingsSave()
			})
			ui.Show(bound, func() {
				textAction("已绑定当前").OnClick(func() {
					a.toggleBinding(sk, activeAgentID)
				})
			}, func() {
				textAction("绑定当前").OnClick(func() {
					a.toggleBinding(sk, activeAgentID)
				})
			})
			kit.Switch(enabled, "启用技能").OnChange(func() {
				a.scheduleSettingsSave()
			})
			textAction("删除").OnClick(func() {
				a.removeSkill(id.Peek())
			})
		})
		kit.TextArea(prompt).Style(style.Height(64)).Placeholder(
			"Skill 提示词（对绑定的 Agent 与写作请求生效）…",
		).OnChange(func() {
			a.scheduleSettingsSave()
		})
	})
}
