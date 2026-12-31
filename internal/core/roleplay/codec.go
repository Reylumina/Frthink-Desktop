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
	if header.FormatVersion >= ArchiveFormatV2 {
		return decodeArchiveV2(data)
	}
	return decodeArchiveV1(data)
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
	stateByID := make(map[string]World, len(raw.States))
	for _, st := range raw.States {
		if st.ID == "" {
			continue
		}
		var w World
		if st.Payload != "" {
			var err error
			w, err = decodeWorldFlex([]byte(st.Payload))
			if err != nil {
				return Archive{}, fmt.Errorf("%w: 演绎存档状态无效 %s", ErrCorruptedArchive, st.ID)
			}
		}
		w.Normalize()
		stateByID[st.ID] = w
	}

	out := Archive{
		FormatVersion: ArchiveFormatV2,
		ActiveID:      raw.ActiveID,
		Sessions:      make([]Session, 0, len(raw.Sessions)),
	}
	if raw.World != nil {
		out.World = CloneWorld(*raw.World)
	}
	for _, ss := range raw.Sessions {
		sess := Session{
			ID:                ss.ID,
			Title:             ss.Title,
			ParentID:          ss.ParentID,
			PlayerCharacterID: ss.PlayerCardID,
			Revision:          ss.Revision,
			PendingTransition: ss.PendingTransition,
			PlaybackTurnID:    ss.PlaybackTurnID,
			PlaybackOffset:    ss.PlaybackOffset,
			Turns:             make([]Turn, 0, len(ss.Turns)),
			CreatedAt:         ss.CreatedAt,
			UpdatedAt:         ss.UpdatedAt,
		}
		if sess.Title == "" {
			sess.Title = ss.PlayerName
		}
		if ss.WorldStateID != "" {
			w, ok := stateByID[ss.WorldStateID]
			if !ok {
				return Archive{}, fmt.Errorf("%w: 演绎存档缺少世界状态: %s", ErrCorruptedArchive, ss.WorldStateID)
			}
			sess.World = CloneWorld(w)
		}
		for _, st := range ss.Turns {
			turn := Turn{
				ID:                 st.ID,
				Action:             st.Action,
				ActorID:            st.ActorID,
				Input:              st.Input,
				Summary:            st.Summary,
				Narration:          st.Narration,
				Lines:              st.Lines,
				Components:         st.Components,
				SuggestedActions:   st.SuggestedActions,
				Changes:            st.Changes,
				Locked:             st.Locked,
				BeforeWorld:        st.BeforeWorld,
				ActiveVariantIndex: st.ActiveVariantIndex,
				CreatedAt:          st.CreatedAt,
			}
			if turn.BeforeWorld == nil && st.BeforeStateID != "" {
				w, ok := stateByID[st.BeforeStateID]
				if !ok {
					return Archive{}, fmt.Errorf("%w: 演绎存档回合前置状态缺失: %s", ErrCorruptedArchive, st.BeforeStateID)
				}
				cloned := CloneWorld(w)
				turn.BeforeWorld = &cloned
			}
			if turn.Action == "" {
				turn.Action = ActionLegacy
			}
			if turn.ActorID == "" {
				turn.ActorID = st.SpeakerID
			}
			if turn.Narration == "" {
				turn.Narration = st.Reply
			}
			if len(turn.Lines) == 0 && len(st.Performance) > 0 {
				turn.Lines = st.Performance
			}
			if len(st.Variants) > 0 {
				turn.Variants = make([]TurnVariant, 0, len(st.Variants))
				for _, sv := range st.Variants {
					v := TurnVariant{
						ID:               sv.ID,
						Narration:        sv.Narration,
						Lines:            sv.Lines,
						Components:       sv.Components,
						SuggestedActions: sv.SuggestedActions,
						AfterWorld:       sv.AfterWorld,
						CreatedAt:        sv.CreatedAt,
					}
					if v.Narration == "" {
						v.Narration = sv.Reply
					}
					if len(v.Lines) == 0 && len(sv.Performance) > 0 {
						v.Lines = sv.Performance
					}
					if v.AfterWorld == nil && sv.AfterStateID != "" {
						w, ok := stateByID[sv.AfterStateID]
						if !ok {
							return Archive{}, fmt.Errorf("%w: 演绎存档变体状态缺失: %s", ErrCorruptedArchive, sv.AfterStateID)
						}
						cloned := CloneWorld(w)
						v.AfterWorld = &cloned
					}
					turn.Variants = append(turn.Variants, v)
				}
			}
			sess.Turns = append(sess.Turns, turn)
		}
		out.Sessions = append(out.Sessions, sess)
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
		worldID := "world:" + s.ID
		payload, err := json.Marshal(s.World)
		if err != nil {
			return nil, err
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
				bid := "before:" + s.ID + ":" + t.ID
				bp, err := json.Marshal(t.BeforeWorld)
				if err != nil {
					return nil, err
				}
				raw.States = append(raw.States, storedStateV2{ID: bid, Payload: string(bp)})
				st.BeforeStateID = bid
			}
			for _, v := range t.Variants {
				sv := storedVariantV2{
					ID:               v.ID,
					Narration:        v.Narration,
					Lines:            v.Lines,
					Components:       v.Components,
					SuggestedActions: v.SuggestedActions,
					CreatedAt:        v.CreatedAt,
				}
				if v.AfterWorld != nil {
					vid := "var:" + s.ID + ":" + v.ID
					vp, err := json.Marshal(v.AfterWorld)
					if err != nil {
						return nil, err
					}
					raw.States = append(raw.States, storedStateV2{ID: vid, Payload: string(vp)})
					sv.AfterStateID = vid
				}
				st.Variants = append(st.Variants, sv)
			}
			ss.Turns = append(ss.Turns, st)
		}
		raw.Sessions = append(raw.Sessions, ss)
	}
	return json.Marshal(raw)
}

// EncodeArchiveAndroid exports an Android v0.8.405-compatible flat v1
// RoleplayArchive JSON payload where every World uses RoleplayWorldSurrogate
// object/map shapes for facts, numbers, variableValues, and mailbox.
func EncodeArchiveAndroid(a Archive) ([]byte, error) {
	a.Normalize()
	a.FormatVersion = ArchiveFormatV1
	raw, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, err
	}
	if wm, ok := obj["world"].(map[string]any); ok {
		rewriteWorldAndroid(wm, a.World)
	}
	sessions, _ := obj["sessions"].([]any)
	for i := range min(len(a.Sessions), len(sessions)) {
		sm, _ := sessions[i].(map[string]any)
		if sm == nil {
			continue
		}
		if wm, ok := sm["world"].(map[string]any); ok {
			rewriteWorldAndroid(wm, a.Sessions[i].World)
		}
		turns, _ := sm["turns"].([]any)
		for j := range min(len(a.Sessions[i].Turns), len(turns)) {
			t := a.Sessions[i].Turns[j]
			tm, _ := turns[j].(map[string]any)
			if tm == nil {
				continue
			}
			if wm, ok := tm["beforeWorld"].(map[string]any); ok && t.BeforeWorld != nil {
				rewriteWorldAndroid(wm, *t.BeforeWorld)
			}
			vars, _ := tm["variants"].([]any)
			for k := range min(len(t.Variants), len(vars)) {
				if vm, ok := vars[k].(map[string]any); ok && t.Variants[k].AfterWorld != nil {
					if wm, ok := vm["afterWorld"].(map[string]any); ok {
						rewriteWorldAndroid(wm, *t.Variants[k].AfterWorld)
					}
				}
			}
		}
	}
	return json.Marshal(obj)
}

func rewriteWorldAndroid(obj map[string]any, w World) {
	w.Normalize()
	facts, nums, varVals := make(map[string]string, len(w.Facts)), make(map[string]int, len(w.Numbers)), make(map[string]string, len(w.Variables))
	for _, f := range w.Facts {
		if f.ID != "" {
			facts[f.ID] = f.Summary
		}
	}
	for _, n := range w.Numbers {
		if n.ID != "" {
			nums[n.ID] = n.Value
		}
	}
	for _, v := range w.Variables {
		if v.ID != "" {
			varVals[v.ID] = v.Value
		}
	}
	obj["facts"], obj["numbers"], obj["variableValues"] = facts, nums, varVals
	obj["mailbox"] = struct {
		Messages []PhoneMessage `json:"messages"`
	}{Messages: w.Mailbox}
}

// UnmarshalJSON decodes both Desktop JSON arrays and Android v0.8.405
// RoleplayWorldSurrogate object/map shapes for facts, numbers, variableValues,
// and mailbox.
func (w *World) UnmarshalJSON(data []byte) error {
	decoded, err := decodeWorldFlex(data)
	if err != nil {
		return err
	}
	*w = decoded
	return nil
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

	if raw := strings.TrimSpace(string(flex.Facts)); raw != "" && raw != "null" {
		switch raw[0] {
		case '[':
			if err := json.Unmarshal(flex.Facts, &w.Facts); err != nil {
				return World{}, err
			}
		case '{':
			var factMap map[string]string
			if err := json.Unmarshal(flex.Facts, &factMap); err != nil {
				return World{}, err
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
	}

	if raw := strings.TrimSpace(string(flex.Numbers)); raw != "" && raw != "null" {
		switch raw[0] {
		case '[':
			if err := json.Unmarshal(flex.Numbers, &w.Numbers); err != nil {
				return World{}, err
			}
		case '{':
			var numMap map[string]int
			if err := json.Unmarshal(flex.Numbers, &numMap); err != nil {
				return World{}, err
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
	}

	if len(flex.VariableValues) > 0 {
		keys := slices.Sorted(maps.Keys(flex.VariableValues))
		for _, id := range keys {
			val := flex.VariableValues[id]
			if idx := slices.IndexFunc(w.Variables, func(v SceneVariable) bool { return v.ID == id }); idx >= 0 {
				w.Variables[idx].Value = val
			} else {
				w.Variables = append(w.Variables, SceneVariable{
					ID:      id,
					Name:    id,
					Value:   val,
					Initial: val,
				})
			}
		}
	}

	if raw := strings.TrimSpace(string(flex.Mailbox)); raw != "" && raw != "null" {
		switch raw[0] {
		case '[':
			if err := json.Unmarshal(flex.Mailbox, &w.Mailbox); err != nil {
				return World{}, err
			}
		case '{':
			var box struct {
				Messages []PhoneMessage `json:"messages"`
			}
			if err := json.Unmarshal(flex.Mailbox, &box); err != nil {
				return World{}, err
			}
			w.Mailbox = box.Messages
		}
	}

	w.Normalize()
	return w, nil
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
	if w.Clock.Year <= 0 {
		w.Clock.Year = 1
	}
	if w.Clock.Month <= 0 {
		w.Clock.Month = 4
	}
	if w.Clock.Day <= 0 {
		w.Clock.Day = 1
	}
	if w.Clock.Slot == "" {
		w.Clock.Slot = SlotMorning
	}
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
	out.Locations = slices.Clone(src.Locations)
	for i := range out.Locations {
		out.Locations[i].HidingSpots = slices.Clone(src.Locations[i].HidingSpots)
		out.Locations[i].Facilities = slices.Clone(src.Locations[i].Facilities)
		out.Locations[i].Actions = slices.Clone(src.Locations[i].Actions)
		for j := range out.Locations[i].Actions {
			out.Locations[i].Actions[j].Requires = maps.Clone(src.Locations[i].Actions[j].Requires)
			out.Locations[i].Actions[j].Effects = maps.Clone(src.Locations[i].Actions[j].Effects)
			out.Locations[i].Actions[j].NumberDeltas = maps.Clone(src.Locations[i].Actions[j].NumberDeltas)
		}
	}
	out.Routes = slices.Clone(src.Routes)
	out.CharacterStates = maps.Clone(src.CharacterStates)
	for k, cs := range out.CharacterStates {
		cs.StatusTags = slices.Clone(cs.StatusTags)
		cs.KnownFactIDs = slices.Clone(cs.KnownFactIDs)
		cs.RefutedFactIDs = slices.Clone(cs.RefutedFactIDs)
		out.CharacterStates[k] = cs
	}
	out.Facts = slices.Clone(src.Facts)
	for i := range out.Facts {
		out.Facts[i].Witnesses = slices.Clone(src.Facts[i].Witnesses)
		out.Facts[i].EvidenceFactIDs = slices.Clone(src.Facts[i].EvidenceFactIDs)
		if src.Facts[i].ExpiresDay != nil {
			out.Facts[i].ExpiresDay = new(*src.Facts[i].ExpiresDay)
		}
	}
	out.Relationships.Dimensions = slices.Clone(src.Relationships.Dimensions)
	for i := range out.Relationships.Dimensions {
		out.Relationships.Dimensions[i].Levels = slices.Clone(src.Relationships.Dimensions[i].Levels)
	}
	out.Relationships.Edges = slices.Clone(src.Relationships.Edges)
	for i := range out.Relationships.Edges {
		out.Relationships.Edges[i].Values = maps.Clone(src.Relationships.Edges[i].Values)
		out.Relationships.Edges[i].SourceFactIDs = slices.Clone(src.Relationships.Edges[i].SourceFactIDs)
	}
	out.Numbers = slices.Clone(src.Numbers)
	for i := range out.Numbers {
		out.Numbers[i].BoundCharacterIDs = slices.Clone(src.Numbers[i].BoundCharacterIDs)
	}
	out.Variables = slices.Clone(src.Variables)
	for i := range out.Variables {
		out.Variables[i].Allowed = slices.Clone(src.Variables[i].Allowed)
	}
	out.GlobalActions = slices.Clone(src.GlobalActions)
	for i := range out.GlobalActions {
		out.GlobalActions[i].Requires = maps.Clone(src.GlobalActions[i].Requires)
		out.GlobalActions[i].Effects = maps.Clone(src.GlobalActions[i].Effects)
		out.GlobalActions[i].NumberDeltas = maps.Clone(src.GlobalActions[i].NumberDeltas)
	}
	out.PresetEvents = slices.Clone(src.PresetEvents)
	for i := range out.PresetEvents {
		out.PresetEvents[i].Requires = maps.Clone(src.PresetEvents[i].Requires)
		out.PresetEvents[i].Effects = maps.Clone(src.PresetEvents[i].Effects)
		out.PresetEvents[i].NumberDeltas = maps.Clone(src.PresetEvents[i].NumberDeltas)
		out.PresetEvents[i].Slots = slices.Clone(src.PresetEvents[i].Slots)
	}
	out.Mailbox = slices.Clone(src.Mailbox)
	out.Moments = slices.Clone(src.Moments)
	for i := range out.Moments {
		out.Moments[i].LikedBy = slices.Clone(src.Moments[i].LikedBy)
		out.Moments[i].Comments = slices.Clone(src.Moments[i].Comments)
	}
	out.BackgroundRecords = slices.Clone(src.BackgroundRecords)
	for i := range out.BackgroundRecords {
		out.BackgroundRecords[i].ParticipantIDs = slices.Clone(src.BackgroundRecords[i].ParticipantIDs)
	}
	out.StoryArcs = slices.Clone(src.StoryArcs)
	for i := range out.StoryArcs {
		out.StoryArcs[i].Stages = slices.Clone(src.StoryArcs[i].Stages)
		for j := range out.StoryArcs[i].Stages {
			if src.StoryArcs[i].Stages[j].Condition != nil {
				cond := *src.StoryArcs[i].Stages[j].Condition
				if cond.MinValue != nil {
					cond.MinValue = new(*cond.MinValue)
				}
				out.StoryArcs[i].Stages[j].Condition = &cond
			}
		}
	}
	out.DialogueTopics = slices.Clone(src.DialogueTopics)
	out.ResolvedEventIDs = slices.Clone(src.ResolvedEventIDs)
	out.TimeLockEventIDs = slices.Clone(src.TimeLockEventIDs)
	out.Normalize()
	return out
}
