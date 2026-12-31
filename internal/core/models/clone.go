package models

import (
	"maps"
	"slices"
)

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	return new(*p)
}

func cloneSlice[T any](src []T, clone func(T) T) []T {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i] = clone(out[i])
	}
	return out
}

// Clone deep-copies a writing plan and its stages.
func (p WritingPlan) Clone() WritingPlan {
	out := p
	out.Stages = slices.Clone(p.Stages)
	return out
}

// Clone deep-copies the provider fields that hold pointers or mutable slices,
// keeping a background task's provider frozen after submit.
func (p ProviderSetting) Clone() ProviderSetting {
	out := p
	out.Thinking = clonePtr(p.Thinking)
	out.ThinkingLevel = clonePtr(p.ThinkingLevel)
	out.ReasoningOffStyle = clonePtr(p.ReasoningOffStyle)
	out.Preset = clonePtr(p.Preset)
	out.WireProtocol = clonePtr(p.WireProtocol)
	if p.ReasoningCaps != nil {
		caps := *p.ReasoningCaps
		caps.Supported = slices.Clone(p.ReasoningCaps.Supported)
		out.ReasoningCaps = &caps
	}
	return out
}

// CloneProviderSettings deep-copies a provider list while preserving nil.
func CloneProviderSettings(src []ProviderSetting) []ProviderSetting {
	return cloneSlice(src, func(p ProviderSetting) ProviderSetting { return p.Clone() })
}

// Clone deep-copies a skill profile's bound agent list.
func (s SkillProfile) Clone() SkillProfile {
	out := s
	out.BoundAgentIDs = slices.Clone(s.BoundAgentIDs)
	return out
}

// CloneSkillProfiles deep-copies each skill profile.
func CloneSkillProfiles(src []SkillProfile) []SkillProfile {
	return cloneSlice(src, func(p SkillProfile) SkillProfile { return p.Clone() })
}

// Clone deep-copies a corpus entry's tags.
func (e CorpusEntry) Clone() CorpusEntry {
	out := e
	out.Tags = slices.Clone(e.Tags)
	return out
}

// CloneCorpusEntries deep-copies each corpus entry.
func CloneCorpusEntries(src []CorpusEntry) []CorpusEntry {
	return cloneSlice(src, func(e CorpusEntry) CorpusEntry { return e.Clone() })
}

// Clone deep-copies a corpus library and its nested entries and key sets.
func (l CorpusLibrary) Clone() CorpusLibrary {
	out := l
	out.Entries = CloneCorpusEntries(l.Entries)
	out.ProcessedKeys = slices.Clone(l.ProcessedKeys)
	out.DeletedTextKeys = slices.Clone(l.DeletedTextKeys)
	out.ClassifiedKeys = slices.Clone(l.ClassifiedKeys)
	out.ProjectID = clonePtr(l.ProjectID)
	return out
}

// CloneCorpusLibraries deep-copies a list of corpus libraries.
func CloneCorpusLibraries(src []CorpusLibrary) []CorpusLibrary {
	return cloneSlice(src, func(l CorpusLibrary) CorpusLibrary { return l.Clone() })
}

// Clone deep-copies the settings document so background exports and backups
// can read a frozen snapshot without racing the UI thread's edits.
func (s AppSettings) Clone() AppSettings {
	out := s
	out.Providers = CloneProviderSettings(s.Providers)
	out.Credentials = slices.Clone(s.Credentials)
	out.UniverseEntries = slices.Clone(s.UniverseEntries)
	out.EnabledUniverseEntryIDs = slices.Clone(s.EnabledUniverseEntryIDs)
	out.GlobalPresetItems = slices.Clone(s.GlobalPresetItems)
	out.AIFlavorRuleItems = slices.Clone(s.AIFlavorRuleItems)
	out.ForbiddenWords = slices.Clone(s.ForbiddenWords)
	out.PromptBlockPreferences = slices.Clone(s.PromptBlockPreferences)
	out.Skills = slices.Clone(s.Skills)
	out.StyleLibrary = s.StyleLibrary.Clone()
	out.CorpusLibraries = CloneCorpusLibraries(s.CorpusLibraries)
	out.CharacterLibrary = CloneCharacterCards(s.CharacterLibrary)
	out.UsageResetFloors = maps.Clone(s.UsageResetFloors)
	out.ChatShortcuts = slices.Clone(s.ChatShortcuts)
	out.FavoriteModelIDs = slices.Clone(s.FavoriteModelIDs)
	out.Agents = slices.Clone(s.Agents)
	out.SkillProfiles = CloneSkillProfiles(s.SkillProfiles)
	return out
}

// Clone deep-copies the project fields that own pointers.
func (p Project) Clone() Project {
	out := p
	out.CoverImagePayload = clonePtr(p.CoverImagePayload)
	out.TrashedAt = clonePtr(p.TrashedAt)
	out.BodyCharacterCount = clonePtr(p.BodyCharacterCount)
	out.BodyUTF16Length = clonePtr(p.BodyUTF16Length)
	return out
}

// Clone deep-copies a world version snapshot and its world book.
func (s WorldVersionSnapshot) Clone() WorldVersionSnapshot {
	out := s
	out.World = s.World.Clone()
	return out
}

// CloneWorldVersions deep-copies a world version history.
func CloneWorldVersions(src []WorldVersionSnapshot) []WorldVersionSnapshot {
	return cloneSlice(src, func(s WorldVersionSnapshot) WorldVersionSnapshot { return s.Clone() })
}

// Clone deep-copies an online distillation checkpoint.
func (c OnlineDistillationCheckpoint) Clone() OnlineDistillationCheckpoint {
	out := c
	out.Characters = CloneCharacterCards(c.Characters)
	out.Events = CloneEventCards(c.Events)
	return out
}

// Clone deep-copies every mutable slice, map and pointer in the project
// payload, including nested world versions and world state.
func (p ProjectPayload) Clone() ProjectPayload {
	out := p
	out.Chapters = slices.Clone(p.Chapters)
	out.Messages = CloneChatMessages(p.Messages)
	out.ChatRef = clonePtr(p.ChatRef)
	out.World = p.World.Clone()
	out.WorldVersions = CloneWorldVersions(p.WorldVersions)
	out.ContinuationAnchor = clonePtr(p.ContinuationAnchor)
	out.SceneBoundaryOffset = clonePtr(p.SceneBoundaryOffset)
	out.BodyPromptStartCodePoint = clonePtr(p.BodyPromptStartCodePoint)
	out.BodyPromptEndCodePoint = clonePtr(p.BodyPromptEndCodePoint)
	out.ReaderBookmarks = slices.Clone(p.ReaderBookmarks)
	out.TranslationTypeset = clonePtr(p.TranslationTypeset)
	out.TranslationBookmarkRow = clonePtr(p.TranslationBookmarkRow)
	out.EnabledUniverseEntryIDs = slices.Clone(p.EnabledUniverseEntryIDs)
	out.SharedSourceIDs = slices.Clone(p.SharedSourceIDs)
	out.LocalSourceDocuments = slices.Clone(p.LocalSourceDocuments)
	out.DeletedChatMessageIDs = slices.Clone(p.DeletedChatMessageIDs)
	out.RequestSnapshots = CloneRequestSnapshots(p.RequestSnapshots)
	out.BodyAppendReceipts = slices.Clone(p.BodyAppendReceipts)
	out.LastBodyAppendUndo = clonePtr(p.LastBodyAppendUndo)
	out.LastBodyAppendRedo = clonePtr(p.LastBodyAppendRedo)
	out.GeneratingMessageID = clonePtr(p.GeneratingMessageID)
	out.InterruptedMessageIDs = slices.Clone(p.InterruptedMessageIDs)
	if p.OnlineDistillationCheckpoint != nil {
		checkpoint := p.OnlineDistillationCheckpoint.Clone()
		out.OnlineDistillationCheckpoint = &checkpoint
	}
	out.TranslationGlossary = CloneGlossary(p.TranslationGlossary)
	out.WritingPlan = ClonePlan(p.WritingPlan)
	out.WritingPlans = ClonePlans(p.WritingPlans)
	return out
}

// Clone deep-copies a chat message and its variants, model pointer and notes.
func (m ChatMessage) Clone() ChatMessage {
	out := m
	out.Variants = slices.Clone(m.Variants)
	out.Model = clonePtr(m.Model)
	out.VariantReasonings = slices.Clone(m.VariantReasonings)
	out.WritingPlanDraft = ClonePlan(m.WritingPlanDraft)
	out.NPCNotes = slices.Clone(m.NPCNotes)
	return out
}

// CloneChatMessages deep-copies message variants, plans and reasoning slices.
func CloneChatMessages(src []ChatMessage) []ChatMessage {
	return cloneSlice(src, func(m ChatMessage) ChatMessage { return m.Clone() })
}

// Clone deep-copies a request snapshot and its messages.
func (s RequestSnapshot) Clone() RequestSnapshot {
	out := s
	out.SourceIDs = slices.Clone(s.SourceIDs)
	out.Messages = slices.Clone(s.Messages)
	for i := range out.Messages {
		out.Messages[i].ToolCalls = slices.Clone(out.Messages[i].ToolCalls)
	}
	return out
}

// CloneRequestSnapshots deep-copies request messages and tool calls.
func CloneRequestSnapshots(src []RequestSnapshot) []RequestSnapshot {
	return cloneSlice(src, func(s RequestSnapshot) RequestSnapshot { return s.Clone() })
}

// Clone deep-copies a character dynamic snapshot.
func (c CharacterDynamicSnapshot) Clone() CharacterDynamicSnapshot {
	out := c
	out.Possessions = slices.Clone(c.Possessions)
	return out
}

// Clone deep-copies every mutable field of one character sheet.
func (c CharacterCard) Clone() CharacterCard {
	out := c
	out.VoiceSamples = slices.Clone(c.VoiceSamples)
	out.Aliases = slices.Clone(c.Aliases)
	out.CustomEntries = slices.Clone(c.CustomEntries)
	out.Memories = slices.Clone(c.Memories)
	if c.DynamicSnapshot != nil {
		snapshot := c.DynamicSnapshot.Clone()
		out.DynamicSnapshot = &snapshot
	}
	out.SnapshotConflicts = slices.Clone(c.SnapshotConflicts)
	out.Enabled = clonePtr(c.Enabled)
	out.PortraitVariants = slices.Clone(c.PortraitVariants)
	out.Schedule = slices.Clone(c.Schedule)
	return out
}

// CloneCharacterCards deep-copies every field of each character card.
func CloneCharacterCards(src []CharacterCard) []CharacterCard {
	return cloneSlice(src, func(c CharacterCard) CharacterCard { return c.Clone() })
}

// Clone deep-copies an event card's character references.
func (e EventCard) Clone() EventCard {
	out := e
	out.Characters = slices.Clone(e.Characters)
	return out
}

// CloneEventCards deep-copies each event's character references.
func CloneEventCards(src []EventCard) []EventCard {
	return cloneSlice(src, func(e EventCard) EventCard { return e.Clone() })
}

// Clone deep-copies a plot thread's related characters.
func (p PlotThread) Clone() PlotThread {
	out := p
	out.RelatedCharacters = slices.Clone(p.RelatedCharacters)
	return out
}

// ClonePlotThreads deep-copies each thread's related character references.
func ClonePlotThreads(src []PlotThread) []PlotThread {
	return cloneSlice(src, func(p PlotThread) PlotThread { return p.Clone() })
}

// Clone deep-copies a summary revision's source keys.
func (r SummaryRevision) Clone() SummaryRevision {
	out := r
	out.SourceMessageKeys = slices.Clone(r.SourceMessageKeys)
	return out
}

// CloneSummaryRevisions deep-copies each revision's source message keys.
func CloneSummaryRevisions(src []SummaryRevision) []SummaryRevision {
	return cloneSlice(src, func(r SummaryRevision) SummaryRevision { return r.Clone() })
}

// Clone deep-copies a character draft's aliases.
func (d CharacterDraft) Clone() CharacterDraft {
	out := d
	out.Aliases = slices.Clone(d.Aliases)
	return out
}

// Clone deep-copies entry keys, roleplay filters and optional activation
// fields.
func (w WorldbookEntry) Clone() WorldbookEntry {
	out := w
	out.ActivationMode = clonePtr(w.ActivationMode)
	out.Keys = slices.Clone(w.Keys)
	out.Order = clonePtr(w.Order)
	out.RoleplayKeywords = slices.Clone(w.RoleplayKeywords)
	out.RoleplayLocationIDs = slices.Clone(w.RoleplayLocationIDs)
	out.RoleplayCharacterIDs = slices.Clone(w.RoleplayCharacterIDs)
	return out
}

// CloneWorldbookEntries deep-copies each worldbook entry's keys, roleplay
// filters and optional activation fields.
func CloneWorldbookEntries(src []WorldbookEntry) []WorldbookEntry {
	return cloneSlice(src, func(w WorldbookEntry) WorldbookEntry { return w.Clone() })
}

// Clone deep-copies an evidence fact's references.
func (f WorldEvidenceFact) Clone() WorldEvidenceFact {
	out := f
	out.Knowers = slices.Clone(f.Knowers)
	out.Revokes = slices.Clone(f.Revokes)
	out.DependsOn = slices.Clone(f.DependsOn)
	return out
}

// CloneWorldEvidenceFacts deep-copies each evidence fact's nested slices.
func CloneWorldEvidenceFacts(src []WorldEvidenceFact) []WorldEvidenceFact {
	return cloneSlice(src, func(f WorldEvidenceFact) WorldEvidenceFact { return f.Clone() })
}

// Clone deep-copies every mutable collection in the world book.
func (w WorldBook) Clone() WorldBook {
	out := w
	out.SummarizedMessageIDs = slices.Clone(w.SummarizedMessageIDs)
	out.Characters = CloneCharacterCards(w.Characters)
	out.CharacterGroups = slices.Clone(w.CharacterGroups)
	out.Events = CloneEventCards(w.Events)
	out.OpenThreads = ClonePlotThreads(w.OpenThreads)
	out.ActiveEpistemicGaps = slices.Clone(w.ActiveEpistemicGaps)
	out.LastStateSyncOffset = clonePtr(w.LastStateSyncOffset)
	out.Corpus = CloneCorpusEntries(w.Corpus)
	out.WorldbookEntries = CloneWorldbookEntries(w.WorldbookEntries)
	out.Relationships = slices.Clone(w.Relationships)
	out.CharacterSummaries = slices.Clone(w.CharacterSummaries)
	out.MaterialChunkHashes = maps.Clone(w.MaterialChunkHashes)
	out.MaterialSourceProgress = maps.Clone(w.MaterialSourceProgress)
	out.LastRefreshedAt = clonePtr(w.LastRefreshedAt)
	out.CompletedAnalysisSegments = slices.Clone(w.CompletedAnalysisSegments)
	out.AnalysisSegments = slices.Clone(w.AnalysisSegments)
	if w.AnalysisMergedDraft != nil {
		draft := w.AnalysisMergedDraft.Clone()
		out.AnalysisMergedDraft = &draft
	}
	out.AnalysisMergedCards = CloneCharacterCards(w.AnalysisMergedCards)
	out.SummarySourceMessageKeys = slices.Clone(w.SummarySourceMessageKeys)
	out.SummaryPreviousRevisions = CloneSummaryRevisions(w.SummaryPreviousRevisions)
	out.EvidenceFacts = CloneWorldEvidenceFacts(w.EvidenceFacts)
	return out
}
