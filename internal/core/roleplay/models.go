// Package roleplay implements the pure domain model, action protocol, prompt
// builders, deterministic hard settlement, and state machine for free-form
// roleplay / world simulation aligned with Android v0.8.405.
package roleplay

import (
	"errors"

	"frthink/internal/core/models"
)

// ArchiveFormatV1 and ArchiveFormatV2 identify desktop/Android roleplay archive formats.
const (
	ArchiveFormatV1 = 1
	ArchiveFormatV2 = 2
)

// ErrCorruptedArchive indicates an unreadable or inconsistent roleplay archive payload.
var ErrCorruptedArchive = errors.New("演绎存档格式无效")

// Archive holds all roleplay sessions for one book and a configurable default world template.
type Archive struct {
	FormatVersion int       `json:"formatVersion"`
	ActiveID      string    `json:"activeId,omitempty"`
	Sessions      []Session `json:"sessions"`
	World         World     `json:"world"`
}

// Session represents one playable roleplay branch/timeline.
type Session struct {
	ID                string             `json:"id"`
	Title             string             `json:"title"`
	ParentID          string             `json:"parentId,omitempty"`
	PlayerCharacterID string             `json:"playerCharacterId,omitempty"`
	Revision          int64              `json:"revision"`
	World             World              `json:"world"`
	Turns             []Turn             `json:"turns"`
	PendingTransition *PendingTransition `json:"pendingTransition,omitempty"`
	PlaybackTurnID    string             `json:"playbackTurnId,omitempty"`
	PlaybackOffset    int                `json:"playbackOffset,omitempty"`
	CreatedAt         models.Date        `json:"createdAt"`
	UpdatedAt         models.Date        `json:"updatedAt"`
}

// PendingTransition stores an unfinished scene/time transition awaiting confirmation.
type PendingTransition struct {
	Time          string `json:"time"`
	DestinationID string `json:"destinationId"`
	AdvanceSlots  int    `json:"advanceSlots,omitempty"`
	Reason        string `json:"reason,omitempty"`
}

// TransitionRequest describes an LLM-predicted route move or time-skip request.
type TransitionRequest struct {
	DestinationID string `json:"destinationId,omitempty"`
	AdvanceSlots  int    `json:"advanceSlots,omitempty"`
	Resume        bool   `json:"resume,omitempty"`
}

// TransitionPrediction is the parsed JSON output from the transition predictor.
type TransitionPrediction struct {
	Span              string `json:"span"` // "SHORT" / "DAYS" / "LONG"
	StopForPlayer     bool   `json:"stopForPlayer"`
	StopReason        string `json:"stopReason,omitempty"`
	Narration         string `json:"narration,omitempty"`
	ArrivedLocationID string `json:"arrivedLocationId,omitempty"`
	ElapsedSlots      int    `json:"elapsedSlots,omitempty"`
}

// Turn represents one settled step in a session.
type Turn struct {
	ID                 string            `json:"id"`
	Action             ActionType        `json:"action"`
	ActorID            string            `json:"actorId,omitempty"`
	Input              string            `json:"input"`
	Summary            string            `json:"summary,omitempty"`
	Narration          string            `json:"narration,omitempty"`
	Lines              []Line            `json:"lines,omitempty"`
	Components         []Component       `json:"components,omitempty"`
	SuggestedActions   []SuggestedAction `json:"suggestedActions,omitempty"`
	Changes            []string          `json:"changes,omitempty"`
	Locked             bool              `json:"locked,omitempty"`
	BeforeWorld        *World            `json:"beforeWorld,omitempty"`
	Variants           []TurnVariant     `json:"variants,omitempty"`
	ActiveVariantIndex int               `json:"activeVariantIndex,omitempty"`
	CreatedAt          models.Date       `json:"createdAt"`
}

// TurnVariant stores an alternative outcome for replay/branching of a turn.
type TurnVariant struct {
	ID               string            `json:"id"`
	Narration        string            `json:"narration,omitempty"`
	Lines            []Line            `json:"lines,omitempty"`
	Components       []Component       `json:"components,omitempty"`
	SuggestedActions []SuggestedAction `json:"suggestedActions,omitempty"`
	AfterWorld       *World            `json:"afterWorld,omitempty"`
	CreatedAt        models.Date       `json:"createdAt"`
}

// World holds the complete mutable simulation state for a session or book template.
type World struct {
	Enabled              bool                      `json:"enabled"`
	PlayerCharacterID    string                    `json:"playerCharacterId,omitempty"`
	StartLocationID      string                    `json:"startLocationId,omitempty"`
	GlobalRules          string                    `json:"globalRules,omitempty"`
	Clock                WorldClock                `json:"clock"`
	PlayerLocationID     string                    `json:"playerLocationId"`
	PlayerHiddenInSpotID string                    `json:"playerHiddenInSpotId,omitempty"`
	Locations            []Location                `json:"locations"`
	Routes               []Route                   `json:"routes"`
	CharacterStates      map[string]CharacterState `json:"characterStates"`
	Facts                []WorldFact               `json:"facts"`
	Relationships        RelationshipGraph         `json:"relationships"`
	Numbers              []SceneNumber             `json:"numbers"`
	Variables            []SceneVariable           `json:"variables"`
	GlobalActions        []SceneAction             `json:"globalActions"`
	PresetEvents         []SceneEvent              `json:"presetEvents"`
	Mailbox              []PhoneMessage            `json:"mailbox"`
	Moments              []MomentPost              `json:"moments"`
	BackgroundRecords    []BackgroundRecord        `json:"backgroundRecords"`
	StoryArcs            []StoryArc                `json:"storyArcs,omitempty"`
	DialogueTopics       []DialogueTopic           `json:"dialogueTopics,omitempty"`
	ResolvedEventIDs     []string                  `json:"resolvedEventIds,omitempty"`
	TimeLockEventIDs     []string                  `json:"timeLockEventIds,omitempty"`
}

// ArcCondition defines an optional world-state predicate that advances a story arc stage.
type ArcCondition struct {
	Slot       DaySlot `json:"slot,omitempty"`
	LocationID string  `json:"locationId,omitempty"`
	NumberID   string  `json:"numberId,omitempty"`
	MinValue   *int    `json:"minValue,omitempty"`
	VarKey     string  `json:"varKey,omitempty"`
	VarValue   string  `json:"varValue,omitempty"`
}

// ArcStage represents one milestone within a StoryArc.
type ArcStage struct {
	ID        string        `json:"id"`
	Title     string        `json:"title"`
	Goal      string        `json:"goal"`
	Condition *ArcCondition `json:"condition,omitempty"`
}

// StoryArc tracks a multi-stage narrative arc inside a roleplay world.
type StoryArc struct {
	ID               string     `json:"id"`
	Title            string     `json:"title"`
	Description      string     `json:"description,omitempty"`
	Status           string     `json:"status"` // "ACTIVE" / "COMPLETED" / "PAUSED"
	Stages           []ArcStage `json:"stages,omitempty"`
	ActiveStageIndex int        `json:"activeStageIndex"`
}

// DialogueTopic tracks an ongoing conversation thread with a character.
type DialogueTopic struct {
	ID          string      `json:"id"`
	CharacterID string      `json:"characterId"`
	Title       string      `json:"title"`
	Summary     string      `json:"summary,omitempty"`
	Status      string      `json:"status"` // "OPEN" / "DISCUSSED" / "RESOLVED"
	UpdatedAt   models.Date `json:"updatedAt"`
}

// WorldClock tracks virtual simulation time across four day slots.
type WorldClock struct {
	Year  int     `json:"year"`
	Month int     `json:"month"`
	Day   int     `json:"day"`
	Slot  DaySlot `json:"slot"`
}

// Location defines a navigable place with optional hierarchy, hiding spots, facilities, and actions.
type Location struct {
	ID             string        `json:"id"`
	Name           string        `json:"name"`
	ParentID       string        `json:"parentId,omitempty"`
	BackgroundPath string        `json:"backgroundPath,omitempty"`
	HidingSpots    []HidingSpot  `json:"hidingSpots,omitempty"`
	Facilities     []Facility    `json:"facilities,omitempty"`
	Actions        []SceneAction `json:"actions,omitempty"`
}

// HidingSpot is a stealth location inside a Location.
type HidingSpot struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// Facility is an interactive object or fixture inside a Location.
type Facility struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// Route connects two locations with a slot cost.
type Route struct {
	FromID    string `json:"fromId"`
	ToID      string `json:"toId"`
	CostSlots int    `json:"costSlots"`
	Label     string `json:"label,omitempty"`
}

// SceneAction is an executable action bound to a location or global scope.
type SceneAction struct {
	ID            string            `json:"id"`
	Label         string            `json:"label"`
	ObjectID      string            `json:"objectId,omitempty"`
	Description   string            `json:"description,omitempty"`
	Requires      map[string]string `json:"requires,omitempty"`
	Effects       map[string]string `json:"effects,omitempty"`
	NumberDeltas  map[string]int    `json:"numberDeltas,omitempty"`
	AdvanceSlot   bool              `json:"advanceSlot,omitempty"`
	Disabled      bool              `json:"disabled,omitempty"`
	DynamicSource bool              `json:"dynamicSource,omitempty"`
}

// SceneEvent is a preset or director-planned event in the world.
type SceneEvent struct {
	ID           string            `json:"id"`
	Label        string            `json:"label"`
	Summary      string            `json:"summary,omitempty"`
	LocationID   string            `json:"locationId"`
	WhenLabel    string            `json:"whenLabel,omitempty"`
	Requires     map[string]string `json:"requires,omitempty"`
	Effects      map[string]string `json:"effects,omitempty"`
	NumberDeltas map[string]int    `json:"numberDeltas,omitempty"`
	Public       bool              `json:"public,omitempty"`
	Slots        []DaySlot         `json:"slots,omitempty"`
}

// SceneNumber defines a bounded integer metric.
type SceneNumber struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Value             int      `json:"value"`
	Initial           int      `json:"initial"`
	Min               int      `json:"min"`
	Max               int      `json:"max"`
	MaxStep           int      `json:"maxStep"`
	UsageRule         string   `json:"usageRule,omitempty"`
	BindingMode       string   `json:"bindingMode,omitempty"`
	BoundCharacterIDs []string `json:"boundCharacterIds,omitempty"`
}

// SceneVariable defines a discrete string state variable with an allowed value set.
type SceneVariable struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Value   string   `json:"value"`
	Initial string   `json:"initial"`
	Allowed []string `json:"allowed,omitempty"`
}

// CharacterState stores runtime state for a single NPC in the world.
type CharacterState struct {
	LocationID     string   `json:"locationId"`
	Mood           string   `json:"mood,omitempty"`
	StatusTags     []string `json:"statusTags,omitempty"`
	CurrentIntent  string   `json:"currentIntent,omitempty"`
	Affection      int      `json:"affection,omitempty"`
	Trust          int      `json:"trust,omitempty"`
	KnownFactIDs   []string `json:"knownFactIds,omitempty"`
	RefutedFactIDs []string `json:"refutedFactIds,omitempty"`
	Locked         bool     `json:"locked,omitempty"`
	Deceased       bool     `json:"deceased,omitempty"`
	OffscreenPlace string   `json:"offscreenPlace,omitempty"`
	DailyActivity  string   `json:"dailyActivity,omitempty"`
}

// FactVisibility controls who can perceive a world fact.
type FactVisibility string

// Visibility levels for WorldFact records.
const (
	FactPrivate   FactVisibility = "PRIVATE"
	FactWitnessed FactVisibility = "WITNESSED"
	FactPublic    FactVisibility = "PUBLIC"
)

// FactAuthority distinguishes authoritative facts from model-proposed candidates.
type FactAuthority string

// Authority levels distinguishing confirmed facts from model candidates.
const (
	FactAuthoritative  FactAuthority = "AUTHORITATIVE"
	FactModelCandidate FactAuthority = "MODEL_CANDIDATE"
	FactLegacy         FactAuthority = "LEGACY"
)

// FactStatus tracks the lifecycle of a world fact.
type FactStatus string

// Lifecycle states for WorldFact records.
const (
	FactActive      FactStatus = "ACTIVE"
	FactExpired     FactStatus = "EXPIRED"
	FactInvalidated FactStatus = "INVALIDATED"
	FactFulfilled   FactStatus = "FULFILLED"
	FactSuperseded  FactStatus = "SUPERSEDED"
)

// WorldFact records one settled or candidate fact in the simulation.
type WorldFact struct {
	ID              string         `json:"id"`
	Type            string         `json:"type"`
	Summary         string         `json:"summary"`
	SubjectID       string         `json:"subjectId,omitempty"`
	TargetID        string         `json:"targetId,omitempty"`
	LocationID      string         `json:"locationId,omitempty"`
	Day             int            `json:"day"`
	Slot            DaySlot        `json:"slot"`
	Witnesses       []string       `json:"witnesses,omitempty"`
	Visibility      FactVisibility `json:"visibility"`
	Authority       FactAuthority  `json:"authority"`
	Status          FactStatus     `json:"status"`
	Importance      int            `json:"importance,omitempty"`
	IdempotencyKey  string         `json:"idempotencyKey,omitempty"`
	EvidenceFactIDs []string       `json:"evidenceFactIds,omitempty"`
	ExpiresDay      *int           `json:"expiresDay,omitempty"`
}

// RelationshipGraph stores relationship dimensions and directed edges.
type RelationshipGraph struct {
	Dimensions []RelationshipDimension `json:"dimensions"`
	Edges      []RelationshipEdge      `json:"edges"`
}

// RelationshipDimension defines one axis of interpersonal attitude.
type RelationshipDimension struct {
	ID       string              `json:"id"`
	Name     string              `json:"name"`
	Note     string              `json:"note,omitempty"`
	Initial  int                 `json:"initial"`
	Min      int                 `json:"min"`
	Max      int                 `json:"max"`
	MaxStep  int                 `json:"maxStep"`
	RiseRule string              `json:"riseRule,omitempty"`
	FallRule string              `json:"fallRule,omitempty"`
	Levels   []RelationshipLevel `json:"levels,omitempty"`
}

// RelationshipLevel labels a numeric range within a RelationshipDimension.
type RelationshipLevel struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Min    int    `json:"min"`
	Max    int    `json:"max"`
	Effect string `json:"effect,omitempty"`
}

// RelationshipEdge holds directional attitude values from SourceID to TargetID.
type RelationshipEdge struct {
	SourceID      string         `json:"sourceId"`
	TargetID      string         `json:"targetId"`
	Values        map[string]int `json:"values"`
	Revealed      bool           `json:"revealed"`
	Impression    string         `json:"impression,omitempty"`
	Attitude      string         `json:"attitude,omitempty"`
	Expectation   string         `json:"expectation,omitempty"`
	Unresolved    string         `json:"unresolved,omitempty"`
	Source        string         `json:"source,omitempty"`
	SourceFactIDs []string       `json:"sourceFactIds,omitempty"`
}

// RelationshipChange is one proposed delta on a relationship edge.
type RelationshipChange struct {
	SourceID      string   `json:"sourceId"`
	TargetID      string   `json:"targetId"`
	DimensionID   string   `json:"dimensionId"`
	Delta         int      `json:"delta"`
	Reason        string   `json:"reason,omitempty"`
	Impression    string   `json:"impression,omitempty"`
	Attitude      string   `json:"attitude,omitempty"`
	Expectation   string   `json:"expectation,omitempty"`
	Unresolved    string   `json:"unresolved,omitempty"`
	Source        string   `json:"source,omitempty"`
	SourceFactIDs []string `json:"sourceFactIds,omitempty"`
}

// PhoneMessage represents one message in the in-world phone mailbox.
type PhoneMessage struct {
	ID        string      `json:"id"`
	Sender    string      `json:"sender"`
	Recipient string      `json:"recipient"`
	Text      string      `json:"text"`
	Time      string      `json:"time"`
	Read      bool        `json:"read"`
	CreatedAt models.Date `json:"createdAt"`
}

// MomentPost represents one social feed (朋友圈) post.
type MomentPost struct {
	ID         string          `json:"id"`
	AuthorID   string          `json:"authorId"`
	AuthorName string          `json:"authorName"`
	Text       string          `json:"text"`
	Location   string          `json:"location,omitempty"`
	Time       string          `json:"time,omitempty"`
	LikedBy    []string        `json:"likedBy,omitempty"`
	Comments   []MomentComment `json:"comments,omitempty"`
}

// MomentComment is a comment attached to a MomentPost.
type MomentComment struct {
	ID                string `json:"id"`
	AuthorID          string `json:"authorId"`
	AuthorName        string `json:"authorName"`
	ReplyToAuthorName string `json:"replyToAuthorName,omitempty"`
	Text              string `json:"text"`
	Time              string `json:"time,omitempty"`
}

// BackgroundRecord logs one offscreen NPC interaction.
type BackgroundRecord struct {
	ID             string   `json:"id"`
	Time           string   `json:"time"`
	ParticipantIDs []string `json:"participantIds"`
	LocationID     string   `json:"locationId"`
	Summary        string   `json:"summary"`
	Kind           string   `json:"kind,omitempty"`
}

// ComponentKind enumerates interactive UI components allowed in director output.
type ComponentKind string

// Whitelisted interactive component kinds emitted by the director.
const (
	ComponentMessage  ComponentKind = "MESSAGE"
	ComponentNotice   ComponentKind = "NOTICE"
	ComponentDocument ComponentKind = "DOCUMENT"
	ComponentChoice   ComponentKind = "CHOICE"
	ComponentItem     ComponentKind = "ITEM"
)

// Line represents a single spoken or narrated line in a turn performance.
type Line struct {
	SpeakerID       string `json:"speakerId,omitempty"`
	SpeakerName     string `json:"speakerName,omitempty"`
	Text            string `json:"text"`
	PortraitVariant string `json:"portraitVariant,omitempty"`
}

// Component is a validated structured component emitted alongside a turn.
type Component struct {
	Kind        ComponentKind `json:"kind"`
	Title       string        `json:"title,omitempty"`
	Content     string        `json:"content"`
	ReferenceID string        `json:"referenceId,omitempty"`
	Options     []string      `json:"options,omitempty"`
}

// SuggestedAction is a lightweight immediate action suggested by the director or NPC.
type SuggestedAction struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	AdvanceSlot bool   `json:"advanceSlot,omitempty"`
}

// PerformancePage is a slice of lines for paginated Galgame playback.
type PerformancePage struct {
	TurnID    string `json:"turnId"`
	PageIndex int    `json:"pageIndex"`
	Lines     []Line `json:"lines"`
}

// TurnRequest describes one player or system turn submission.
type TurnRequest struct {
	ID          string
	Action      ActionType
	ActorID     string
	Input       string
	TargetID    string
	ActionID    string
	SpotID      string
	AdvanceSlot bool
	MaxSpeakers int
}

// DirectorProposal is the parsed JSON output from the director model.
type DirectorProposal struct {
	Narration              string                          `json:"narration"`
	Speakers               []DirectorSpeaker               `json:"speakers"`
	EventIDs               []string                        `json:"eventIds"`
	HandBack               bool                            `json:"handBack"`
	Components             []rawComponentProposal          `json:"components"`
	Actions                []SceneAction                   `json:"actions"`
	Locations              []Location                      `json:"locations"`
	Relationships          []RelationshipChange            `json:"relationships"`
	NumberDeltas           map[string]int                  `json:"numberDeltas"`
	VariableChanges        map[string]string               `json:"variableChanges"`
	ProactiveMessages      []ProactiveMessageProposal      `json:"proactiveMessages"`
	BackgroundInteractions []BackgroundInteractionProposal `json:"backgroundInteractions"`
	CandidateFacts         []CandidateFactProposal         `json:"candidateFacts"`
	SuggestedActions       []SuggestedAction               `json:"suggestedActions"`
	PlannedEvents          []PlannedEventProposal          `json:"plannedEvents"`
	DisableActionIDs       []string                        `json:"disableActionIds"`
	EnableActionIDs        []string                        `json:"enableActionIds"`
	TimeLockEventIDs       []string                        `json:"timeLockEventIds"`
}

type rawComponentProposal struct {
	Component   string   `json:"component"`
	Kind        string   `json:"kind"`
	Title       string   `json:"title"`
	Text        string   `json:"text"`
	Content     string   `json:"content"`
	ReferenceID string   `json:"referenceId"`
	Options     []string `json:"options"`
}

// DirectorSpeaker specifies one character turn in the director's speaker order.
type DirectorSpeaker struct {
	ID           string   `json:"id"`
	TargetID     string   `json:"targetId,omitempty"`
	BasisFactIDs []string `json:"basisFactIds,omitempty"`
	IntentTag    string   `json:"intentTag,omitempty"`
	Text         string   `json:"text,omitempty"`
}

// ProactiveMessageProposal proposes an offscreen NPC phone contact without message body.
type ProactiveMessageProposal struct {
	SenderID     string   `json:"senderId"`
	BasisFactIDs []string `json:"basisFactIds,omitempty"`
	IntentTag    string   `json:"intentTag"`
}

// BackgroundInteractionProposal proposes an offscreen NPC-to-NPC event.
type BackgroundInteractionProposal struct {
	ParticipantIDs  []string `json:"participantIds"`
	LocationID      string   `json:"locationId"`
	Summary         string   `json:"summary"`
	Kind            string   `json:"kind,omitempty"`
	EvidenceFactIDs []string `json:"evidenceFactIds,omitempty"`
}

// CandidateFactProposal proposes a model-candidate fact for hard validation.
type CandidateFactProposal struct {
	ID             string   `json:"id,omitempty"`
	Type           string   `json:"type"`
	Summary        string   `json:"summary"`
	SubjectID      string   `json:"subjectId,omitempty"`
	TargetID       string   `json:"targetId,omitempty"`
	LocationID     string   `json:"locationId,omitempty"`
	Witnesses      []string `json:"witnesses,omitempty"`
	Visibility     string   `json:"visibility,omitempty"`
	IdempotencyKey string   `json:"idempotencyKey,omitempty"`
	ExpiresDay     *int     `json:"expiresDay,omitempty"`
}

// PlannedEventProposal allows the director to inject a lightweight immediate or deferred event.
type PlannedEventProposal struct {
	Title      string `json:"title"`
	Summary    string `json:"summary"`
	LocationID string `json:"locationId"`
	WhenLabel  string `json:"whenLabel"`
	TriggerNow bool   `json:"triggerNow"`
}

// SettlementResult captures the validated outcome of SettleTurn.
type SettlementResult struct {
	Narration              string                          `json:"narration,omitempty"`
	Speakers               []DirectorSpeaker               `json:"speakers,omitempty"`
	Components             []Component                     `json:"components,omitempty"`
	SuggestedActions       []SuggestedAction               `json:"suggestedActions,omitempty"`
	ProactiveMessages      []ProactiveMessageProposal      `json:"proactiveMessages,omitempty"`
	BackgroundInteractions []BackgroundInteractionProposal `json:"backgroundInteractions,omitempty"`
	ResolvedEventIDs       []string                        `json:"resolvedEventIds,omitempty"`
	TimeLockEventIDs       []string                        `json:"timeLockEventIds,omitempty"`
	AppliedRelationships   []RelationshipChange            `json:"appliedRelationships,omitempty"`
	AppliedNumberDeltas    map[string]int                  `json:"appliedNumberDeltas,omitempty"`
	AddedFacts             []WorldFact                     `json:"addedFacts,omitempty"`
	Changes                []string                        `json:"changes,omitempty"`
	RejectedReasons        []string                        `json:"rejectedReasons,omitempty"`
}

// NPCReply holds the parsed dialogue, optional portrait variant tag, and stripped selfState JSON.
type NPCReply struct {
	Text            string        `json:"text"`
	PortraitVariant string        `json:"portraitVariant,omitempty"`
	SelfState       *NPCSelfState `json:"selfState,omitempty"`
	Topic           *NPCTopicHint `json:"topic,omitempty"`
}

// NPCSelfState represents the optional trailing {"selfState":{...}} block emitted by an NPC.
type NPCSelfState struct {
	Mood             string               `json:"mood,omitempty"`
	StatusTags       []string             `json:"statusTags,omitempty"`
	DailyActivity    string               `json:"dailyActivity,omitempty"`
	IntentKind       string               `json:"intentKind,omitempty"`
	IntentTarget     string               `json:"intentTarget,omitempty"`
	IntentGoal       string               `json:"intentGoal,omitempty"`
	IntentConcern    string               `json:"intentConcern,omitempty"`
	IntentPriority   int                  `json:"intentPriority,omitempty"`
	IntentBasisFacts []string             `json:"intentBasisFactIds,omitempty"`
	TargetID         string               `json:"targetId,omitempty"`
	Impression       string               `json:"impression,omitempty"`
	Attitude         string               `json:"attitude,omitempty"`
	Expectation      string               `json:"expectation,omitempty"`
	Unresolved       string               `json:"unresolved,omitempty"`
	Relationships    []RelationshipChange `json:"relationships,omitempty"`
	SuggestedActions []SuggestedAction    `json:"suggestedActions,omitempty"`
}

// NPCTopicHint represents the optional trailing {"topic":{...}} metadata emitted by an NPC.
type NPCTopicHint struct {
	Ref     string `json:"ref,omitempty"`
	Act     string `json:"act,omitempty"`
	Outcome string `json:"outcome,omitempty"`
	NewInfo bool   `json:"newInfo,omitempty"`
}
