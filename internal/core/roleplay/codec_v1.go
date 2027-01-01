package roleplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
)

var (
	// ErrUnsupportedArchiveVersion identifies an unsupported archive format version.
	ErrUnsupportedArchiveVersion = errors.New("演绎存档版本不受支持")
	v1DefaultTimeline            = json.RawMessage(`{"version":1,"nodes":[],"states":[],"headNodeId":"","redoNodeIds":[],"pending":null,"appliedRequestIds":[],"checkpointInterval":8}`)
)

type archiveV1Wire struct {
	Sessions      []sessionV1Wire `json:"sessions"`
	ActiveID      *string         `json:"activeId"`
	ChapterDrafts json.RawMessage `json:"chapterDrafts"`
	FormatVersion int             `json:"formatVersion"`
}
type sessionV1Wire struct {
	ID                 string             `json:"id"`
	PlayerName         string             `json:"playerName"`
	PlayerCardID       *string            `json:"playerCardId"`
	World              worldV1Wire        `json:"world"`
	Turns              []turnV1Wire       `json:"turns"`
	ParentID           *string            `json:"parentId"`
	Revision           int64              `json:"revision"`
	Scene              json.RawMessage    `json:"scene"`
	Cast               json.RawMessage    `json:"cast"`
	PendingTransition  *PendingTransition `json:"pendingTransition"`
	PlaybackTurnID     *string            `json:"playbackTurnId"`
	PlaybackOffset     int                `json:"playbackOffset"`
	RequestID          string             `json:"requestId"`
	AppliedRequestIDs  []string           `json:"appliedRequestIds"`
	UnassignedActorIDs []string           `json:"unassignedActorIds"`
	Timeline           json.RawMessage    `json:"timeline"`
}
type turnV1Wire struct {
	ID                 string          `json:"id"`
	Input              string          `json:"input"`
	Reply              string          `json:"reply"`
	SpeakerID          *string         `json:"speakerId"`
	Before             worldV1Wire     `json:"before"`
	After              json.RawMessage `json:"after"`
	Changes            []string        `json:"changes"`
	Locked             bool            `json:"locked"`
	Summary            string          `json:"summary"`
	Performance        []Line          `json:"performance"`
	Event              json.RawMessage `json:"event"`
	RequestID          string          `json:"requestId"`
	PromptText         string          `json:"promptText"`
	Variants           []variantV1Wire `json:"variants"`
	ActiveVariantIndex int             `json:"activeVariantIndex"`
}
type variantV1Wire struct {
	ID          string          `json:"id"`
	Reply       string          `json:"reply"`
	SpeakerID   *string         `json:"speakerId"`
	After       worldV1Wire     `json:"after"`
	Performance []Line          `json:"performance"`
	Event       json.RawMessage `json:"event"`
}
type worldV1Wire struct {
	Clock                WorldClock                `json:"clock"`
	PlayerLocationID     string                    `json:"playerLocationId"`
	Locations            []Location                `json:"locations"`
	CharacterStates      map[string]CharacterState `json:"characterStates"`
	Facts                map[string]string         `json:"facts"`
	Clues                []string                  `json:"clues"`
	Background           []string                  `json:"background"`
	Lore                 map[string]string         `json:"lore"`
	WorldbookActivations json.RawMessage           `json:"worldbookActivations"`
	TimeAnchor           string                    `json:"timeAnchor"`
	TimeOrder            int64                     `json:"timeOrder"`
	Routes               []routeV1Wire             `json:"routes"`
	Script               json.RawMessage           `json:"script"`
	VariableValues       map[string]string         `json:"variableValues"`
	ResolvedEventIDs     []string                  `json:"resolvedEventIds"`
	Numbers              map[string]int            `json:"numbers"`
	Occurrences          json.RawMessage           `json:"occurrences"`
	Resources            json.RawMessage           `json:"resources"`
	Mailbox              mailboxV1Wire             `json:"mailbox"`
	Relationships        RelationshipGraph         `json:"relationships"`
	PlayerHiddenInSpotID *string                   `json:"playerHiddenInSpotId"`
	FactLedger           json.RawMessage           `json:"factLedger"`
	NextEventSeq         int64                     `json:"nextEventSeq"`
	StoryArcs            json.RawMessage           `json:"storyArcs"`
	NpcIntents           json.RawMessage           `json:"npcIntents"`
	SocialCooldowns      json.RawMessage           `json:"socialCooldowns"`
	DialogueTopics       json.RawMessage           `json:"dialogueTopics"`
	DialogueTurn         int                       `json:"dialogueTurn"`
	DialogueTopicSeq     int                       `json:"dialogueTopicSeq"`
	DynamicActions       json.RawMessage           `json:"dynamicActions"`
	Moments              []MomentPost              `json:"moments"`
}
type routeV1Wire struct {
	FromID   string `json:"fromId"`
	ToID     string `json:"toId"`
	SlotCost int    `json:"slotCost"`
}
type mailboxV1Wire struct {
	Messages []messageV1Wire `json:"messages"`
}
type messageV1Wire struct {
	ID        string `json:"id"`
	Sender    string `json:"sender"`
	Recipient string `json:"recipient"`
	Text      string `json:"text"`
	Time      string `json:"time"`
	Read      bool   `json:"read"`
}

func v1Ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func v1Val(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func v1Strings(s []string) []string {
	return append([]string{}, s...)
}

func mustJSON(v any) json.RawMessage {
	data, _ := json.Marshal(v)
	return data
}

func decodeAndroidArchiveV1(data []byte) (Archive, error) {
	var raw archiveV1Wire
	if err := json.Unmarshal(data, &raw); err != nil {
		return Archive{}, fmt.Errorf("%w: %v", ErrCorruptedArchive, err)
	}
	out := Archive{FormatVersion: ArchiveFormatV1, ActiveID: v1Val(raw.ActiveID), Sessions: make([]Session, 0, len(raw.Sessions))}
	for _, rs := range raw.Sessions {
		session, err := decodeAndroidSessionV1(rs)
		if err != nil {
			return Archive{}, err
		}
		out.Sessions = append(out.Sessions, session)
	}
	out.Normalize()
	return out, nil
}

func decodeAndroidSessionV1(rs sessionV1Wire) (Session, error) {
	world, err := decodeWorldV1(rs.World)
	if err != nil {
		return Session{}, err
	}
	session := Session{
		ID:                rs.ID,
		Title:             rs.PlayerName,
		ParentID:          v1Val(rs.ParentID),
		PlayerCharacterID: v1Val(rs.PlayerCardID),
		Revision:          rs.Revision,
		World:             world,
		PendingTransition: rs.PendingTransition,
		PlaybackTurnID:    v1Val(rs.PlaybackTurnID),
		PlaybackOffset:    rs.PlaybackOffset,
	}
	for _, rt := range rs.Turns {
		turn, err := decodeAndroidTurnV1(rt)
		if err != nil {
			return Session{}, err
		}
		session.Turns = append(session.Turns, turn)
	}
	return session, nil
}

func decodeAndroidTurnV1(rt turnV1Wire) (Turn, error) {
	before, err := decodeWorldV1(rt.Before)
	if err != nil {
		return Turn{}, err
	}
	turn := Turn{
		ID:                 rt.ID,
		Action:             ActionLegacy,
		Input:              rt.Input,
		Summary:            rt.Summary,
		Narration:          rt.Reply,
		Lines:              slices.Clone(rt.Performance),
		Changes:            v1Strings(rt.Changes),
		Locked:             rt.Locked,
		BeforeWorld:        &before,
		ActiveVariantIndex: rt.ActiveVariantIndex,
	}
	for _, rv := range rt.Variants {
		after, err := decodeWorldV1(rv.After)
		if err != nil {
			return Turn{}, err
		}
		turn.Variants = append(turn.Variants, TurnVariant{
			ID:         rv.ID,
			Narration:  rv.Reply,
			Lines:      slices.Clone(rv.Performance),
			AfterWorld: &after,
		})
	}
	return turn, nil
}

func decodeWorldV1(w worldV1Wire) (World, error) {
	out, err := decodeWorldFlex(mustJSON(w))
	if err != nil {
		return World{}, fmt.Errorf("%w: 演绎存档世界无效", ErrCorruptedArchive)
	}
	out.Routes = make([]Route, 0, len(w.Routes))
	for _, r := range w.Routes {
		out.Routes = append(out.Routes, Route{FromID: r.FromID, ToID: r.ToID, CostSlots: r.SlotCost})
	}
	return out, nil
}

func v1Lines(lines []Line) []Line {
	out := append([]Line{}, lines...)
	for i := range out {
		out[i].SpeakerName = ""
	}
	return out
}

func worldToV1(w World) worldV1Wire {
	w.Normalize()
	locations := make([]Location, len(w.Locations))
	copy(locations, w.Locations)
	for i := range locations {
		locations[i].HidingSpots = slices.Clone(w.Locations[i].HidingSpots)
		locations[i].Facilities = slices.Clone(w.Locations[i].Facilities)
		locations[i].Actions = slices.Clone(w.Locations[i].Actions)
		for j := range locations[i].Actions {
			locations[i].Actions[j].Disabled = false
			locations[i].Actions[j].DynamicSource = false
		}
	}
	facts, numbers, variables := map[string]string{}, map[string]int{}, map[string]string{}
	for _, f := range w.Facts {
		facts[f.ID] = f.Summary
	}
	for _, n := range w.Numbers {
		numbers[n.ID] = n.Value
	}
	for _, v := range w.Variables {
		variables[v.ID] = v.Value
	}
	routes := make([]routeV1Wire, 0, len(w.Routes))
	for _, r := range w.Routes {
		routes = append(routes, routeV1Wire{FromID: r.FromID, ToID: r.ToID, SlotCost: r.CostSlots})
	}
	messages := make([]messageV1Wire, 0, len(w.Mailbox))
	for _, m := range w.Mailbox {
		messages = append(messages, messageV1Wire{ID: m.ID, Sender: m.Sender, Recipient: m.Recipient, Text: m.Text, Time: m.Time, Read: m.Read})
	}
	return worldV1Wire{
		Clock: w.Clock, PlayerLocationID: w.PlayerLocationID, Locations: locations,
		CharacterStates: maps.Clone(w.CharacterStates), Facts: facts, Clues: []string{}, Background: []string{},
		Lore: map[string]string{}, WorldbookActivations: json.RawMessage(`{}`), TimeAnchor: w.Clock.Label(),
		Routes: routes, Script: json.RawMessage(`{}`), VariableValues: variables, ResolvedEventIDs: v1Strings(w.ResolvedEventIDs),
		Numbers: numbers, Occurrences: json.RawMessage(`[]`), Resources: json.RawMessage(`{}`),
		Mailbox: mailboxV1Wire{Messages: messages}, Relationships: w.Relationships, PlayerHiddenInSpotID: v1Ptr(w.PlayerHiddenInSpotID),
		FactLedger: json.RawMessage(`[]`), NextEventSeq: 1, StoryArcs: json.RawMessage(`[]`), NpcIntents: json.RawMessage(`[]`),
		SocialCooldowns: json.RawMessage(`{}`), DialogueTopics: json.RawMessage(`[]`), DynamicActions: json.RawMessage(`[]`), Moments: slices.Clone(w.Moments),
	}
}

func v1After(s Session, idx int, t Turn, before World) json.RawMessage {
	if t.ActiveVariantIndex >= 0 && t.ActiveVariantIndex < len(t.Variants) && t.Variants[t.ActiveVariantIndex].AfterWorld != nil {
		return mustJSON(worldToV1(*t.Variants[t.ActiveVariantIndex].AfterWorld))
	}
	for _, v := range t.Variants {
		if v.AfterWorld != nil {
			return mustJSON(worldToV1(*v.AfterWorld))
		}
	}
	if idx+1 < len(s.Turns) && s.Turns[idx+1].BeforeWorld != nil {
		return mustJSON(worldToV1(*s.Turns[idx+1].BeforeWorld))
	}
	if idx == len(s.Turns)-1 {
		return mustJSON(worldToV1(s.World))
	}
	return mustJSON(worldToV1(before))
}

// EncodeArchiveAndroidV1 projects the domain archive to Android v1 JSON.
func EncodeArchiveAndroidV1(a Archive) ([]byte, error) {
	wire := archiveV1Wire{Sessions: make([]sessionV1Wire, 0, len(a.Sessions)), ActiveID: v1Ptr(a.ActiveID), ChapterDrafts: json.RawMessage(`[]`), FormatVersion: ArchiveFormatV1}
	for _, s := range a.Sessions {
		var pending *PendingTransition
		if s.PendingTransition != nil {
			pending = &PendingTransition{Time: s.PendingTransition.Time, DestinationID: s.PendingTransition.DestinationID}
		}
		sw := sessionV1Wire{ID: s.ID, PlayerName: s.Title, PlayerCardID: v1Ptr(s.PlayerCharacterID), World: worldToV1(s.World), Turns: make([]turnV1Wire, 0, len(s.Turns)), ParentID: v1Ptr(s.ParentID), Revision: s.Revision, PendingTransition: pending, PlaybackTurnID: v1Ptr(s.PlaybackTurnID), PlaybackOffset: s.PlaybackOffset, AppliedRequestIDs: []string{}, UnassignedActorIDs: []string{}, Timeline: v1DefaultTimeline}
		for i, t := range s.Turns {
			before := s.World
			if t.BeforeWorld != nil {
				before = *t.BeforeWorld
			}
			after := v1After(s, i, t, before)
			tw := turnV1Wire{ID: t.ID, Input: t.Input, Reply: t.Narration, Before: worldToV1(before), After: after, Changes: v1Strings(t.Changes), Locked: t.Locked, Summary: t.Summary, Performance: v1Lines(t.Lines), Event: json.RawMessage(`null`), Variants: make([]variantV1Wire, 0, len(t.Variants)), ActiveVariantIndex: t.ActiveVariantIndex}
			for _, v := range t.Variants {
				afterWorld := s.World
				if v.AfterWorld != nil {
					afterWorld = *v.AfterWorld
				}
				tw.Variants = append(tw.Variants, variantV1Wire{ID: v.ID, Reply: v.Narration, After: worldToV1(afterWorld), Performance: v1Lines(v.Lines), Event: json.RawMessage(`null`)})
			}
			sw.Turns = append(sw.Turns, tw)
		}
		wire.Sessions = append(wire.Sessions, sw)
	}
	return json.Marshal(wire)
}
