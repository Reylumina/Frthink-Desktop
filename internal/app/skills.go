package app

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/skillsview"
	"frthink/internal/core/models"
)

type skillsController struct {
	app          *App
	defaultMemo  *ui.Memo[string]
	selectedMemo *ui.Memo[string]
	rev          ui.Signal[uint64]
}

func newSkillsController(a *App) *skillsController {
	c := &skillsController{app: a}
	c.defaultMemo = ui.NewMemo(func() string {
		_ = c.rev.Get()
		if len(c.app.settings.Skills) > 0 {
			return c.app.settings.Skills[0].ID
		}
		return skillsview.PresetID
	})
	c.selectedMemo = ui.NewMemo(func() string {
		return c.defaultMemo.Get()
	})
	return c
}

func (c *skillsController) bumpRev() {
	if c == nil || c.app == nil || c.app.closed.Load() {
		return
	}
	postSignal(c.app, func() {
		c.rev.Set(c.rev.Peek() + 1)
	})
}

func (c *skillsController) workspace() {
	c.app.ensureGlobalPresetItems()
	c.app.ensureAIFlavorRuleItems()
	ui.Dynamic(func() {
		c.rev.Get()
		settings := &c.app.settings
		skillsview.Render(skillsview.Props{
			Skills:          settings.Skills,
			GlobalPresets:   c.app.globalPresets,
			AIFlavorRules:   c.app.aiFlavorRules,
			Selected:        c.selectedSignal(),
			Narrow:          isNarrow() || c.app.pageWidth() < 900,
			OnSelect:        c.setSelected,
			OnCreate:        c.newSkill,
			OnDelete:        c.deleteSkill,
			OnConfirmDelete: c.app.confirm.confirmDelete,
			OnAddPreset: func() {
				c.app.addGlobalPreset()
				c.app.scheduleSettingsSave()
			},
			OnDeletePreset: func(id string) {
				c.app.removeGlobalPreset(id)
				c.app.scheduleSettingsSave()
			},
			OnAddFlavorRule: func() {
				c.app.addAIFlavorRule()
				c.app.scheduleSettingsSave()
			},
			OnDeleteFlavorRule: func(id string) {
				c.app.removeAIFlavorRule(id)
				c.app.scheduleSettingsSave()
			},
			OnToggle: func(id string, enabled bool) {
				if saved := c.skillByID(id); saved != nil {
					saved.Enabled = enabled
				}
				c.app.universe.saveSettings()
				c.bumpRev()
			},
			OnSave:  c.app.universe.saveSettings,
			OnToast: c.app.Toast,
		})
	})
}

func (c *skillsController) selectedSignal() *ui.Memo[string] { return c.selectedMemo }

func (c *skillsController) setSelected(id string) {
	if c.selectedMemo.Peek() != id {
		postSignal(c.app, func() {
			c.selectedMemo.Set(id)
		})
	}
}

func (c *skillsController) newSkill() {
	settings := &c.app.settings
	skill := models.Skill{ID: models.NewID(), Enabled: true}
	settings.Skills = append(settings.Skills, skill)
	c.setSelected(skill.ID)
	c.bumpRev()
}

func (c *skillsController) skillByID(id string) *models.Skill {
	settings := &c.app.settings
	for i := range settings.Skills {
		if settings.Skills[i].ID == id {
			return &settings.Skills[i]
		}
	}
	return nil
}

func (c *skillsController) deleteSkill(id string) {
	settings := &c.app.settings
	if i := slices.IndexFunc(settings.Skills, func(skill models.Skill) bool { return skill.ID == id }); i >= 0 {
		settings.Skills = slices.Delete(settings.Skills, i, i+1)
	}
	if c.selectedSignal().Peek() == id {
		next := skillsview.PresetID
		if len(settings.Skills) > 0 {
			next = settings.Skills[0].ID
		}
		c.setSelected(next)
	}
	if c.app.universe.saveSettings() {
		c.app.Toast("已删除技能")
	}
	c.bumpRev()
}
