package app

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/settingsview"
	"frthink/internal/core/models"
	"frthink/internal/kit"
)

func (c *settingsController) agentsRevSignal() *ui.Signal[uint64] {
	return &c.agentsRev
}

func (c *settingsController) agentModeSettings() {
	a := c.app
	settingsview.Switch(&c.agentMode, "启用写作 Agent 模式", func() {
		a.Toast(map[bool]string{true: "已启用写作 Agent 模式", false: "已切换为标准对话模式"}[c.agentMode])
	})
	kit.HairlineRule()
	settingsview.Switch(&a.settings.RequireAgentApproval, "正文修改需人工确认", func() {
		a.scheduleSettingsSave()
	})
	kit.HairlineRule()
	settingsview.Switch(&a.settings.RequireWorldApproval, "世界观/人物变更需人工确认", func() {
		a.scheduleSettingsSave()
	})
}

func (c *settingsController) agentProfileSelector(agentSig *ui.Signal[string]) {
	a := c.app
	sel := ui.NewSelector(agentSig)
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(Space4),
		style.Wrap(true),
	).Children(func() {
		ui.ForStore(a.agents, func(ag models.AgentProfile) string { return ag.ID }, func(ag *ui.Store[models.AgentProfile]) {
			id := ag.Select(func(p *models.AgentProfile) string { return p.ID })
			name := ag.Select(func(p *models.AgentProfile) string { return p.Name })
			ui.Dynamic(func() {
				tab := underlineTabReactive(name.Get(), func() bool {
					return sel.Is(id.Peek())
				}, TypeUISize, ControlHeightSmall, Space1)
				tab.OnClick(func() {
					c.setActiveAgent(id.Peek())
				})
			})
		})
		ui.Spacer().Style(style.Grow(1))
		kit.TextAction("新增 Agent").OnClick(func() {
			c.addAgentProfile()
		})
		ui.Show(func() bool {
			return a.agents.Select(func(list *[]models.AgentProfile) int { return len(*list) }).Get() > 1
		}, func() {
			kit.TextAction("删除").OnClick(func() {
				c.deleteAgentProfile(c.activeAgent())
			})
		})
	})
}

func (c *settingsController) addAgentProfile() {
	a := c.app
	var newAg models.AgentProfile
	a.agents.Update(func(list *[]models.AgentProfile) {
		newAg = models.AgentProfile{
			ID:           models.NewID(),
			Name:         fmt.Sprintf("Agent %d", len(*list)+1),
			Role:         "自定义写作角色",
			SystemPrompt: "你是一个专注于长篇小说创作的写作 Agent。",
			ModelRole:    "writing",
			Enabled:      true,
		}
		*list = append(*list, newAg)
	})
	c.setActiveAgent(newAg.ID)
	a.scheduleSettingsSave()
}

func (c *settingsController) deleteAgentProfile(agentID string) {
	a := c.app
	removed := false
	nextID := ""
	a.agents.Update(func(list *[]models.AgentProfile) {
		if idx := slices.IndexFunc(*list, func(ag models.AgentProfile) bool { return ag.ID == agentID }); idx >= 0 {
			*list = slices.Delete(*list, idx, idx+1)
			removed = true
			if len(*list) > 0 {
				nextID = (*list)[0].ID
			}
		}
	})
	if removed {
		if nextID != "" {
			c.setActiveAgent(nextID)
		}
		a.scheduleSettingsSave()
	}
}

func (c *settingsController) agentProfileFields(agentID string) {
	a := c.app
	i := slices.IndexFunc(a.agents.Peek(), func(agent models.AgentProfile) bool {
		return agent.ID == agentID
	})
	if i < 0 {
		return
	}
	ag := a.agents.Field(func(list *[]models.AgentProfile) *models.AgentProfile {
		return &(*list)[i]
	})
	name := ag.Field(func(p *models.AgentProfile) *string { return &p.Name })
	role := ag.Field(func(p *models.AgentProfile) *string { return &p.Role })
	sysPrompt := ag.Field(func(p *models.AgentProfile) *string { return &p.SystemPrompt })
	ui.Row().Style(style.Width(style.Fill), style.Gap(PanelGutter)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Gap(Space1)).Children(func() {
			settingsview.Label("Agent 名称")
			kit.TextInput(name).Label("Agent 名称").Placeholder("Agent 名称").OnChange(func() {
				a.scheduleSettingsSave()
			})
		})
		ui.Column().Style(style.Grow(1), style.Gap(Space1)).Children(func() {
			settingsview.Label("角色定位")
			kit.TextInput(role).Label("角色定位").Placeholder("角色定位").OnChange(func() {
				a.scheduleSettingsSave()
			})
		})
	})
	kit.TextArea(sysPrompt).Style(style.Height(84)).Placeholder(
		"输入 Agent 系统规范…",
	).OnChange(func() {
		a.scheduleSettingsSave()
	})
}

func (c *settingsController) skillProfilesEditor(activeAgentID string) {
	a := c.app
	ui.Dynamic(func() {
		c.agentsRevSignal().Get()
		ctx := ui.Current()
		count := a.skillProfiles.Select(func(list *[]models.SkillProfile) int { return len(*list) })
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
			ui.Textf("SkillProfile（%d 个）", count).Style(
				style.FontSize(TypeSmallSize),
				style.FontWeight(600),
				style.Grow(1),
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.Ink })),
			)
			kit.TextAction("新增 Skill").OnClick(func() {
				c.addSkill(activeAgentID)
			})
		})
		ui.ForStore(a.skillProfiles, func(sk models.SkillProfile) string { return sk.ID }, func(sk *ui.Store[models.SkillProfile]) {
			c.skillProfileRow(sk, activeAgentID)
		})
	})
}

func (c *settingsController) skillProfileRow(sk *ui.Store[models.SkillProfile], activeAgentID string) {
	a := c.app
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
				kit.TextAction("已绑定当前").OnClick(func() {
					c.toggleBinding(sk, activeAgentID)
				})
			}, func() {
				kit.TextAction("绑定当前").OnClick(func() {
					c.toggleBinding(sk, activeAgentID)
				})
			})
			kit.Switch(enabled, "启用技能").OnChange(func() {
				a.scheduleSettingsSave()
			})
			kit.TextAction("删除").OnClick(func() {
				c.removeSkill(id.Peek())
			})
		})
		kit.TextArea(prompt).Style(style.Height(64)).Placeholder(
			"Skill 提示词（对绑定的 Agent 与写作请求生效）…",
		).OnChange(func() {
			a.scheduleSettingsSave()
		})
	})
}
