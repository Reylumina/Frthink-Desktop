package roleplay

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"frthink/internal/core/models"
)

// Stored v2 wire structs matching spec/05-roleplay.md §6.2.
type storedArchiveV2 struct {
	FormatVersion int               `json:"formatVersion"`
	ActiveID      string            `json:"activeId,omitempty"`
	Sessions      []storedSessionV2 `json:"sessions"`
	States        []storedStateV2   `json:"states"`
	World         *World            `json:"world,omitempty"`
}

type storedSessionV2 struct {
	ID                string             `json:"id"`
	Title             string             `json:"title,omitempty"`
	PlayerName        string             `json:"playerName,omitempty"`
	PlayerCardID      string             `json:"playerCardId,omitempty"`
	ParentID          string             `json:"parentId,omitempty"`
	Revision          int64              `json:"revision"`
	WorldStateID      string             `json:"worldStateId,omitempty"`
	PendingTransition *PendingTransition `json:"pendingTransition,omitempty"`
	PlaybackTurnID    string             `json:"playbackTurnId,omitempty"`
	PlaybackOffset    int                `json:"playbackOffset,omitempty"`
	Turns             []storedTurnV2     `json:"turns"`
	CreatedAt         models.Date        `json:"createdAt"`
	UpdatedAt         models.Date        `json:"updatedAt"`
}
type storedStateV2 struct {
	ID      string `json:"id"`
	Payload string `json:"payload"`
}
type storedTurnV2 struct {
	ID                 string            `json:"id"`
	Action             ActionType        `json:"action,omitempty"`
	ActorID            string            `json:"actorId,omitempty"`
	SpeakerID          string            `json:"speakerId,omitempty"`
	Input              string            `json:"input"`
	Reply              string            `json:"reply,omitempty"`
	Narration          string            `json:"narration,omitempty"`
	Summary            string            `json:"summary,omitempty"`
	Lines              []Line            `json:"lines,omitempty"`
	Performance        []Line            `json:"performance,omitempty"`
	Components         []Component       `json:"components,omitempty"`
	SuggestedActions   []SuggestedAction `json:"suggestedActions,omitempty"`
	Changes            []string          `json:"changes,omitempty"`
	Locked             bool              `json:"locked,omitempty"`
	BeforeStateID      string            `json:"beforeStateId,omitempty"`
	BeforeWorld        *World            `json:"beforeWorld,omitempty"`
	Variants           []storedVariantV2 `json:"variants,omitempty"`
	ActiveVariantIndex int               `json:"activeVariantIndex,omitempty"`
	CreatedAt          models.Date       `json:"createdAt"`
}

type storedVariantV2 struct {
	ID               string            `json:"id"`
	Narration        string            `json:"narration,omitempty"`
	Reply            string            `json:"reply,omitempty"`
	Lines            []Line            `json:"lines,omitempty"`
	Performance      []Line            `json:"performance,omitempty"`
	Components       []Component       `json:"components,omitempty"`
	SuggestedActions []SuggestedAction `json:"suggestedActions,omitempty"`
	AfterStateID     string            `json:"afterStateId,omitempty"`
	AfterWorld       *World            `json:"afterWorld,omitempty"`
	CreatedAt        models.Date       `json:"createdAt"`
}

// DecodeArchive parses both Android v1 RoleplayArchive and v2 StoredRoleplayArchive payloads.
func DecodeArchive(data []byte) (Archive, error) {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed[0] != '{' {
		return Archive{}, ErrCorruptedArchive
	}
	var header struct {
		FormatVersion int `json:"formatVersion"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return Archive{}, fmt.Errorf("%w: %v", ErrCorruptedArchive, err)
	}
	version := header.FormatVersion
	if version == 0 {
		version = ArchiveFormatV1
	}
	if version < ArchiveFormatV1 || version > ArchiveFormatV2 {
		return Archive{}, fmt.Errorf("%w: %d", ErrUnsupportedArchiveVersion, version)
	}
	if version == ArchiveFormatV2 {
		return decodeArchiveV2(data)
	}
	var legacy struct {
		World json.RawMessage `json:"world"`
	}
	if err := json.Unmarshal(data, &legacy); err != nil {
		return Archive{}, fmt.Errorf("%w: %v", ErrCorruptedArchive, err)
	}
	if w := strings.TrimSpace(string(legacy.World)); w != "" && w != "null" {
		return decodeArchiveV1(data)
	}
	return decodeAndroidArchiveV1(data)
}

func decodeArchiveV1(data []byte) (Archive, error) {
	var a Archive
	if err := json.Unmarshal(data, &a); err != nil {
		return Archive{}, fmt.Errorf("%w: %v", ErrCorruptedArchive, err)
	}
	if a.FormatVersion == 0 {
		a.FormatVersion = ArchiveFormatV1
	}
	a.Normalize()
	return a, nil
}

func decodeArchiveV2(data []byte) (Archive, error) {
	var raw storedArchiveV2
	if err := json.Unmarshal(data, &raw); err != nil {
		return Archive{}, fmt.Errorf("%w: %v", ErrCorruptedArchive, err)
	}
	stateByID, err := decodeArchiveV2States(raw.States)
	if err != nil {
		return Archive{}, err
	}

	out := Archive{
		FormatVersion: ArchiveFormatV2,
		ActiveID:      raw.ActiveID,
		Sessions:      make([]Session, 0, len(raw.Sessions)),
	}
	if raw.World != nil {
		out.World = CloneWorld(*raw.World)
	}
	for _, storedSession := range raw.Sessions {
		session, err := decodeArchiveV2Session(storedSession, stateByID)
		if err != nil {
			return Archive{}, err
		}
		out.Sessions = append(out.Sessions, session)
	}
	out.Normalize()
	return out, nil
}

// EncodeArchive serializes an Archive in the desktop v1 flat wire format (or preserves v2).
func EncodeArchive(a Archive) ([]byte, error) {
	a.Normalize()
	if a.FormatVersion == 0 {
		a.FormatVersion = ArchiveFormatV1
	}
	if a.FormatVersion >= ArchiveFormatV2 {
		return encodeArchiveV2(a)
	}
	return json.Marshal(a)
}

func encodeArchiveV2(a Archive) ([]byte, error) {
	raw := storedArchiveV2{
		FormatVersion: ArchiveFormatV2,
		ActiveID:      a.ActiveID,
		Sessions:      make([]storedSessionV2, 0, len(a.Sessions)),
		States:        []storedStateV2{},
	}
	wCopy := CloneWorld(a.World)
	raw.World = &wCopy

	for _, s := range a.Sessions {
		ss, err := encodeArchiveV2Session(&raw, s)
		if err != nil {
			return nil, err
		}
		raw.Sessions = append(raw.Sessions, ss)
	}
	return json.Marshal(raw)
}

func encodeArchiveV2Session(raw *storedArchiveV2, s Session) (storedSessionV2, error) {
	worldID := "world:" + s.ID
	payload, err := json.Marshal(s.World)
	if err != nil {
		return storedSessionV2{}, err
	}
	raw.States = append(raw.States, storedStateV2{ID: worldID, Payload: string(payload)})
	ss := storedSessionV2{
		ID:                s.ID,
		Title:             s.Title,
		PlayerCardID:      s.PlayerCharacterID,
		ParentID:          s.ParentID,
		Revision:          s.Revision,
		WorldStateID:      worldID,
		PendingTransition: s.PendingTransition,
		PlaybackTurnID:    s.PlaybackTurnID,
		PlaybackOffset:    s.PlaybackOffset,
		Turns:             make([]storedTurnV2, 0, len(s.Turns)),
		CreatedAt:         s.CreatedAt,
		UpdatedAt:         s.UpdatedAt,
	}
	for _, t := range s.Turns {
		st, err := encodeArchiveV2Turn(raw, s.ID, t)
		if err != nil {
			return storedSessionV2{}, err
		}
		ss.Turns = append(ss.Turns, st)
	}
	return ss, nil
}

func encodeArchiveV2Turn(raw *storedArchiveV2, sessionID string, t Turn) (storedTurnV2, error) {
	st := storedTurnV2{
		ID:                 t.ID,
		Action:             t.Action,
		ActorID:            t.ActorID,
		Input:              t.Input,
		Summary:            t.Summary,
		Narration:          t.Narration,
		Lines:              t.Lines,
		Components:         t.Components,
		SuggestedActions:   t.SuggestedActions,
		Changes:            t.Changes,
		Locked:             t.Locked,
		ActiveVariantIndex: t.ActiveVariantIndex,
		CreatedAt:          t.CreatedAt,
	}
	if t.BeforeWorld != nil {
		beforeID := "before:" + sessionID + ":" + t.ID
		beforePayload, err := json.Marshal(t.BeforeWorld)
		if err != nil {
			return storedTurnV2{}, err
		}
		raw.States = append(raw.States, storedStateV2{ID: beforeID, Payload: string(beforePayload)})
		st.BeforeStateID = beforeID
	}
	for _, v := range t.Variants {
		sv, err := encodeArchiveV2Variant(raw, sessionID, v)
		if err != nil {
			return storedTurnV2{}, err
		}
		st.Variants = append(st.Variants, sv)
	}
	return st, nil
}

func encodeArchiveV2Variant(raw *storedArchiveV2, sessionID string, v TurnVariant) (storedVariantV2, error) {
	sv := storedVariantV2{
		ID:               v.ID,
		Narration:        v.Narration,
		Lines:            v.Lines,
		Components:       v.Components,
		SuggestedActions: v.SuggestedActions,
		CreatedAt:        v.CreatedAt,
	}
	if v.AfterWorld != nil {
		afterID := "var:" + sessionID + ":" + v.ID
		afterPayload, err := json.Marshal(v.AfterWorld)
		if err != nil {
			return storedVariantV2{}, err
		}
		raw.States = append(raw.States, storedStateV2{ID: afterID, Payload: string(afterPayload)})
		sv.AfterStateID = afterID
	}
	return sv, nil
}

// decodeWorldFlex decodes either Desktop World JSON or Android v0.8.405
// RoleplayWorldSurrogate JSON without affecting World's standard MarshalJSON output.
func decodeWorldFlex(data []byte) (World, error) {
	type worldRaw World
	var flex struct {
		worldRaw
		Facts          json.RawMessage   `json:"facts"`
		Numbers        json.RawMessage   `json:"numbers"`
		VariableValues map[string]string `json:"variableValues"`
		Mailbox        json.RawMessage   `json:"mailbox"`
	}
	if err := json.Unmarshal(data, &flex); err != nil {
		return World{}, err
	}
	w := World(flex.worldRaw)

	if err := applyFlexFacts(&w, flex.Facts); err != nil {
		return World{}, err
	}
	if err := applyFlexNumbers(&w, flex.Numbers); err != nil {
		return World{}, err
	}
	applyFlexVariables(&w, flex.VariableValues)
	if err := applyFlexMailbox(&w, flex.Mailbox); err != nil {
		return World{}, err
	}

	w.Normalize()
	return w, nil
}

func applyFlexFacts(w *World, raw json.RawMessage) error {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	switch trimmed[0] {
	case '[':
		return json.Unmarshal(raw, &w.Facts)
	case '{':
		var factMap map[string]string
		if err := json.Unmarshal(raw, &factMap); err != nil {
			return err
		}
		keys := slices.Sorted(maps.Keys(factMap))
		w.Facts = make([]WorldFact, 0, len(keys))
		for _, id := range keys {
			w.Facts = append(w.Facts, WorldFact{
				ID:         id,
				Type:       "fact",
				Summary:    factMap[id],
				Visibility: FactPublic,
				Authority:  FactLegacy,
				Status:     FactActive,
			})
		}
	}
	return nil
}

func applyFlexNumbers(w *World, raw json.RawMessage) error {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	switch trimmed[0] {
	case '[':
		return json.Unmarshal(raw, &w.Numbers)
	case '{':
		var numMap map[string]int
		if err := json.Unmarshal(raw, &numMap); err != nil {
			return err
		}
		keys := slices.Sorted(maps.Keys(numMap))
		w.Numbers = make([]SceneNumber, 0, len(keys))
		for _, id := range keys {
			val := numMap[id]
			w.Numbers = append(w.Numbers, SceneNumber{
				ID:      id,
				Name:    id,
				Value:   val,
				Initial: val,
			})
		}
	}
	return nil
}

func applyFlexVariables(w *World, values map[string]string) {
	if len(values) == 0 {
		return
	}
	keys := slices.Sorted(maps.Keys(values))
	for _, id := range keys {
		val := values[id]
		if idx := slices.IndexFunc(w.Variables, func(v SceneVariable) bool { return v.ID == id }); idx >= 0 {
			w.Variables[idx].Value = val
			continue
		}
		w.Variables = append(w.Variables, SceneVariable{
			ID:      id,
			Name:    id,
			Value:   val,
			Initial: val,
		})
	}
}

func applyFlexMailbox(w *World, raw json.RawMessage) error {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	switch trimmed[0] {
	case '[':
		return json.Unmarshal(raw, &w.Mailbox)
	case '{':
		var box struct {
			Messages []PhoneMessage `json:"messages"`
		}
		if err := json.Unmarshal(raw, &box); err != nil {
			return err
		}
		w.Mailbox = box.Messages
	}
	return nil
}

// Normalize ensures nil slices and maps are initialized on Archive and nested worlds.
func (a *Archive) Normalize() {
	if a.Sessions == nil {
		a.Sessions = []Session{}
	}
	a.World.Normalize()
	for i := range a.Sessions {
		if a.Sessions[i].Turns == nil {
			a.Sessions[i].Turns = []Turn{}
		}
		a.Sessions[i].World.Normalize()
	}
}

// Normalize ensures nil slices/maps and default clock fields are initialized on World.
func (w *World) Normalize() {
	normalizeWorldClock(&w.Clock)
	normalizeWorldCoreCollections(w)
	normalizeWorldNarrativeCollections(w)
}

func normalizeWorldClock(clock *WorldClock) {
	if clock.Year <= 0 {
		clock.Year = 1
	}
	if clock.Month <= 0 {
		clock.Month = 4
	}
	if clock.Day <= 0 {
		clock.Day = 1
	}
	if clock.Slot == "" {
		clock.Slot = SlotMorning
	}
}

func normalizeWorldCoreCollections(w *World) {
	if w.Locations == nil {
		w.Locations = []Location{}
	}
	if w.Routes == nil {
		w.Routes = []Route{}
	}
	if w.CharacterStates == nil {
		w.CharacterStates = map[string]CharacterState{}
	}
	if w.Facts == nil {
		w.Facts = []WorldFact{}
	}
	if w.Relationships.Dimensions == nil {
		w.Relationships.Dimensions = []RelationshipDimension{}
	}
	if w.Relationships.Edges == nil {
		w.Relationships.Edges = []RelationshipEdge{}
	}
}

func normalizeWorldNarrativeCollections(w *World) {
	if w.Numbers == nil {
		w.Numbers = []SceneNumber{}
	}
	if w.Variables == nil {
		w.Variables = []SceneVariable{}
	}
	if w.GlobalActions == nil {
		w.GlobalActions = []SceneAction{}
	}
	if w.PresetEvents == nil {
		w.PresetEvents = []SceneEvent{}
	}
	if w.Mailbox == nil {
		w.Mailbox = []PhoneMessage{}
	}
	if w.Moments == nil {
		w.Moments = []MomentPost{}
	}
	if w.BackgroundRecords == nil {
		w.BackgroundRecords = []BackgroundRecord{}
	}
	if w.StoryArcs == nil {
		w.StoryArcs = []StoryArc{}
	}
	if w.DialogueTopics == nil {
		w.DialogueTopics = []DialogueTopic{}
	}
}

// CloneWorld deep-copies every mutable collection inside World.
func CloneWorld(src World) World {
	out := src
	out.Locations = cloneWorldLocations(src.Locations)
	out.Routes = slices.Clone(src.Routes)
	out.CharacterStates = cloneWorldCharacterStates(src.CharacterStates)
	out.Facts = cloneWorldFacts(src.Facts)
	out.Relationships = cloneWorldRelationships(src.Relationships)
	out.Numbers = cloneWorldNumbers(src.Numbers)
	out.Variables = cloneWorldVariables(src.Variables)
	out.GlobalActions = cloneWorldActions(src.GlobalActions)
	out.PresetEvents = cloneWorldPresetEvents(src.PresetEvents)
	out.Mailbox = slices.Clone(src.Mailbox)
	out.Moments = cloneWorldMoments(src.Moments)
	out.BackgroundRecords = cloneWorldBackgroundRecords(src.BackgroundRecords)
	out.StoryArcs = cloneWorldStoryArcs(src.StoryArcs)
	out.DialogueTopics = slices.Clone(src.DialogueTopics)
	out.ResolvedEventIDs = slices.Clone(src.ResolvedEventIDs)
	out.TimeLockEventIDs = slices.Clone(src.TimeLockEventIDs)
	out.Normalize()
	return out
}

func cloneWorldLocations(src []Location) []Location {
	out := slices.Clone(src)
	for i := range out {
		out[i].HidingSpots = slices.Clone(src[i].HidingSpots)
		out[i].Facilities = slices.Clone(src[i].Facilities)
		out[i].Actions = cloneWorldActions(src[i].Actions)
	}
	return out
}

func cloneWorldCharacterStates(src map[string]CharacterState) map[string]CharacterState {
	out := maps.Clone(src)
	for k, cs := range out {
		cs.StatusTags = slices.Clone(cs.StatusTags)
		cs.KnownFactIDs = slices.Clone(cs.KnownFactIDs)
		cs.RefutedFactIDs = slices.Clone(cs.RefutedFactIDs)
		out[k] = cs
	}
	return out
}

func cloneWorldFacts(src []WorldFact) []WorldFact {
	out := slices.Clone(src)
	for i := range out {
		out[i].Witnesses = slices.Clone(src[i].Witnesses)
		out[i].EvidenceFactIDs = slices.Clone(src[i].EvidenceFactIDs)
		if src[i].ExpiresDay != nil {
			out[i].ExpiresDay = new(*src[i].ExpiresDay)
		}
	}
	return out
}

func cloneWorldRelationships(src RelationshipGraph) RelationshipGraph {
	out := src
	out.Dimensions = slices.Clone(src.Dimensions)
	for i := range out.Dimensions {
		out.Dimensions[i].Levels = slices.Clone(src.Dimensions[i].Levels)
	}
	out.Edges = slices.Clone(src.Edges)
	for i := range out.Edges {
		out.Edges[i].Values = maps.Clone(src.Edges[i].Values)
		out.Edges[i].SourceFactIDs = slices.Clone(src.Edges[i].SourceFactIDs)
	}
	return out
}

func cloneWorldNumbers(src []SceneNumber) []SceneNumber {
	out := slices.Clone(src)
	for i := range out {
		out[i].BoundCharacterIDs = slices.Clone(src[i].BoundCharacterIDs)
	}
	return out
}

func cloneWorldVariables(src []SceneVariable) []SceneVariable {
	out := slices.Clone(src)
	for i := range out {
		out[i].Allowed = slices.Clone(src[i].Allowed)
	}
	return out
}

func cloneWorldActions(src []SceneAction) []SceneAction {
	out := slices.Clone(src)
	for i := range out {
		out[i].Requires = maps.Clone(src[i].Requires)
		out[i].Effects = maps.Clone(src[i].Effects)
		out[i].NumberDeltas = maps.Clone(src[i].NumberDeltas)
	}
	return out
}

func cloneWorldPresetEvents(src []SceneEvent) []SceneEvent {
	out := slices.Clone(src)
	for i := range out {
		out[i].Requires = maps.Clone(src[i].Requires)
		out[i].Effects = maps.Clone(src[i].Effects)
		out[i].NumberDeltas = maps.Clone(src[i].NumberDeltas)
		out[i].Slots = slices.Clone(src[i].Slots)
	}
	return out
}

func cloneWorldMoments(src []MomentPost) []MomentPost {
	out := slices.Clone(src)
	for i := range out {
		out[i].LikedBy = slices.Clone(src[i].LikedBy)
		out[i].Comments = slices.Clone(src[i].Comments)
	}
	return out
}

func cloneWorldBackgroundRecords(src []BackgroundRecord) []BackgroundRecord {
	out := slices.Clone(src)
	for i := range out {
		out[i].ParticipantIDs = slices.Clone(src[i].ParticipantIDs)
	}
	return out
}

func cloneWorldStoryArcs(src []StoryArc) []StoryArc {
	out := slices.Clone(src)
	for i := range out {
		out[i].Stages = slices.Clone(src[i].Stages)
		for j := range out[i].Stages {
			if src[i].Stages[j].Condition == nil {
				continue
			}
			condition := *src[i].Stages[j].Condition
			if condition.MinValue != nil {
				condition.MinValue = new(*condition.MinValue)
			}
			out[i].Stages[j].Condition = &condition
		}
	}
	return out
}
