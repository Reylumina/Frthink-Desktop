package narrative

import (
	"sort"
	"strings"

	"frthink/internal/core/models"
)

// WorldFactEvent is one change to an objective entity attribute.
type WorldFactEvent struct {
	ID              string          `json:"id"`
	EntityID        string          `json:"entityID"`
	Attribute       string          `json:"attribute"`
	Value           string          `json:"value"`
	NodeID          string          `json:"nodeID"`
	Authority       AuthorityRank   `json:"authority"`
	SupersedesEvent *string         `json:"supersedesEventID,omitempty"`
	QuoteAnchor     *TextSpanAnchor `json:"quoteAnchor,omitempty"`
	IsRetracted     bool            `json:"isRetracted"`
	CreatedAt       models.Date     `json:"createdAt"`
}

func (f WorldFactEvent) SlotKey() string { return f.EntityID + "\x1f" + f.Attribute }

// EpistemicBelief is what one character believes, kept apart from objective
// facts.
type EpistemicBelief struct {
	ID              string          `json:"id"`
	CharacterID     string          `json:"characterID"`
	Topic           string          `json:"topic"`
	BelievedTruth   string          `json:"believedTruth"`
	KnowsSecret     bool            `json:"knowsSecret"`
	Authority       AuthorityRank   `json:"authority"`
	UpdatedAtNodeID string          `json:"updatedAtNodeID"`
	QuoteAnchor     *TextSpanAnchor `json:"quoteAnchor,omitempty"`
	UpdatedAt       models.Date     `json:"updatedAt"`
}

func (b EpistemicBelief) SlotKey() string { return b.CharacterID + "\x1f" + b.Topic }

type ThreadLifecycle string

const (
	ThreadPending     ThreadLifecycle = "pending"
	ThreadReady       ThreadLifecycle = "ready"
	ThreadEnacted     ThreadLifecycle = "enacted"
	ThreadSatisfied   ThreadLifecycle = "satisfied"
	ThreadInvalidated ThreadLifecycle = "invalidated"
)

func (s ThreadLifecycle) IsTerminal() bool {
	return s == ThreadSatisfied || s == ThreadInvalidated
}

type RecurrenceKind string

const (
	RecurrenceOnce      RecurrenceKind = "once"
	RecurrenceRecurring RecurrenceKind = "recurring"
)

// ProspectiveThread is a planted setup with a lifecycle.
type ProspectiveThread struct {
	ID                        string           `json:"id"`
	Goal                      string           `json:"goal"`
	ActivationCue             string           `json:"activationCue"`
	Recurrence                RecurrenceKind   `json:"recurrence"`
	RelatedEntityIDs          []string         `json:"relatedEntityIDs"`
	IntendedHorizonNodeOffset *int             `json:"intendedHorizonNodeOffset,omitempty"`
	EvidenceAnchors           []TextSpanAnchor `json:"evidenceAnchors"`
	State                     ThreadLifecycle  `json:"state"`
	Authority                 AuthorityRank    `json:"authority"`
	PlantedAtNodeID           string           `json:"plantedAtNodeID"`
	UpdatedAtNodeID           string           `json:"updatedAtNodeID"`
	UpdatedAt                 models.Date      `json:"updatedAt"`
}

type EntityKind string

const (
	EntityCharacter EntityKind = "character"
	EntityLocation  EntityKind = "location"
	EntityArtifact  EntityKind = "artifact"
	EntityLore      EntityKind = "lore"
)

// EntityPage is one entity's own dossier.
type EntityPage struct {
	ID               string      `json:"id"`
	Kind             EntityKind  `json:"kind"`
	Name             string      `json:"name"`
	Aliases          []string    `json:"aliases"`
	Summary          string      `json:"summary"`
	Identity         string      `json:"identity"`
	VoiceProfile     string      `json:"voiceProfile"`
	HardBoundaries   []string    `json:"hardBoundaries"`
	CurrentFactIDs   []string    `json:"currentFactIDs"`
	ConflictWarnings []string    `json:"conflictWarnings"`
	Enabled          bool        `json:"enabled"`
	UpdatedAt        models.Date `json:"updatedAt"`
}

func NewEntityPage(id string, kind EntityKind, name string) EntityPage {
	return EntityPage{
		ID: id, Kind: kind, Name: name, Aliases: []string{}, HardBoundaries: []string{},
		CurrentFactIDs: []string{}, ConflictWarnings: []string{}, Enabled: true, UpdatedAt: models.Now(),
	}
}

// NarrativePyramid is the compact top-level index.
type NarrativePyramid struct {
	VolumeOneLiners    []string `json:"volumeOneLiners"`
	ClosedPlotlines    []string `json:"closedPlotlines"`
	RecentSceneCards   []string `json:"recentSceneCards"`
	AnchorIndexVersion uint64   `json:"anchorIndexVersion"`
}

// NarrativePyramidPatch adds lines to the pyramid without replacing it.
type NarrativePyramidPatch struct {
	AddedVolumeOneLiners     []string `json:"addedVolumeOneLiners"`
	AddedClosedPlotlines     []string `json:"addedClosedPlotlines"`
	AddedRecentSceneCards    []string `json:"addedRecentSceneCards"`
	ConsumedRecentSceneCards int      `json:"consumedRecentSceneCards,omitempty"`
	ConsumedClosedPlotlines  int      `json:"consumedClosedPlotlines,omitempty"`
	AnchorIndexVersion       *uint64  `json:"anchorIndexVersion,omitempty"`
}

// DirectiveSupersede is one replacement instruction in a plot delta.
type DirectiveSupersede struct {
	TargetID    string           `json:"targetID"`
	Replacement *AuthorDirective `json:"replacement,omitempty"`
}

// ProspectiveThreadEvent is one lifecycle transition.
type ProspectiveThreadEvent struct {
	ID                        string          `json:"id"`
	ThreadID                  string          `json:"threadID"`
	Kind                      ThreadEventKind `json:"kind"`
	Goal                      *string         `json:"goal,omitempty"`
	ActivationCue             *string         `json:"activationCue,omitempty"`
	Recurrence                *RecurrenceKind `json:"recurrence,omitempty"`
	RelatedEntityIDs          []string        `json:"relatedEntityIDs,omitempty"`
	IntendedHorizonNodeOffset *int            `json:"intendedHorizonNodeOffset,omitempty"`
	EvidenceAnchor            *TextSpanAnchor `json:"evidenceAnchor,omitempty"`
	Authority                 AuthorityRank   `json:"authority"`
	NodeID                    string          `json:"nodeID"`
	CreatedAt                 models.Date     `json:"createdAt"`
}

type ThreadEventKind string

const (
	ThreadPlant          ThreadEventKind = "plant"
	ThreadPromoteReady   ThreadEventKind = "promoteReady"
	ThreadMarkEnacted    ThreadEventKind = "markEnacted"
	ThreadMarkSatisfied  ThreadEventKind = "markSatisfied"
	ThreadInvalidate     ThreadEventKind = "invalidate"
	ThreadUpdateMetadata ThreadEventKind = "updateMetadata"
)

// PlotNodeDelta is the deterministic payload attached to one plot node.
type PlotNodeDelta struct {
	DirectiveAdds           []AuthorDirective        `json:"directiveAdds"`
	DirectiveSupersedes     []DirectiveSupersede     `json:"directiveSupersedes"`
	EntityPageUpserts       []EntityPage             `json:"entityPageUpserts"`
	EntityPageReplacements  []EntityPage             `json:"entityPageReplacements"`
	FactEvents              []WorldFactEvent         `json:"factEvents"`
	EpistemicBeliefs        []EpistemicBelief        `json:"epistemicBeliefs"`
	ThreadEvents            []ProspectiveThreadEvent `json:"threadEvents"`
	EpisodicEvents          []EpisodicEvent          `json:"episodicEvents"`
	RemovedEpisodicEventIDs []string                 `json:"removedEpisodicEventIDs"`
	// EntityPageRemovals drops pages the archive folded into another one. The facts,
	// beliefs and participations of that page go with it; the migration arrives as
	// ordinary fact and belief entries pointing at the surviving page.
	EntityPageRemovals []string               `json:"entityPageRemovals"`
	PyramidPatch       *NarrativePyramidPatch `json:"pyramidPatch,omitempty"`
}

// Empty reports whether a delta carries nothing to apply. A commit skips such a node, so
// a chatty model answer cannot grow the graph with empty steps.
func (d PlotNodeDelta) Empty() bool {
	return len(d.DirectiveAdds) == 0 && len(d.DirectiveSupersedes) == 0 &&
		len(d.EntityPageUpserts) == 0 && len(d.EntityPageReplacements) == 0 &&
		len(d.EntityPageRemovals) == 0 && len(d.FactEvents) == 0 &&
		len(d.EpistemicBeliefs) == 0 && len(d.ThreadEvents) == 0 &&
		len(d.EpisodicEvents) == 0 && len(d.RemovedEpisodicEventIDs) == 0 && d.PyramidPatch == nil
}

// StateConflictWarning records a low-authority change the reducer rejected.
type StateConflictWarning struct {
	ID                string        `json:"id"`
	EntityID          string        `json:"entityID"`
	Attribute         string        `json:"attribute"`
	ExistingEventID   string        `json:"existingEventID"`
	ExistingAuthority AuthorityRank `json:"existingAuthority"`
	ExistingValue     string        `json:"existingValue"`
	RejectedEventID   string        `json:"rejectedEventID"`
	RejectedAuthority AuthorityRank `json:"rejectedAuthority"`
	RejectedValue     string        `json:"rejectedValue"`
	NodeID            string        `json:"nodeID"`
	Message           string        `json:"message"`
}

// PreservedStyleDistillation keeps the frozen style template, notes and
// representative excerpts selected from the manuscript. It is workspace
// metadata, so replaying a story graph must preserve it separately.
type PreservedStyleDistillation struct {
	StyleTemplate    string               `json:"styleTemplate"`
	StyleNotes       string               `json:"styleNotes"`
	CentroidExemplar *models.CorpusEntry  `json:"centroidExemplar,omitempty"`
	Exemplars        []models.CorpusEntry `json:"exemplars"`
}

// IsEmpty reports whether the distillation contains no usable content.
func (p PreservedStyleDistillation) IsEmpty() bool {
	return strings.TrimSpace(p.StyleTemplate) == "" &&
		strings.TrimSpace(p.StyleNotes) == "" &&
		p.CentroidExemplar == nil && len(p.Exemplars) == 0
}

// MaterializedNarrativeState is the snapshot after replaying deltas.
type MaterializedNarrativeState struct {
	AtNodeID             string                       `json:"atNodeID"`
	PathNodeIDs          []string                     `json:"pathNodeIDs"`
	DirectiveLedger      AuthorDirectiveLedger        `json:"directiveLedger"`
	EntityPages          map[string]EntityPage        `json:"entityPages"`
	ActiveFacts          map[string]WorldFactEvent    `json:"activeFacts"`
	FactHistory          []WorldFactEvent             `json:"factHistory"`
	EpistemicBeliefs     map[string]EpistemicBelief   `json:"epistemicBeliefs"`
	Threads              map[string]ProspectiveThread `json:"threads"`
	EpisodicEvents       map[string]EpisodicEvent     `json:"episodicEvents"`
	Pyramid              NarrativePyramid             `json:"pyramid"`
	ConflictWarnings     []StateConflictWarning       `json:"conflictWarnings"`
	LatestStyleLint      *StyleLintReport             `json:"latestStyleLint,omitempty"`
	PreservedStyle       PreservedStyleDistillation   `json:"preservedStyle"`
	ActivePOVCharacterID *string                      `json:"activePOVCharacterID,omitempty"`
}

func NewMaterializedState(root string) MaterializedNarrativeState {
	return MaterializedNarrativeState{
		AtNodeID: root, PathNodeIDs: []string{}, DirectiveLedger: AuthorDirectiveLedger{},
		EntityPages: map[string]EntityPage{}, ActiveFacts: map[string]WorldFactEvent{},
		FactHistory: []WorldFactEvent{}, EpistemicBeliefs: map[string]EpistemicBelief{},
		Threads: map[string]ProspectiveThread{}, Pyramid: NarrativePyramid{},
		EpisodicEvents:   map[string]EpisodicEvent{},
		ConflictWarnings: []StateConflictWarning{},
		PreservedStyle:   PreservedStyleDistillation{Exemplars: []models.CorpusEntry{}},
	}
}

func (s MaterializedNarrativeState) FactsFor(entityID string) []WorldFactEvent {
	out := make([]WorldFactEvent, 0)
	for _, fact := range s.ActiveFacts {
		if fact.EntityID == entityID && !fact.IsRetracted {
			out = append(out, fact)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Attribute != out[j].Attribute {
			return out[i].Attribute < out[j].Attribute
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (s MaterializedNarrativeState) BeliefsFor(characterID string) []EpistemicBelief {
	out := make([]EpistemicBelief, 0)
	for _, belief := range s.EpistemicBeliefs {
		if belief.CharacterID == characterID {
			out = append(out, belief)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Topic != out[j].Topic {
			return out[i].Topic < out[j].Topic
		}
		return out[i].ID < out[j].ID
	})
	return out
}
