package app

import (
	"maps"
	"slices"

	"frthink/internal/core/models"
)

// cloneAppSettings deep-copies the settings document so background exports and
// backups can read it without racing the UI thread's edits.
func cloneAppSettings(src models.AppSettings) models.AppSettings {
	out := src
	out.Providers = slices.Clone(src.Providers)
	for i := range out.Providers {
		provider := &out.Providers[i]
		if provider.Thinking != nil {
			value := *provider.Thinking
			provider.Thinking = &value
		}
		if provider.ThinkingLevel != nil {
			value := *provider.ThinkingLevel
			provider.ThinkingLevel = &value
		}
		if provider.ReasoningOffStyle != nil {
			value := *provider.ReasoningOffStyle
			provider.ReasoningOffStyle = &value
		}
		if provider.Preset != nil {
			value := *provider.Preset
			provider.Preset = &value
		}
		if provider.WireProtocol != nil {
			value := *provider.WireProtocol
			provider.WireProtocol = &value
		}
		if provider.ReasoningCaps != nil {
			caps := *provider.ReasoningCaps
			caps.Supported = slices.Clone(caps.Supported)
			provider.ReasoningCaps = &caps
		}
	}
	out.Credentials = slices.Clone(src.Credentials)
	out.UniverseEntries = slices.Clone(src.UniverseEntries)
	out.EnabledUniverseEntryIDs = slices.Clone(src.EnabledUniverseEntryIDs)
	out.Skills = slices.Clone(src.Skills)
	out.CorpusLibraries = slices.Clone(src.CorpusLibraries)
	for i := range out.CorpusLibraries {
		library := &out.CorpusLibraries[i]
		library.Entries = cloneCorpusEntries(library.Entries)
		library.ProcessedKeys = slices.Clone(library.ProcessedKeys)
		library.DeletedTextKeys = slices.Clone(library.DeletedTextKeys)
		library.ClassifiedKeys = slices.Clone(library.ClassifiedKeys)
		if library.ProjectID != nil {
			value := *library.ProjectID
			library.ProjectID = &value
		}
	}
	out.CharacterLibrary = cloneCharacterCards(src.CharacterLibrary)
	out.UsageResetFloors = maps.Clone(src.UsageResetFloors)
	out.ChatShortcuts = slices.Clone(src.ChatShortcuts)
	out.Agents = slices.Clone(src.Agents)
	out.SkillProfiles = slices.Clone(src.SkillProfiles)
	for i := range out.SkillProfiles {
		out.SkillProfiles[i].BoundAgentIDs = slices.Clone(out.SkillProfiles[i].BoundAgentIDs)
	}
	return out
}
