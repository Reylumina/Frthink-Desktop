package app

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/skillsview"
	"frthink/internal/core/models"
)

type skillsState struct {
	skillsSelectedSig ui.Signal[string]
}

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
	selected := a.skillsSelectedSignal().Peek()
	valid := selected == skillsview.PresetID || selected == skillsview.FlavorID || a.skillByID(selected) != nil
	if valid {
		return
	}
	next := skillsview.PresetID
	if len(a.settings.Skills) > 0 {
		next = a.settings.Skills[0].ID
	}
	a.setSkillsSelected(next)
}

func (a *App) skillsSelectedSignal() *ui.Signal[string] { return &a.skillsSelectedSig }

func (a *App) setSkillsSelected(id string) {
	if a.skillsSelectedSig.Peek() != id {
		writeSignal(a, &a.skillsSelectedSig, id)
	}
}

func (a *App) newSkill() {
	skill := models.Skill{ID: models.NewID(), Enabled: true}
	a.settings.Skills = append(a.settings.Skills, skill)
	a.setSkillsSelected(skill.ID)
	a.Invalidate()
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
	if a.skillsSelectedSignal().Peek() == id {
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
