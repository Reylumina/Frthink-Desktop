package app

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// settingsService owns the settings document and its live reactive lists. It
// has no App reference: persistence and UI side effects live outside it.
type settingsService struct {
	settings      models.AppSettings
	providers     *ui.Store[[]models.ProviderSetting]
	agents        *ui.Store[[]models.AgentProfile]
	skillProfiles *ui.Store[[]models.SkillProfile]
	chatShortcuts *ui.Store[[]models.ChatShortcut]
}

func newSettings(settings models.AppSettings) *settingsService {
	settings.Normalize()
	s := &settingsService{}
	s.settings = models.CloneAppSettings(settings)
	s.providers = ui.NewStore(slices.Clone(s.settings.Providers))
	s.agents = ui.NewStore(slices.Clone(s.settings.Agents))
	s.skillProfiles = ui.NewStore(cloneSkills(s.settings.SkillProfiles))
	s.chatShortcuts = ui.NewStore(slices.Clone(s.settings.ChatShortcuts))
	return s
}

func (s *settingsService) snapshot() models.AppSettings {
	settings := models.CloneAppSettings(s.settings)
	if s.providers != nil {
		settings.Providers = slices.Clone(s.providers.Peek())
	}
	settings.Agents = slices.Clone(s.agents.Peek())
	settings.SkillProfiles = cloneSkills(s.skillProfiles.Peek())
	settings.ChatShortcuts = slices.Clone(s.chatShortcuts.Peek())
	return settings
}

func (s *settingsService) syncProvidersFromSettings() {
	if s.providers != nil {
		s.providers.Set(slices.Clone(s.settings.Providers))
	}
}

func (s *settingsService) mutateProviders(fn func(list *[]models.ProviderSetting)) {
	if fn == nil {
		return
	}
	fn(&s.settings.Providers)
	s.syncProvidersFromSettings()
}

func (s *settingsService) replace(next models.AppSettings) {
	next.Normalize()
	s.settings = models.CloneAppSettings(next)
	s.providers.Set(slices.Clone(next.Providers))
	s.agents.Set(slices.Clone(next.Agents))
	s.skillProfiles.Set(cloneSkills(next.SkillProfiles))
	s.chatShortcuts.Set(slices.Clone(next.ChatShortcuts))
}

func cloneSkills(src []models.SkillProfile) []models.SkillProfile {
	out := slices.Clone(src)
	for i := range out {
		out[i].BoundAgentIDs = slices.Clone(out[i].BoundAgentIDs)
	}
	return out
}

func (s *settingsService) addSkill(agentID string) {
	s.skillProfiles.Update(func(list *[]models.SkillProfile) {
		*list = append(*list, models.SkillProfile{
			ID:            models.NewID(),
			Name:          "新 Skill",
			Prompt:        "",
			Enabled:       true,
			BoundAgentIDs: []string{agentID},
		})
	})
}

func (s *settingsService) removeSkill(id string) {
	s.skillProfiles.Update(func(list *[]models.SkillProfile) {
		*list = slices.DeleteFunc(*list, func(sk models.SkillProfile) bool {
			return sk.ID == id
		})
	})
}

func (s *settingsService) toggleBinding(sk *ui.Store[models.SkillProfile], agentID string) {
	sk.Update(func(profile *models.SkillProfile) {
		if slices.Contains(profile.BoundAgentIDs, agentID) {
			profile.BoundAgentIDs = slices.DeleteFunc(profile.BoundAgentIDs, func(id string) bool {
				return id == agentID
			})
		} else {
			profile.BoundAgentIDs = append(profile.BoundAgentIDs, agentID)
		}
	})
}

func (s *settingsService) addShortcut(name, text string) {
	s.chatShortcuts.Update(func(list *[]models.ChatShortcut) {
		*list = append(*list, models.ChatShortcut{
			ID: models.NewID(), Name: name, Text: text, Enabled: true,
		})
	})
}

func (s *settingsService) removeShortcut(id string) {
	s.chatShortcuts.Update(func(list *[]models.ChatShortcut) {
		*list = slices.DeleteFunc(*list, func(sc models.ChatShortcut) bool {
			return sc.ID == id
		})
	})
}
