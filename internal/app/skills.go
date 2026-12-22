package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

const (
	skillsPresetID = "__global_preset"
	skillsFlavorID = "__ai_flavor"
)

func (a *App) skillsWorkspace() {
	a.ensureSkillSelection()
	narrow := isNarrow() || a.pageWidth() < 900
	if narrow {
		ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(Space4)).Children(func() {
				cardMaterial().Style(style.Padding(Space4)).Children(func() {
					a.skillsList()
				})
				cardMaterial().Style(style.Padding(Space4)).Children(func() {
					a.skillEditor()
				})
			})
		})
		return
	}
	ui.ScrollView().Scrollbars(false).KeepScrollbars(false).Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
		// The index and the editor share one height, so the page reads as one workspace
		// rather than two cards that stop at different places.
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(Space4)).Children(func() {
			index := cardMaterial().Style(style.Width(286), style.Padding(Space5), style.Overflow(style.Clip))
			index.Children(func() {
				a.skillsList()
			})
			editor := cardMaterial().Style(style.Grow(1), style.Padding(Space5), style.Gap(Space4), style.Overflow(style.Clip))
			editor.Children(func() {
				a.skillEditor()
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

func (a *App) skillsList() {
	c := ui.Current()
	sectionLabel("技能")
	if len(a.settings.Skills) == 0 {
		ui.Text("还没有技能").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			style.Padding(2, 0),
		)
	} else {
		ui.Column().Style(style.Gap(1)).Children(func() {
			for i := range a.settings.Skills {
				skill := a.settings.Skills[i]
				a.skillRow(skill)
			}
		})
	}
	sectionLabel("预设与规则")
	ui.Column().Style(style.Gap(1)).Children(func() {
		a.fixedSkillRow(skillsPresetID, "全局预设", a.settings.GlobalPreset)
		a.fixedSkillRow(skillsFlavorID, "去 AI 味规则", a.settings.AIFlavorRules)
	})
}

func (a *App) skillRow(skill models.Skill) {
	name := skill.Name
	if strings.TrimSpace(name) == "" {
		name = "未命名技能"
	}
	detail := preview(skill.Content, 60)
	if detail == "" {
		detail = "未填写"
	}
	row := libraryRow(libraryEntry{
		Label:    skill.Name,
		Title:    name,
		Detail:   detail,
		Selected: skill.ID == a.skillsSelected,
		Trailing: func() {
			enabled := skill.Enabled
			compactSwitch(&enabled, "启用「"+skill.Name+"」", func() {
				for i := range a.settings.Skills {
					if a.settings.Skills[i].ID == skill.ID {
						a.settings.Skills[i].Enabled = enabled
						break
					}
				}
				a.saveUniverseSettings()
				a.Invalidate()
			})
		},
	})
	row.OnClick(func() {
		a.skillsSelected = skill.ID
		a.Invalidate()
	})
}

func (a *App) fixedSkillRow(id, title, body string) {
	detail := preview(body, 60)
	if detail == "" {
		detail = "未填写"
	}
	row := libraryRow(libraryEntry{
		Label:    title,
		Title:    title,
		Detail:   detail,
		Selected: a.skillsSelected == id,
	})
	row.OnClick(func() {
		a.skillsSelected = id
		a.Invalidate()
	})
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

func (a *App) skillEditor() {
	c := ui.Current()
	switch a.skillsSelected {
	case skillsPresetID:
		a.skillTextEditor("全局预设", &a.settings.GlobalPreset, "预设内容")
		return
	case skillsFlavorID:
		a.skillTextEditor("去 AI 味规则", &a.settings.AIFlavorRules, "写作规则")
		return
	}
	skill := a.selectedSkill()
	if skill == nil {
		ui.Column().Style(style.Padding(Space10), style.Gap(Space3)).Children(func() {
			ui.Text("还没有技能").Style(style.FontSize(TypeHeadingSize), style.FontWeight(600))
			textAction("新建技能").OnClick(func() {
				a.newSkill()
			})
		})
		return
	}
	ui.Column().Style(style.Gap(Space3)).Children(func() {
		ui.Text("技能名").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
		kit.TextInput(&skill.Name).Label("技能名")
		ui.Text("技能内容").Style(
			style.FontSize(TypeCaptionSize),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
		kit.TextArea(&skill.Content).Label("技能内容").Placeholder("技能内容").Style(style.Height(280))
		checkBox(&skill.Enabled, "启用技能")
		ui.Row().Style(style.Gap(Space2), style.Align(style.Center)).Children(func() {
			// The page footer owns the one solid action; this saves the same document, so
			// it is a secondary control rather than a second primary button.
			secondaryButton("保存").OnClick(func() {
				if a.saveUniverseSettings() {
					a.Toast("已保存")
				}
			})
			dangerAction("删除技能").OnClick(func() {
				a.confirmDelete(skillDeletePrompt(skill.Name), func() {
					a.deleteSkill(skill.ID)
				})
			})
		})
	})
}

func (a *App) skillTextEditor(title string, text *string, placeholder string) {
	ui.Column().Style(style.Gap(Space3)).Children(func() {
		ui.Text(title).Style(style.FontSize(TypeHeadingSize), style.FontWeight(600))
		kit.TextArea(text).Label(title).Placeholder(placeholder).Style(style.Height(300))
		secondaryButton("保存").OnClick(func() {
			if a.saveUniverseSettings() {
				a.Toast("已保存")
			}
		})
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
