package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

const (
	skillsPresetID = "__global_preset"
	skillsFlavorID = "__ai_flavor"
)

func (a *App) skillsWorkspace(c *ui.Context) {
	a.ensureSkillSelection()
	narrow := isNarrow(c) || a.pageWidth(c) < 900
	if narrow {
		scrollFade(ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).MinHeight(0)).Children(func() {
			ui.Column(c).FillWidth().Gap(Space4).Children(func() {
				cardMaterial(c).Padding(Space4).Children(func() {
					a.skillsList(c)
				})
				cardMaterial(c).Padding(Space4).Children(func() {
					a.skillEditor(c)
				})
			})
		})
		return
	}
	scrollFade(ui.Scroll(c).Scrollbars(false).KeepScrollbars(false).Grow(1).FillWidth()).Children(func() {
		// The index and the editor share one height, so the page reads as one workspace
		// rather than two cards that stop at different places.
		ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(Space4).Children(func() {
			index := cardMaterial(c).Width(286).Padding(Space5).Clip()
			index.Children(func() {
				a.skillsList(c)
			})
			editor := cardMaterial(c).Grow(1).Padding(Space5).Gap(Space4).Clip()
			editor.Children(func() {
				a.skillEditor(c)
			})
		})
	})
}

func (a *App) ensureSkillSelection() {
	if a.skillsSelected == "" ||
		(a.skillsSelected != skillsPresetID && a.skillsSelected != skillsFlavorID && a.selectedSkill() == nil) {
		if len(a.settings.Skills) > 0 {
			a.skillsSelected = a.settings.Skills[0].ID
		} else {
			a.skillsSelected = skillsPresetID
		}
	}
}

func (a *App) skillsList(c *ui.Context) {
	theme := c.Theme()
	sectionLabel(c, "技能")
	if len(a.settings.Skills) == 0 {
		ui.Text(c, "还没有技能").FontSize(TypeCaptionSize).TextColor(theme.TextMuted).Padding(2, 0)
	} else {
		ui.Column(c).Gap(1).Children(func() {
			for i := range a.settings.Skills {
				skill := a.settings.Skills[i]
				a.skillRow(c, skill)
			}
		})
	}
	sectionLabel(c, "预设与规则")
	ui.Column(c).Gap(1).Children(func() {
		a.fixedSkillRow(c, skillsPresetID, "全局预设", a.settings.GlobalPreset)
		a.fixedSkillRow(c, skillsFlavorID, "去 AI 味规则", a.settings.AIFlavorRules)
	})
}

func (a *App) skillRow(c *ui.Context, skill models.Skill) {
	name := skill.Name
	if strings.TrimSpace(name) == "" {
		name = "未命名技能"
	}
	detail := preview(skill.Content, 60)
	if detail == "" {
		detail = "未填写"
	}
	row := libraryRow(c, libraryEntry{
		Label:    skill.Name,
		Title:    name,
		Detail:   detail,
		Selected: skill.ID == a.skillsSelected,
		Trailing: func() {
			enabled := skill.Enabled
			if compactSwitch(c, &enabled, "启用「"+skill.Name+"」").Clicked() {
				for i := range a.settings.Skills {
					if a.settings.Skills[i].ID == skill.ID {
						a.settings.Skills[i].Enabled = enabled
						break
					}
				}
				a.saveUniverseSettings()
			}
		},
	})
	if row.Clicked() {
		a.skillsSelected = skill.ID
	}
}

func (a *App) fixedSkillRow(c *ui.Context, id, title, body string) {
	detail := preview(body, 60)
	if detail == "" {
		detail = "未填写"
	}
	row := libraryRow(c, libraryEntry{
		Label:    title,
		Title:    title,
		Detail:   detail,
		Selected: a.skillsSelected == id,
	})
	if row.Clicked() {
		a.skillsSelected = id
	}
}

func (a *App) newSkill() {
	skill := models.Skill{ID: models.NewID(), Enabled: true}
	a.settings.Skills = append(a.settings.Skills, skill)
	a.skillsSelected = skill.ID
}

func (a *App) selectedSkill() *models.Skill {
	for i := range a.settings.Skills {
		if a.settings.Skills[i].ID == a.skillsSelected {
			return &a.settings.Skills[i]
		}
	}
	return nil
}

func (a *App) skillEditor(c *ui.Context) {
	theme := c.Theme()
	switch a.skillsSelected {
	case skillsPresetID:
		a.skillTextEditor(c, "全局预设", &a.settings.GlobalPreset, "预设内容")
		return
	case skillsFlavorID:
		a.skillTextEditor(c, "去 AI 味规则", &a.settings.AIFlavorRules, "写作规则")
		return
	}
	skill := a.selectedSkill()
	if skill == nil {
		ui.Column(c).Padding(Space10).Gap(Space3).Children(func() {
			ui.Text(c, "还没有技能").FontSize(TypeHeadingSize).FontWeight(600)
			if textAction(c, "新建技能").Clicked() {
				a.newSkill()
			}
		})
		return
	}
	ui.Column(c).Gap(Space3).Children(func() {
		ui.Text(c, "技能名").FontSize(TypeCaptionSize).TextColor(theme.TextMuted)
		kit.TextInput(c, &skill.Name).Label("技能名")
		ui.Text(c, "技能内容").FontSize(TypeCaptionSize).TextColor(theme.TextMuted)
		kit.TextArea(c, &skill.Content).Label("技能内容").Placeholder("技能内容").Height(280)
		checkBox(c, &skill.Enabled, "启用技能")
		ui.Row(c).Gap(Space2).AlignItems(ui.Center).Children(func() {
			// The page footer owns the one solid action; this saves the same document, so
			// it is a secondary control rather than a second primary button.
			if secondaryButton(c, "保存").Clicked() {
				if a.saveUniverseSettings() {
					a.Toast("已保存")
				}
			}
			if dangerAction(c, "删除技能").Clicked() {
				a.confirmDelete(skillDeletePrompt(skill.Name), func() {
					a.deleteSkill(skill.ID)
				})
			}
		})
	})
}

func (a *App) skillTextEditor(c *ui.Context, title string, text *string, placeholder string) {
	ui.Column(c).Gap(Space3).Children(func() {
		ui.Text(c, title).FontSize(TypeHeadingSize).FontWeight(600)
		kit.TextArea(c, text).Label(title).Placeholder(placeholder).Height(300)
		if secondaryButton(c, "保存").Clicked() {
			if a.saveUniverseSettings() {
				a.Toast("已保存")
			}
		}
	})
}

func (a *App) deleteSkill(id string) {
	for i := range a.settings.Skills {
		if a.settings.Skills[i].ID == id {
			a.settings.Skills = append(a.settings.Skills[:i], a.settings.Skills[i+1:]...)
			break
		}
	}
	if a.skillsSelected == id {
		a.skillsSelected = skillsPresetID
		if len(a.settings.Skills) > 0 {
			a.skillsSelected = a.settings.Skills[0].ID
		}
	}
	if a.saveUniverseSettings() {
		a.Toast("已删除技能")
	}
}

func skillDeletePrompt(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "删除这个技能？"
	}
	return "删除「" + name + "」？"
}
