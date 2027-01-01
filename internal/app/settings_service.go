package app

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// settingsService owns the settings document and its live reactive lists. It
// has no App reference: persistence and UI side effects live outside it.
type settingsService struct {
	settings       models.AppSettings
	providers      *ui.Store[[]models.ProviderSetting]
	agents         *ui.Store[[]models.AgentProfile]
	skillProfiles  *ui.Store[[]models.SkillProfile]
	chatShortcuts  *ui.Store[[]models.ChatShortcut]
	globalPresets  *ui.Store[[]models.GlobalPresetItem]
	aiFlavorRules  *ui.Store[[]models.AIFlavorRule]
	agentMode      bool
	activeAgentSig ui.Signal[string]
}

func newSettings(settings models.AppSettings) *settingsService {
	settings.Normalize()
	s := &settingsService{}
	s.settings = settings.Clone()
	s.providers = ui.NewStore(models.CloneProviderSettings(s.settings.Providers))
	s.agents = ui.NewStore(slices.Clone(s.settings.Agents))
	s.skillProfiles = ui.NewStore(cloneSkills(s.settings.SkillProfiles))
	s.chatShortcuts = ui.NewStore(slices.Clone(s.settings.ChatShortcuts))
	s.globalPresets = ui.NewStore(slices.Clone(s.settings.GlobalPresetItems))
	s.aiFlavorRules = ui.NewStore(slices.Clone(s.settings.AIFlavorRuleItems))
	return s
}

func (s *settingsService) setReaderFont(choice models.ReaderFontChoice) {
	s.settings.ReaderFont = choice
}

func (s *settingsService) setReaderDisplayTypography(size, lineHeight, gap float64) {
	s.settings.ReaderDisplayFontSize = size
	s.settings.ReaderDisplayLineHeight = lineHeight
	s.settings.ReaderDisplayParagraphGap = gap
}

func (s *settingsService) currentSettings() models.AppSettings {
	return s.settings
}

func (s *settingsService) settingsDocument() *models.AppSettings {
	return &s.settings
}

// liveSnapshot returns the current settings without cloning the collection
// stores. Prompt assembly uses it while it already copies the fields it sends.
func (s *settingsService) liveSnapshot() models.AppSettings {
	settings := s.settings
	if s.providers != nil {
		settings.Providers = s.providers.Peek()
	}
	settings.Agents = s.agents.Peek()
	settings.SkillProfiles = s.skillProfiles.Peek()
	settings.ChatShortcuts = s.chatShortcuts.Peek()
	return settings
}

func (s *settingsService) snapshot() models.AppSettings {
	settings := s.settings.Clone()
	if s.providers != nil {
		settings.Providers = models.CloneProviderSettings(s.providers.Peek())
	}
	settings.Agents = slices.Clone(s.agents.Peek())
	settings.SkillProfiles = cloneSkills(s.skillProfiles.Peek())
	settings.ChatShortcuts = slices.Clone(s.chatShortcuts.Peek())
	if s.globalPresets != nil {
		settings.GlobalPresetItems = slices.Clone(s.globalPresets.Peek())
	}
	if s.aiFlavorRules != nil {
		settings.AIFlavorRuleItems = slices.Clone(s.aiFlavorRules.Peek())
	}
	return settings
}

func (s *settingsService) agentModeEnabled() bool {
	return s.agentMode
}

func (s *settingsService) activeAgentProfile() models.AgentProfile {
	agents := s.agents.Peek()
	if len(agents) == 0 {
		agents = models.DefaultAgentProfiles()
		s.agents.Set(agents)
	}
	if ag := s.agentProfileByID(s.activeAgent()); ag != nil {
		return *ag
	}
	return agents[0]
}

func (s *settingsService) agentProfileByID(id string) *models.AgentProfile {
	agents := s.agents.Peek()
	for i := range agents {
		if agents[i].ID == id {
			agent := agents[i]
			return &agent
		}
	}
	return nil
}

func (s *settingsService) activeAgent() string {
	return s.activeAgentSignal().Peek()
}

func (s *settingsService) activeAgentSignal() *ui.Signal[string] {
	id := s.activeAgentSig.Peek()
	if agents := s.agents.Peek(); s.agentProfileByID(id) == nil && len(agents) > 0 {
		if next := agents[0].ID; next != id {
			s.activeAgentSig.Set(next)
		}
	}
	return &s.activeAgentSig
}

func (s *settingsService) setActiveAgent(id string) {
	sig := s.activeAgentSignal()
	if sig.Peek() != id {
		sig.Set(id)
	}
}

func reconcileStore[T any, K comparable](st *ui.Store[[]T], next []T, key func(T) K) {
	if st == nil {
		return
	}
	st.Update(func(dst *[]T) {
		ui.Reconcile(dst, next, key)
	})
}

func (s *settingsService) syncProvidersFromSettings() {
	reconcileStore(s.providers, models.CloneProviderSettings(s.settings.Providers), func(p models.ProviderSetting) string { return p.ID })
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
	s.settings = next.Clone()
	reconcileStore(s.providers, models.CloneProviderSettings(next.Providers), func(p models.ProviderSetting) string { return p.ID })
	reconcileStore(s.agents, next.Agents, func(a models.AgentProfile) string { return a.ID })
	reconcileStore(s.skillProfiles, cloneSkills(next.SkillProfiles), func(sk models.SkillProfile) string { return sk.ID })
	reconcileStore(s.chatShortcuts, next.ChatShortcuts, func(sc models.ChatShortcut) string { return sc.ID })
	reconcileStore(s.globalPresets, next.GlobalPresetItems, func(it models.GlobalPresetItem) string { return it.ID })
	reconcileStore(s.aiFlavorRules, next.AIFlavorRuleItems, func(r models.AIFlavorRule) string { return r.ID })
}

func (s *settingsService) ensureGlobalPresetItems() {
	if s.globalPresets == nil || len(s.globalPresets.Peek()) > 0 {
		return
	}
	items := models.MigrateLegacyGlobalPreset(s.settings.GlobalPreset)
	s.globalPresets.Set(items)
	s.settings.GlobalPresetItems = slices.Clone(items)
}

func (s *settingsService) ensureAIFlavorRuleItems() {
	if s.aiFlavorRules == nil || len(s.aiFlavorRules.Peek()) > 0 {
		return
	}
	if items := models.MigrateLegacyAIFlavorRules(s.settings.AIFlavorRules); len(items) > 0 {
		s.aiFlavorRules.Set(items)
		s.settings.AIFlavorRuleItems = slices.Clone(items)
	}
}

func (s *settingsService) addGlobalPreset() {
	s.globalPresets.Update(func(list *[]models.GlobalPresetItem) {
		*list = append(*list, models.GlobalPresetItem{
			ID:      models.NewID(),
			Title:   "新预设条目",
			Content: "",
			Enabled: true,
		})
	})
}

func (s *settingsService) removeGlobalPreset(id string) {
	s.globalPresets.Update(func(list *[]models.GlobalPresetItem) {
		*list = slices.DeleteFunc(*list, func(item models.GlobalPresetItem) bool {
			return item.ID == id
		})
	})
}

func (s *settingsService) addAIFlavorRule() {
	s.aiFlavorRules.Update(func(list *[]models.AIFlavorRule) {
		*list = append(*list, models.AIFlavorRule{
			ID:      models.NewID(),
			Text:    "",
			Enabled: true,
			Kind:    "rule",
		})
	})
}

func (s *settingsService) removeAIFlavorRule(id string) {
	s.aiFlavorRules.Update(func(list *[]models.AIFlavorRule) {
		*list = slices.DeleteFunc(*list, func(item models.AIFlavorRule) bool {
			return item.ID == id
		})
	})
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
