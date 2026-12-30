package models

import (
	"maps"
	"slices"
)

// CloneAppSettings deep-copies the settings document so background exports and
// backups can read it without racing the UI thread's edits.
func CloneAppSettings(src AppSettings) AppSettings {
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
	out.GlobalPresetItems = slices.Clone(src.GlobalPresetItems)
	out.AIFlavorRuleItems = slices.Clone(src.AIFlavorRuleItems)
	out.PromptBlockPreferences = slices.Clone(src.PromptBlockPreferences)
	out.Skills = slices.Clone(src.Skills)
	out.StyleLibrary = CloneStyleLibrary(src.StyleLibrary)
	out.CorpusLibraries = slices.Clone(src.CorpusLibraries)
	for i := range out.CorpusLibraries {
		library := &out.CorpusLibraries[i]
		library.Entries = CloneCorpusEntries(library.Entries)
		library.ProcessedKeys = slices.Clone(library.ProcessedKeys)
		library.DeletedTextKeys = slices.Clone(library.DeletedTextKeys)
		library.ClassifiedKeys = slices.Clone(library.ClassifiedKeys)
		if library.ProjectID != nil {
			value := *library.ProjectID
			library.ProjectID = &value
		}
	}
	out.CharacterLibrary = CloneCharacterCards(src.CharacterLibrary)
	out.UsageResetFloors = maps.Clone(src.UsageResetFloors)
	out.ChatShortcuts = slices.Clone(src.ChatShortcuts)
	out.Agents = slices.Clone(src.Agents)
	out.SkillProfiles = slices.Clone(src.SkillProfiles)
	for i := range out.SkillProfiles {
		out.SkillProfiles[i].BoundAgentIDs = slices.Clone(out.SkillProfiles[i].BoundAgentIDs)
	}
	return out
}

// CloneProject deep-copies the project fields that own pointers.
func CloneProject(project Project) Project {
	out := project
	if project.CoverImagePayload != nil {
		value := *project.CoverImagePayload
		out.CoverImagePayload = &value
	}
	if project.TrashedAt != nil {
		value := *project.TrashedAt
		out.TrashedAt = &value
	}
	if project.BodyCharacterCount != nil {
		value := *project.BodyCharacterCount
		out.BodyCharacterCount = &value
	}
	if project.BodyUTF16Length != nil {
		value := *project.BodyUTF16Length
		out.BodyUTF16Length = &value
	}
	return out
}

// CloneProjectPayload deep-copies the payload's slices, maps and nested world.
func CloneProjectPayload(src ProjectPayload) ProjectPayload {
	out := src
	out.Chapters = slices.Clone(src.Chapters)
	out.Messages = CloneChatMessages(src.Messages)
	out.ChatRef = clonePtr(src.ChatRef)
	out.World = CloneWorldBook(src.World)
	out.EnabledUniverseEntryIDs = slices.Clone(src.EnabledUniverseEntryIDs)
	out.SharedSourceIDs = slices.Clone(src.SharedSourceIDs)
	out.LocalSourceDocuments = slices.Clone(src.LocalSourceDocuments)
	out.DeletedChatMessageIDs = slices.Clone(src.DeletedChatMessageIDs)
	out.RequestSnapshots = CloneRequestSnapshots(src.RequestSnapshots)
	out.BodyAppendReceipts = slices.Clone(src.BodyAppendReceipts)
	out.InterruptedMessageIDs = slices.Clone(src.InterruptedMessageIDs)
	out.ContinuationAnchor = clonePtr(src.ContinuationAnchor)
	out.SceneBoundaryOffset = clonePtr(src.SceneBoundaryOffset)
	out.LastBodyAppendUndo = clonePtr(src.LastBodyAppendUndo)
	out.LastBodyAppendRedo = clonePtr(src.LastBodyAppendRedo)
	out.GeneratingMessageID = clonePtr(src.GeneratingMessageID)
	out.OnlineDistillationCheckpoint = clonePtr(src.OnlineDistillationCheckpoint)
	if src.OnlineDistillationCheckpoint != nil {
		out.OnlineDistillationCheckpoint.Characters = CloneCharacterCards(src.OnlineDistillationCheckpoint.Characters)
		out.OnlineDistillationCheckpoint.Events = CloneEventCards(src.OnlineDistillationCheckpoint.Events)
	}
	out.TranslationGlossary = CloneTranslationGlossary(src.TranslationGlossary)
	out.WritingPlan = CloneWritingPlan(src.WritingPlan)
	out.WritingPlans = CloneWritingPlans(src.WritingPlans)
	return out
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	return new(*p)
}

// CloneChatMessages deep-copies message variants and reasoning slices.
func CloneChatMessages(src []ChatMessage) []ChatMessage {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].Variants = slices.Clone(out[i].Variants)
		out[i].VariantReasonings = slices.Clone(out[i].VariantReasonings)
		out[i].WritingPlanDraft = CloneWritingPlan(src[i].WritingPlanDraft)
		out[i].NPCNotes = slices.Clone(src[i].NPCNotes)
	}
	return out
}

// CloneRequestSnapshots deep-copies request messages and tool calls.
func CloneRequestSnapshots(src []RequestSnapshot) []RequestSnapshot {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].SourceIDs = slices.Clone(out[i].SourceIDs)
		out[i].Messages = slices.Clone(out[i].Messages)
		for j := range out[i].Messages {
			out[i].Messages[j].ToolCalls = slices.Clone(out[i].Messages[j].ToolCalls)
		}
	}
	return out
}

// CloneWorldBook deep-copies every mutable collection in the world book.
func CloneWorldBook(src WorldBook) WorldBook {
	out := src
	out.SummarizedMessageIDs = slices.Clone(src.SummarizedMessageIDs)
	out.Characters = CloneCharacterCards(src.Characters)
	out.CharacterGroups = slices.Clone(src.CharacterGroups)
	out.Events = CloneEventCards(src.Events)
	out.OpenThreads = ClonePlotThreads(src.OpenThreads)
	out.ActiveEpistemicGaps = slices.Clone(src.ActiveEpistemicGaps)
	out.Corpus = CloneCorpusEntries(src.Corpus)
	out.WorldbookEntries = CloneWorldbookEntries(src.WorldbookEntries)
	out.Relationships = slices.Clone(src.Relationships)
	out.CharacterSummaries = slices.Clone(src.CharacterSummaries)
	out.MaterialChunkHashes = maps.Clone(src.MaterialChunkHashes)
	out.MaterialSourceProgress = maps.Clone(src.MaterialSourceProgress)
	out.CompletedAnalysisSegments = slices.Clone(src.CompletedAnalysisSegments)
	out.AnalysisSegments = slices.Clone(src.AnalysisSegments)
	if src.AnalysisMergedDraft != nil {
		draft := *src.AnalysisMergedDraft
		draft.Aliases = slices.Clone(draft.Aliases)
		out.AnalysisMergedDraft = &draft
	}
	out.AnalysisMergedCards = CloneCharacterCards(src.AnalysisMergedCards)
	out.SummarySourceMessageKeys = slices.Clone(src.SummarySourceMessageKeys)
	out.SummaryPreviousRevisions = CloneSummaryRevisions(src.SummaryPreviousRevisions)
	out.EvidenceFacts = CloneWorldEvidenceFacts(src.EvidenceFacts)
	if src.LastStateSyncOffset != nil {
		value := *src.LastStateSyncOffset
		out.LastStateSyncOffset = &value
	}
	if src.LastRefreshedAt != nil {
		value := *src.LastRefreshedAt
		out.LastRefreshedAt = &value
	}
	return out
}

// CloneCharacterCards deep-copies character aliases, memories and snapshots.
func CloneCharacterCards(src []CharacterCard) []CharacterCard {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].Aliases = slices.Clone(out[i].Aliases)
		out[i].CustomEntries = slices.Clone(out[i].CustomEntries)
		out[i].Memories = slices.Clone(out[i].Memories)
		out[i].SnapshotConflicts = slices.Clone(out[i].SnapshotConflicts)
		if out[i].Enabled != nil {
			value := *out[i].Enabled
			out[i].Enabled = &value
		}
		if out[i].DynamicSnapshot != nil {
			ds := *out[i].DynamicSnapshot
			ds.Possessions = slices.Clone(ds.Possessions)
			out[i].DynamicSnapshot = &ds
		}
	}
	return out
}

// CloneEventCards deep-copies each event's character references.
func CloneEventCards(src []EventCard) []EventCard {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].Characters = slices.Clone(out[i].Characters)
	}
	return out
}

// ClonePlotThreads deep-copies each thread's related character references.
func ClonePlotThreads(src []PlotThread) []PlotThread {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].RelatedCharacters = slices.Clone(out[i].RelatedCharacters)
	}
	return out
}

// CloneCorpusEntries deep-copies each entry's tag slice.
func CloneCorpusEntries(src []CorpusEntry) []CorpusEntry {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].Tags = slices.Clone(out[i].Tags)
	}
	return out
}

// CloneWorldbookEntries deep-copies entry keys and optional activation fields.
func CloneWorldbookEntries(src []WorldbookEntry) []WorldbookEntry {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].Keys = slices.Clone(out[i].Keys)
		if out[i].ActivationMode != nil {
			value := *out[i].ActivationMode
			out[i].ActivationMode = &value
		}
		if out[i].Order != nil {
			value := *out[i].Order
			out[i].Order = &value
		}
	}
	return out
}

// CloneSummaryRevisions deep-copies each revision's source message keys.
func CloneSummaryRevisions(src []SummaryRevision) []SummaryRevision {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].SourceMessageKeys = slices.Clone(out[i].SourceMessageKeys)
	}
	return out
}

// CloneWorldEvidenceFacts deep-copies each evidence fact's nested slices.
func CloneWorldEvidenceFacts(src []WorldEvidenceFact) []WorldEvidenceFact {
	if src == nil {
		return nil
	}
	out := slices.Clone(src)
	for i := range out {
		out[i].Knowers = slices.Clone(src[i].Knowers)
		out[i].Revokes = slices.Clone(src[i].Revokes)
		out[i].DependsOn = slices.Clone(src[i].DependsOn)
	}
	return out
}
