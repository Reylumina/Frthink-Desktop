package models

import (
	"encoding/json"
	"slices"
	"strings"
)

// WorldbookActivationMode controls when a worldbook entry enters the prompt.
type WorldbookActivationMode string

// When a worldbook entry joins the prompt.
const (
	WorldbookConstant WorldbookActivationMode = "constant"
	WorldbookKeyword  WorldbookActivationMode = "keyword"
)

// WorldbookEntry is a project-local worldbook entry (P10).
type WorldbookEntry struct {
	ID                         string                   `json:"id"`
	Title                      string                   `json:"title"`
	Body                       string                   `json:"body"`
	Enabled                    bool                     `json:"enabled"`
	UpdatedAt                  Date                     `json:"updatedAt"`
	ActivationMode             *WorldbookActivationMode `json:"activationMode,omitempty"`
	Keys                       []string                 `json:"keys,omitempty"`
	Order                      *int                     `json:"order,omitempty"`
	RoleplayMountMode          string                   `json:"roleplayMountMode,omitempty"`
	RoleplaySummary            string                   `json:"roleplaySummary,omitempty"`
	RoleplayKeywords           []string                 `json:"roleplayKeywords,omitempty"`
	RoleplayLocationIDs        []string                 `json:"roleplayLocationIds,omitempty"`
	RoleplayCharacterIDs       []string                 `json:"roleplayCharacterIds,omitempty"`
	RoleplayStickyTurns        int                      `json:"roleplayStickyTurns,omitempty"`
	RoleplayTriggerProbability int                      `json:"roleplayTriggerProbability,omitempty"`
}

// UnmarshalJSON defaults Enabled to true, as the original app does.
func (w *WorldbookEntry) UnmarshalJSON(data []byte) error {
	type plain WorldbookEntry
	var raw struct {
		plain
		Enabled *bool `json:"enabled"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*w = WorldbookEntry(raw.plain)
	w.Enabled = true
	if raw.Enabled != nil {
		w.Enabled = *raw.Enabled
	}
	if w.ID == "" {
		w.ID = NewID()
	}
	if w.UpdatedAt.IsZero() {
		w.UpdatedAt = Now()
	}
	return nil
}

// ResolvedActivationMode defaults to constant.
func (w WorldbookEntry) ResolvedActivationMode() WorldbookActivationMode {
	if w.ActivationMode == nil {
		return WorldbookConstant
	}
	return *w.ActivationMode
}

// MaterialSourceProgress tracks segmented world-material processing.
type MaterialSourceProgress struct {
	ProcessedUTF16 int    `json:"processedUtf16"`
	PrefixHash     string `json:"prefixHash"`
	PromptHash     string `json:"promptHash"`
}

// CharacterMemory is one remembered experience of a character.
type CharacterMemory struct {
	ID        string `json:"id"`
	Content   string `json:"content"`
	Evidence  string `json:"evidence"`
	CreatedAt int64  `json:"createdAt"`
}

// CharacterAnalysisSegment is one completed world-refresh segment.
type CharacterAnalysisSegment struct {
	Index           int    `json:"index"`
	StartCodePoint  int    `json:"startCodePoint"`
	EndCodePoint    int    `json:"endCodePoint"`
	ExtractedFields string `json:"extractedFields"`
}

// CharacterDraft is the in-progress merge of world-refresh output.
type CharacterDraft struct {
	Name                  string   `json:"name"`
	Identity              string   `json:"identity"`
	Personality           string   `json:"personality"`
	Voice                 string   `json:"voice"`
	Goals                 string   `json:"goals"`
	Boundaries            string   `json:"boundaries"`
	Aliases               []string `json:"aliases"`
	PersonalMemory        string   `json:"personalMemory"`
	RelationshipAttitudes string   `json:"relationshipAttitudes"`
}

// SummaryRevision is one previous version of the long-term rules log.
type SummaryRevision struct {
	Content           string   `json:"content"`
	SourceMessageKeys []string `json:"sourceMessageKeys"`
	SourceHash        string   `json:"sourceHash"`
	Enabled           bool     `json:"enabled"`
	UpdatedAt         int64    `json:"updatedAt"`
	RulesVersion      int      `json:"rulesVersion"`
}

// CharacterDynamicSnapshot is the current scene state of a character.
type CharacterDynamicSnapshot struct {
	Location    string   `json:"location"`
	Condition   string   `json:"condition"`
	Possessions []string `json:"possessions"`
	UpdatedAt   Date     `json:"updatedAt"`
}

// RenderedSummary is the one-line state a consistency pass reads: where the
// character is, how they are, and what they carry. It returns "" when the
// snapshot says nothing.
func (s CharacterDynamicSnapshot) RenderedSummary(characterName string) string {
	clauses := make([]string, 0, 3)
	if location := strings.TrimSpace(s.Location); location != "" {
		clauses = append(clauses, "现处"+location)
	}
	if condition := strings.TrimSpace(s.Condition); condition != "" {
		clauses = append(clauses, "状态为"+condition)
	}
	if len(s.Possessions) > 0 {
		clauses = append(clauses, "随身持有"+strings.Join(s.Possessions, "、"))
	}
	if len(clauses) == 0 {
		return ""
	}
	return "• " + characterName + strings.Join(clauses, "，") + "。"
}

// PlotThreadStatus is the lifecycle of a plot thread.
type PlotThreadStatus string

// Whether a plot thread is still running.
const (
	PlotThreadOpen     PlotThreadStatus = "open"
	PlotThreadResolved PlotThreadStatus = "resolved"
)

// PlotThread is a planted promise or unresolved thread.
type PlotThread struct {
	ID                string           `json:"id"`
	Title             string           `json:"title"`
	Obligation        string           `json:"obligation"`
	PlantedContext    string           `json:"plantedContext"`
	RelatedCharacters []string         `json:"relatedCharacters"`
	Status            PlotThreadStatus `json:"status"`
	UpdatedAt         Date             `json:"updatedAt"`
}

// RenderedLine is how a plot thread reads in a prompt or a check: its title, the
// characters it involves and what it obliges. A thread with no obligation ends
// in a full stop.
func (p PlotThread) RenderedLine() string {
	head := strings.TrimSpace(p.Title)
	body := strings.TrimSpace(p.Obligation)
	chars := ""
	if len(p.RelatedCharacters) > 0 {
		chars = "（涉及" + strings.Join(p.RelatedCharacters, "、") + "）"
	}
	if body == "" {
		return "• " + head + chars + "。"
	}
	return "• " + head + chars + "：" + body
}

// PortraitVariant defines an alternate character portrait and its trigger condition (v0.8.405).
type PortraitVariant struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	Trigger      string `json:"trigger"`
	PortraitPath string `json:"portraitPath"`
}

// CharacterScheduleSlot describes a character's routine placement for one day slot (v0.8.405).
type CharacterScheduleSlot struct {
	Slot       string `json:"slot"`
	LocationID string `json:"locationId"`
	Activity   string `json:"activity"`
}

// CharacterCard is a character sheet. Field names match the Android LLM
// schema: name, identity, personality, voice, goals, boundaries, aliases.
type CharacterCard struct {
	ID                    string                     `json:"id"`
	Name                  string                     `json:"name"`
	Identity              string                     `json:"identity"`
	Personality           string                     `json:"personality"`
	Voice                 string                     `json:"voice"`
	VoiceSamples          []string                   `json:"voiceSamples,omitempty"`
	Goals                 string                     `json:"goals"`
	Boundaries            string                     `json:"boundaries"`
	Aliases               []string                   `json:"aliases"`
	PersonalMemory        string                     `json:"personalMemory"`
	RelationshipAttitudes string                     `json:"relationshipAttitudes"`
	CustomEntries         []CharacterCardCustomEntry `json:"customEntries"`
	Memories              []CharacterMemory          `json:"memories,omitempty"`
	DynamicSnapshot       *CharacterDynamicSnapshot  `json:"dynamicSnapshot,omitempty"`
	SnapshotConflicts     []string                   `json:"snapshotConflicts,omitempty"`
	UpdatedAt             Date                       `json:"updatedAt"`
	Enabled               *bool                      `json:"enabled,omitempty"`
	GroupID               string                     `json:"groupId,omitempty"`
	PortraitPath          string                     `json:"portraitPath,omitempty"`
	PortraitVariants      []PortraitVariant          `json:"portraitVariants,omitempty"`
	InitialIntent         string                     `json:"initialIntent,omitempty"`
	SocialTendency        string                     `json:"socialTendency,omitempty"`
	Initiative            string                     `json:"initiative,omitempty"`
	InitialImpression     string                     `json:"initialImpression,omitempty"`
	Schedule              []CharacterScheduleSlot    `json:"schedule,omitempty"`
}

// CharacterCardCustomEntry is a free-form titled section on a character card.
type CharacterCardCustomEntry struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

// NewCharacterCard builds a card with an id and timestamp.
func NewCharacterCard(name string) CharacterCard {
	return CharacterCard{
		ID:            NewID(),
		Name:          name,
		Aliases:       []string{},
		CustomEntries: []CharacterCardCustomEntry{},
		UpdatedAt:     Now(),
	}
}

// IsEnabled defaults to true when the field is absent.
func (c CharacterCard) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// CharacterGroup groups character cards; a disabled group is not sent.
type CharacterGroup struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

// EventCard is one plot event.
type EventCard struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Scene       string   `json:"scene"`
	Characters  []string `json:"characters"`
	Cause       string   `json:"cause"`
	Development string   `json:"development"`
	Consequence string   `json:"consequence"`
	UpdatedAt   Date     `json:"updatedAt"`
}

// NewEventCard builds an event card.
func NewEventCard(title string) EventCard {
	return EventCard{
		ID:         NewID(),
		Title:      title,
		Characters: []string{},
		UpdatedAt:  Now(),
	}
}

// EventCardsFromLegacyTitles restores minimal cards from a title list.
func EventCardsFromLegacyTitles(titles []string) []EventCard {
	out := make([]EventCard, 0, len(titles))
	for _, title := range titles {
		if title != "" {
			out = append(out, NewEventCard(title))
		}
	}
	return out
}

// CorpusEntry is one reusable expression collected from the manuscript.
type CorpusEntry struct {
	ID        string   `json:"id"`
	Source    string   `json:"source"`
	Title     string   `json:"title"`
	Text      string   `json:"text"`
	Category  string   `json:"category"`
	Tags      []string `json:"tags"`
	CreatedAt Date     `json:"createdAt"`
}

// WorldBook holds every world-building artifact of one book.
type WorldBook struct {
	Setting                         string                            `json:"setting"`
	CurrentState                    string                            `json:"currentState"`
	StyleTemplate                   string                            `json:"styleTemplate"`
	StyleNotes                      string                            `json:"styleNotes"`
	LongTermRules                   string                            `json:"longTermRules"`
	SummarizedMessageIDs            []string                          `json:"summarizedMessageIDs"`
	Characters                      []CharacterCard                   `json:"characters"`
	CharacterGroups                 []CharacterGroup                  `json:"characterGroups"`
	Events                          []EventCard                       `json:"events"`
	OpenThreads                     []PlotThread                      `json:"openThreads"`
	ActiveEpistemicGaps             []string                          `json:"activeEpistemicGaps"`
	LastStateSyncOffset             *int                              `json:"lastStateSyncOffset,omitempty"`
	Corpus                          []CorpusEntry                     `json:"corpus"`
	WorldbookEntries                []WorldbookEntry                  `json:"worldbookEntries"`
	PlotOutline                     string                            `json:"plotOutline"`
	Relationships                   []string                          `json:"relationships"`
	CharacterSummaries              []string                          `json:"characterSummaries"`
	MaterialChunkHashes             map[string]string                 `json:"materialChunkHashes"`
	MaterialSourceProgress          map[string]MaterialSourceProgress `json:"materialSourceProgress"`
	LastRefreshedAt                 *Date                             `json:"lastRefreshedAt,omitempty"`
	RefreshedUpTo                   int                               `json:"refreshedUpTo"`
	AnalysisSourceHash              string                            `json:"analysisSourceHash"`
	AnalysisSegmentCount            int                               `json:"analysisSegmentCount"`
	CompletedAnalysisSegments       []int                             `json:"completedAnalysisSegments"`
	AnalysisSourceCodePointCount    int                               `json:"analysisSourceCodePointCount"`
	AnalysisSegments                []CharacterAnalysisSegment        `json:"analysisSegments"`
	AnalysisMergedDraft             *CharacterDraft                   `json:"analysisMergedDraft,omitempty"`
	AnalysisMergedCards             []CharacterCard                   `json:"analysisMergedCards"`
	AnalysisCharacterBaselineSHA256 string                            `json:"analysisCharacterBaselineSHA256"`
	AnalysisWorldMaterialSHA256     string                            `json:"analysisWorldMaterialSHA256"`
	AnalysisWorldRefreshComplete    bool                              `json:"analysisWorldRefreshComplete"`
	SummarySourceHash               string                            `json:"summarySourceHash"`
	SummarySourceMessageKeys        []string                          `json:"summarySourceMessageKeys"`
	SummaryEnabled                  bool                              `json:"summaryEnabled"`
	SummaryUpdatedAt                int64                             `json:"summaryUpdatedAt"`
	SummaryRulesVersion             int                               `json:"summaryRulesVersion"`
	SummaryPreviousRevisions        []SummaryRevision                 `json:"summaryPreviousRevisions"`
	DistillInstruction              string                            `json:"distillInstruction,omitempty"`
	EvidenceFacts                   []WorldEvidenceFact               `json:"evidenceFacts,omitempty"`
}

// WorldEvidenceKnower identifies one character card explicitly present in an
// evidence quote and confirmed to know the fact (v0.8.405).
type WorldEvidenceKnower struct {
	CharacterID string `json:"characterId,omitempty"`
	Name        string `json:"name,omitempty"`
}

// WorldEvidenceFact records one verbatim quote-backed world fact produced by
// v0.8.405 Evidence-First Distillation v2.
type WorldEvidenceFact struct {
	ID                    string                `json:"id,omitempty"`
	Summary               string                `json:"summary,omitempty"`
	Quote                 string                `json:"quote,omitempty"`
	StartUTF16            int                   `json:"startUtf16,omitzero"`
	EndUTF16Exclusive     int                   `json:"endUtf16Exclusive,omitzero"`
	StartCodePoint        int                   `json:"startCodePoint,omitzero"`
	EndCodePointExclusive int                   `json:"endCodePointExclusive,omitzero"`
	PrefixHash            string                `json:"prefixHash,omitempty"`
	BodyHash              string                `json:"bodyHash,omitempty"`
	BodyLengthUTF16       int                   `json:"bodyLengthUtf16,omitzero"`
	BodyRevision          int                   `json:"bodyRevision,omitzero"`
	Knowers               []WorldEvidenceKnower `json:"knowers,omitempty"`
	Supersedes            string                `json:"supersedes,omitempty"`
	Revokes               []string              `json:"revokes,omitempty"`
	DependsOn             []string              `json:"dependsOn,omitempty"`
	Verified              bool                  `json:"verified,omitzero"`
	Conflict              bool                  `json:"conflict,omitzero"`
	Gap                   bool                  `json:"gap,omitzero"`
}

// NewWorldBook returns a world book with the desktop defaults.
func NewWorldBook() WorldBook {
	return WorldBook{
		SummarizedMessageIDs:      []string{},
		Characters:                []CharacterCard{},
		CharacterGroups:           []CharacterGroup{},
		Events:                    []EventCard{},
		OpenThreads:               []PlotThread{},
		ActiveEpistemicGaps:       []string{},
		Corpus:                    []CorpusEntry{},
		WorldbookEntries:          []WorldbookEntry{},
		Relationships:             []string{},
		CharacterSummaries:        []string{},
		MaterialChunkHashes:       map[string]string{},
		MaterialSourceProgress:    map[string]MaterialSourceProgress{},
		CompletedAnalysisSegments: []int{},
		AnalysisSegments:          []CharacterAnalysisSegment{},
		AnalysisMergedCards:       []CharacterCard{},
		SummarySourceMessageKeys:  []string{},
		SummaryEnabled:            true,
		SummaryRulesVersion:       1,
		SummaryPreviousRevisions:  []SummaryRevision{},
	}
}

// Normalize fills nil collections and maps.
func (w *WorldBook) Normalize() {
	if w.SummarizedMessageIDs == nil {
		w.SummarizedMessageIDs = []string{}
	}
	if w.Characters == nil {
		w.Characters = []CharacterCard{}
	}
	if w.CharacterGroups == nil {
		w.CharacterGroups = []CharacterGroup{}
	}
	if w.Events == nil {
		w.Events = []EventCard{}
	}
	if w.OpenThreads == nil {
		w.OpenThreads = []PlotThread{}
	}
	if w.ActiveEpistemicGaps == nil {
		w.ActiveEpistemicGaps = []string{}
	}
	if w.Corpus == nil {
		w.Corpus = []CorpusEntry{}
	}
	if w.WorldbookEntries == nil {
		w.WorldbookEntries = []WorldbookEntry{}
	}
	if w.Relationships == nil {
		w.Relationships = []string{}
	}
	if w.CharacterSummaries == nil {
		w.CharacterSummaries = []string{}
	}
	if w.MaterialChunkHashes == nil {
		w.MaterialChunkHashes = map[string]string{}
	}
	if w.MaterialSourceProgress == nil {
		w.MaterialSourceProgress = map[string]MaterialSourceProgress{}
	}
	if w.CompletedAnalysisSegments == nil {
		w.CompletedAnalysisSegments = []int{}
	}
	if w.AnalysisSegments == nil {
		w.AnalysisSegments = []CharacterAnalysisSegment{}
	}
	if w.AnalysisMergedCards == nil {
		w.AnalysisMergedCards = []CharacterCard{}
	}
	if w.SummarySourceMessageKeys == nil {
		w.SummarySourceMessageKeys = []string{}
	}
	if w.SummaryPreviousRevisions == nil {
		w.SummaryPreviousRevisions = []SummaryRevision{}
	}
	for i := range w.Characters {
		if w.Characters[i].Aliases == nil {
			w.Characters[i].Aliases = []string{}
		}
		if w.Characters[i].CustomEntries == nil {
			w.Characters[i].CustomEntries = []CharacterCardCustomEntry{}
		}
	}
	if w.SummaryRulesVersion == 0 {
		w.SummaryRulesVersion = 1
	}
}

// ApplySummaryUpdate persists one summary update and keeps up to ten older
// revisions in the summary history.
func (w *WorldBook) ApplySummaryUpdate(content string, newKeys []string, now int64) bool {
	if content == w.LongTermRules {
		return false
	}
	if w.LongTermRules != "" {
		w.SummaryPreviousRevisions = append(w.SummaryPreviousRevisions, SummaryRevision{
			Content:           w.LongTermRules,
			SourceMessageKeys: w.SummarySourceMessageKeys,
			SourceHash:        w.SummarySourceHash,
			Enabled:           w.SummaryEnabled,
			UpdatedAt:         w.SummaryUpdatedAt,
			RulesVersion:      w.SummaryRulesVersion,
		})
		if len(w.SummaryPreviousRevisions) > 10 {
			w.SummaryPreviousRevisions = w.SummaryPreviousRevisions[len(w.SummaryPreviousRevisions)-10:]
		}
	}
	keys := make([]string, 0, len(w.SummarySourceMessageKeys)+len(newKeys))
	for _, key := range w.SummarySourceMessageKeys {
		if len(key) >= 5 && key[:5] == "user:" {
			keys = append(keys, key)
		}
	}
	for _, key := range newKeys {
		found := slices.Contains(keys, key)
		if !found {
			keys = append(keys, key)
		}
	}
	w.SummarySourceMessageKeys = keys
	w.SummarySourceHash = SummaryKey{}.SourceHash(keys)
	w.SummaryEnabled = true
	w.SummaryUpdatedAt = now
	w.SummaryRulesVersion = 1
	w.LongTermRules = content

	ids := append([]string{}, w.SummarizedMessageIDs...)
	for _, key := range keys {
		id := SummaryKey{}.MessageID(key)
		if id == "" {
			continue
		}
		found := slices.Contains(ids, id)
		if !found {
			ids = append(ids, id)
		}
	}
	w.SummarizedMessageIDs = ids
	return true
}

// RestorePreviousSummary restores the last saved revision.
func (w *WorldBook) RestorePreviousSummary(now int64) bool {
	if len(w.SummaryPreviousRevisions) == 0 {
		return false
	}
	revision := w.SummaryPreviousRevisions[len(w.SummaryPreviousRevisions)-1]
	w.SummaryPreviousRevisions = w.SummaryPreviousRevisions[:len(w.SummaryPreviousRevisions)-1]
	w.LongTermRules = revision.Content
	w.SummarySourceMessageKeys = revision.SourceMessageKeys
	w.SummarySourceHash = revision.SourceHash
	w.SummaryEnabled = revision.Enabled
	w.SummaryUpdatedAt = now
	w.SummaryRulesVersion = revision.RulesVersion
	w.SummarizedMessageIDs = w.SummarizedMessageIDs[:0]
	for _, key := range revision.SourceMessageKeys {
		if id := (SummaryKey{}).MessageID(key); id != "" {
			w.SummarizedMessageIDs = append(w.SummarizedMessageIDs, id)
		}
	}
	return true
}
