package app

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/skillsview"
	"frthink/internal/core/models"
)

func (a *App) skillsWorkspace() {
	skillsview.Render(skillsview.Props{
		Skills:          a.settings.Skills,
		GlobalPreset:    &a.settings.GlobalPreset,
		AIFlavorRules:   &a.settings.AIFlavorRules,
		Selected:        a.skillsSelectedSignal(),
		Narrow:          isNarrow() || a.pageWidth() < 900,
		OnSelect:        a.setSkillsSelected,
		OnCreate:        a.newSkill,
		OnDelete:        a.deleteSkill,
		OnConfirmDelete: a.confirmDelete,
		OnToggle: func(id string, enabled bool) {
			if saved := a.skillByID(id); saved != nil {
				saved.Enabled = enabled
			}
			a.saveUniverseSettings()
			a.Invalidate()
		},
		OnSave:  a.saveUniverseSettings,
		OnToast: a.Toast,
	})
}

func (a *App) ensureSkillSelection() {
	if a.skillsSelected == "" ||
		(a.skillsSelected != skillsview.PresetID && a.skillsSelected != skillsview.FlavorID && a.selectedSkill() == nil) {
		if len(a.settings.Skills) > 0 {
			a.setSkillsSelected(a.settings.Skills[0].ID)
		} else {
			a.setSkillsSelected(skillsview.PresetID)
		}
	}
}

func (a *App) skillsSelectedSignal() *ui.Signal[string] {
	if a.skillsSelectedSig == nil {
		a.skillsSelectedSig = ui.NewSignal(a.skillsSelected)
	}
	return a.skillsSelectedSig
}

func (a *App) setSkillsSelected(id string) {
	a.skillsSelected = id
	if a.skillsSelectedSig == nil {
		a.skillsSelectedSig = ui.NewSignal(id)
	} else if a.skillsSelectedSig.Peek() != id {
		a.skillsSelectedSig.Set(id)
	}
}

func (a *App) newSkill() {
	skill := models.Skill{ID: models.NewID(), Enabled: true}
	a.settings.Skills = append(a.settings.Skills, skill)
	a.setSkillsSelected(skill.ID)
	a.Invalidate()
}

func (a *App) selectedSkill() *models.Skill {
	return a.skillByID(a.skillsSelected)
}

func (a *App) skillByID(id string) *models.Skill {
	for i := range a.settings.Skills {
		if a.settings.Skills[i].ID == id {
			return &a.settings.Skills[i]
		}
	}
	return nil
}

func (a *App) deleteSkill(id string) {
	if i := slices.IndexFunc(a.settings.Skills, func(skill models.Skill) bool { return skill.ID == id }); i >= 0 {
		a.settings.Skills = slices.Delete(a.settings.Skills, i, i+1)
	}
	if a.skillsSelected == id {
		next := skillsview.PresetID
		if len(a.settings.Skills) > 0 {
			next = a.settings.Skills[0].ID
		}
		a.setSkillsSelected(next)
	}
	if a.saveUniverseSettings() {
		a.Toast("已删除技能")
	}
	a.Invalidate()
}
