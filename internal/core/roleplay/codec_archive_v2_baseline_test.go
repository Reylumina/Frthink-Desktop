package roleplay_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
)

type archiveV2Wire struct {
	FormatVersion int                    `json:"formatVersion"`
	ActiveID      string                 `json:"activeId,omitempty"`
	Sessions      []archiveV2SessionWire `json:"sessions"`
	States        []archiveV2StateWire   `json:"states"`
	World         *roleplay.World        `json:"world,omitempty"`
}

type archiveV2SessionWire struct {
	ID                string                      `json:"id"`
	Title             string                      `json:"title,omitempty"`
	PlayerName        string                      `json:"playerName,omitempty"`
	PlayerCardID      string                      `json:"playerCardId,omitempty"`
	ParentID          string                      `json:"parentId,omitempty"`
	Revision          int64                       `json:"revision"`
	WorldStateID      string                      `json:"worldStateId,omitempty"`
	PendingTransition *roleplay.PendingTransition `json:"pendingTransition,omitempty"`
	PlaybackTurnID    string                      `json:"playbackTurnId,omitempty"`
	PlaybackOffset    int                         `json:"playbackOffset,omitempty"`
	Turns             []archiveV2TurnWire         `json:"turns"`
	CreatedAt         models.Date                 `json:"createdAt"`
	UpdatedAt         models.Date                 `json:"updatedAt"`
}

type archiveV2StateWire struct {
	ID      string `json:"id"`
	Payload string `json:"payload"`
}

type archiveV2TurnWire struct {
	ID                 string                     `json:"id"`
	Action             roleplay.ActionType        `json:"action,omitempty"`
	ActorID            string                     `json:"actorId,omitempty"`
	SpeakerID          string                     `json:"speakerId,omitempty"`
	Input              string                     `json:"input"`
	Reply              string                     `json:"reply,omitempty"`
	Narration          string                     `json:"narration,omitempty"`
	Summary            string                     `json:"summary,omitempty"`
	Lines              []roleplay.Line            `json:"lines,omitempty"`
	Performance        []roleplay.Line            `json:"performance,omitempty"`
	Components         []roleplay.Component       `json:"components,omitempty"`
	SuggestedActions   []roleplay.SuggestedAction `json:"suggestedActions,omitempty"`
	Changes            []string                   `json:"changes,omitempty"`
	Locked             bool                       `json:"locked,omitempty"`
	BeforeStateID      string                     `json:"beforeStateId,omitempty"`
	BeforeWorld        *roleplay.World            `json:"beforeWorld,omitempty"`
	Variants           []archiveV2VariantWire     `json:"variants,omitempty"`
	ActiveVariantIndex int                        `json:"activeVariantIndex,omitempty"`
	CreatedAt          models.Date                `json:"createdAt"`
}

type archiveV2VariantWire struct {
	ID               string                     `json:"id"`
	Narration        string                     `json:"narration,omitempty"`
	Reply            string                     `json:"reply,omitempty"`
	Lines            []roleplay.Line            `json:"lines,omitempty"`
	Performance      []roleplay.Line            `json:"performance,omitempty"`
	Components       []roleplay.Component       `json:"components,omitempty"`
	SuggestedActions []roleplay.SuggestedAction `json:"suggestedActions,omitempty"`
	AfterStateID     string                     `json:"afterStateId,omitempty"`
	AfterWorld       *roleplay.World            `json:"afterWorld,omitempty"`
	CreatedAt        models.Date                `json:"createdAt"`
}

type archiveV2Check struct {
	name string
	got  any
	want any
}

func TestDecodeArchiveV2Baseline(t *testing.T) {
	t.Run("empty state id skipped", testArchiveV2EmptyStateIDSkipped)
	t.Run("duplicate state id overrides", testArchiveV2DuplicateStateOverride)
	t.Run("empty state payload normalizes", testArchiveV2EmptyStatePayload)
	t.Run("invalid state payload error", testArchiveV2InvalidStatePayload)
	t.Run("raw world mapped and isolated", testArchiveV2RawWorldClone)
	t.Run("session field mapping", testArchiveV2SessionMapping)
	t.Run("session title fallback", testArchiveV2SessionTitleFallback)
	t.Run("session world state cloned", testArchiveV2SessionWorldClone)
	t.Run("missing session world state error", testArchiveV2MissingSessionState)
	t.Run("turn field mapping and before world preference", testArchiveV2TurnMapping)
	t.Run("turn legacy fallbacks", testArchiveV2TurnFallbacks)
	t.Run("before state resolved and cloned", testArchiveV2BeforeStateResolution)
	t.Run("missing before state error", testArchiveV2MissingBeforeState)
	t.Run("variant field mapping and fallbacks", testArchiveV2VariantMappingAndFallbacks)
	t.Run("variant after state cloned", testArchiveV2AfterStateClone)
	t.Run("missing after state error", testArchiveV2MissingAfterState)
	t.Run("world isolation", testArchiveV2WorldIsolation)
}

func testArchiveV2WorldIsolation(t *testing.T) {
	topWorld := archiveV2World("shared")
	stateWorld := archiveV2World("shared")
	turnWire := func(id string) archiveV2TurnWire {
		return archiveV2TurnWire{
			ID:            id,
			BeforeStateID: "shared",
			Variants: []archiveV2VariantWire{{
				ID:           "variant-" + id,
				AfterStateID: "shared",
			}},
		}
	}
	decoded := archiveV2Decode(t, archiveV2Wire{
		FormatVersion: roleplay.ArchiveFormatV2,
		World:         &topWorld,
		States: []archiveV2StateWire{{
			ID:      "shared",
			Payload: archiveV2WorldJSON(t, stateWorld),
		}},
		Sessions: []archiveV2SessionWire{
			{ID: "session-1", WorldStateID: "shared", Turns: []archiveV2TurnWire{turnWire("turn-1")}},
			{ID: "session-2", WorldStateID: "shared", Turns: []archiveV2TurnWire{turnWire("turn-2")}},
		},
	})
	archiveV2AssertSharedWorldIsolation(t, decoded)
}

func testArchiveV2EmptyStateIDSkipped(t *testing.T) {
	t.Helper()
	validWorld := archiveV2World("valid")
	decoded := archiveV2DecodeParts(t,
		[]archiveV2SessionWire{{ID: "session", WorldStateID: "valid"}},
		[]archiveV2StateWire{
			{ID: "", Payload: "{"},
			{ID: "valid", Payload: archiveV2WorldJSON(t, validWorld)},
		},
	)
	archiveV2RequireEqual(t, "sessions count", len(decoded.Sessions), 1)
	archiveV2AssertWorldMarker(t, decoded.Sessions[0].World, "valid")
}

func testArchiveV2DuplicateStateOverride(t *testing.T) {
	t.Helper()
	firstWorld := archiveV2World("first")
	secondWorld := archiveV2World("second")
	decoded := archiveV2DecodeParts(t,
		[]archiveV2SessionWire{{ID: "session", WorldStateID: "duplicate"}},
		[]archiveV2StateWire{
			{ID: "duplicate", Payload: archiveV2WorldJSON(t, firstWorld)},
			{ID: "duplicate", Payload: archiveV2WorldJSON(t, secondWorld)},
		},
	)
	archiveV2AssertWorldMarker(t, decoded.Sessions[0].World, "second")
}

func testArchiveV2EmptyStatePayload(t *testing.T) {
	t.Helper()
	decoded := archiveV2DecodeParts(t,
		[]archiveV2SessionWire{{ID: "session", WorldStateID: "empty"}},
		[]archiveV2StateWire{{ID: "empty", Payload: ""}},
	)
	world := decoded.Sessions[0].World
	archiveV2RequireEqual(t, "clock", world.Clock, roleplay.WorldClock{Year: 1, Month: 4, Day: 1, Slot: roleplay.SlotMorning})
	archiveV2RequireEqual(t, "locations initialized", world.Locations == nil, false)
	archiveV2RequireEqual(t, "character states initialized", world.CharacterStates == nil, false)
	archiveV2RequireEqual(t, "facts initialized", world.Facts == nil, false)
	archiveV2RequireEqual(t, "story arcs initialized", world.StoryArcs == nil, false)
}

func testArchiveV2InvalidStatePayload(t *testing.T) {
	t.Helper()
	archiveV2DecodeErrorParts(t, nil,
		[]archiveV2StateWire{{ID: "bad", Payload: "{"}},
		"演绎存档格式无效: 演绎存档状态无效 bad")
}

func testArchiveV2RawWorldClone(t *testing.T) {
	t.Helper()
	topWorld := archiveV2World("top")
	stateWorld := archiveV2World("top")
	decoded := archiveV2Decode(t, archiveV2Wire{
		FormatVersion: roleplay.ArchiveFormatV2,
		World:         &topWorld,
		States: []archiveV2StateWire{{
			ID:      "top",
			Payload: archiveV2WorldJSON(t, stateWorld),
		}},
		Sessions: []archiveV2SessionWire{{ID: "session", WorldStateID: "top"}},
	})
	archiveV2AssertWorldMarker(t, decoded.World, "top")
	archiveV2AssertWorldMarker(t, decoded.Sessions[0].World, "top")
	archiveV2MutateWorld(&decoded.World, "mutated")
	archiveV2RequireEqual(t, "top world mutated", decoded.World.PlayerLocationID, "mutated")
	archiveV2AssertWorldMarker(t, decoded.Sessions[0].World, "top")
}

func testArchiveV2SessionMapping(t *testing.T) {
	t.Helper()
	stateWorld := archiveV2World("session-state")
	createdAt := archiveV2Date(1)
	updatedAt := archiveV2Date(2)
	transition := &roleplay.PendingTransition{
		Time:          "dusk",
		DestinationID: "destination",
		AdvanceSlots:  2,
		Reason:        "rest",
	}
	decoded := archiveV2DecodeParts(t,
		[]archiveV2SessionWire{{
			ID:                "session",
			Title:             "Session",
			PlayerName:        "Fallback",
			PlayerCardID:      "card",
			ParentID:          "parent",
			Revision:          7,
			WorldStateID:      "state",
			PendingTransition: transition,
			PlaybackTurnID:    "turn",
			PlaybackOffset:    3,
			Turns: []archiveV2TurnWire{{
				ID:    "turn",
				Input: "input",
			}},
			CreatedAt: createdAt,
			UpdatedAt: updatedAt,
		}},
		[]archiveV2StateWire{{
			ID:      "state",
			Payload: archiveV2WorldJSON(t, stateWorld),
		}},
	)
	session := decoded.Sessions[0]
	archiveV2RequireEqual(t, "format version", decoded.FormatVersion, roleplay.ArchiveFormatV2)
	archiveV2RequireEqual(t, "sessions count", len(decoded.Sessions), 1)
	actual := session
	actual.World = roleplay.World{}
	actual.Turns = nil
	actual.CreatedAt = models.Date{}
	actual.UpdatedAt = models.Date{}
	want := roleplay.Session{
		ID:                "session",
		Title:             "Session",
		ParentID:          "parent",
		PlayerCharacterID: "card",
		Revision:          7,
		PendingTransition: transition,
		PlaybackTurnID:    "turn",
		PlaybackOffset:    3,
	}
	archiveV2RequireEqual(t, "session mapping", actual, want)
	archiveV2RequireEqual(t, "created at", session.CreatedAt.Equal(createdAt.Time), true)
	archiveV2RequireEqual(t, "updated at", session.UpdatedAt.Equal(updatedAt.Time), true)
	archiveV2RequireEqual(t, "turns count", len(session.Turns), 1)
	archiveV2RequireEqual(t, "turn id", session.Turns[0].ID, "turn")
	archiveV2RequireEqual(t, "turn input", session.Turns[0].Input, "input")
	archiveV2AssertWorldMarker(t, session.World, "session-state")
}

func testArchiveV2SessionTitleFallback(t *testing.T) {
	t.Helper()
	decoded := archiveV2DecodeParts(t, []archiveV2SessionWire{{
		ID:         "session",
		PlayerName: "Player",
	}}, nil)
	archiveV2RequireEqual(t, "title fallback", decoded.Sessions[0].Title, "Player")
}

func testArchiveV2SessionWorldClone(t *testing.T) {
	t.Helper()
	stateWorld := archiveV2World("shared")
	decoded := archiveV2DecodeParts(t,
		[]archiveV2SessionWire{
			{ID: "session-1", WorldStateID: "shared"},
			{ID: "session-2", WorldStateID: "shared"},
		},
		[]archiveV2StateWire{{
			ID:      "shared",
			Payload: archiveV2WorldJSON(t, stateWorld),
		}},
	)
	first := &decoded.Sessions[0]
	archiveV2MutateWorld(&first.World, "mutated")
	archiveV2RequireEqual(t, "first session world", first.World.PlayerLocationID, "mutated")
	archiveV2AssertWorldMarker(t, decoded.Sessions[1].World, "shared")
}

func testArchiveV2MissingSessionState(t *testing.T) {
	t.Helper()
	archiveV2DecodeErrorParts(t,
		[]archiveV2SessionWire{{ID: "session", WorldStateID: "missing"}},
		nil,
		"演绎存档格式无效: 演绎存档缺少世界状态: missing")
}

func testArchiveV2TurnMapping(t *testing.T) {
	t.Helper()
	beforeWorld := archiveV2World("explicit-before")
	createdAt := archiveV2Date(3)
	explicitLines := []roleplay.Line{{SpeakerID: "npc", Text: "explicit line"}}
	components := []roleplay.Component{{
		Kind:        roleplay.ComponentChoice,
		Title:       "component",
		Content:     "content",
		ReferenceID: "reference",
		Options:     []string{"A", "B"},
	}}
	suggestedActions := []roleplay.SuggestedAction{{
		Label:       "go",
		Description: "description",
		AdvanceSlot: true,
	}}
	decoded := archiveV2DecodeParts(t, []archiveV2SessionWire{{
		ID: "session",
		Turns: []archiveV2TurnWire{{
			ID:                 "turn",
			Action:             roleplay.ActionMove,
			ActorID:            "actor",
			SpeakerID:          "legacy-speaker",
			Input:              "input",
			Reply:              "legacy-reply",
			Narration:          "narration",
			Summary:            "summary",
			Lines:              explicitLines,
			Performance:        []roleplay.Line{{Text: "legacy performance"}},
			Components:         components,
			SuggestedActions:   suggestedActions,
			Changes:            []string{"moved"},
			Locked:             true,
			BeforeStateID:      "missing-before",
			BeforeWorld:        &beforeWorld,
			ActiveVariantIndex: 2,
			CreatedAt:          createdAt,
		}},
	}}, nil)
	turn := decoded.Sessions[0].Turns[0]
	actual := turn
	actual.BeforeWorld = nil
	actual.Variants = nil
	actual.CreatedAt = models.Date{}
	want := roleplay.Turn{
		ID:                 "turn",
		Action:             roleplay.ActionMove,
		ActorID:            "actor",
		Input:              "input",
		Summary:            "summary",
		Narration:          "narration",
		Lines:              explicitLines,
		Components:         components,
		SuggestedActions:   suggestedActions,
		Changes:            []string{"moved"},
		Locked:             true,
		ActiveVariantIndex: 2,
	}
	archiveV2RequireEqual(t, "turn mapping", actual, want)
	archiveV2RequireEqual(t, "created at", turn.CreatedAt.Equal(createdAt.Time), true)
	archiveV2RequireEqual(t, "before world exists", turn.BeforeWorld != nil, true)
	archiveV2AssertWorldMarker(t, *turn.BeforeWorld, "explicit-before")
	archiveV2RequireEqual(t, "variants nil", turn.Variants == nil, true)
}

func testArchiveV2TurnFallbacks(t *testing.T) {
	t.Helper()
	performance := []roleplay.Line{{SpeakerID: "npc", Text: "performance"}}
	decoded := archiveV2DecodeParts(t, []archiveV2SessionWire{{
		ID: "session",
		Turns: []archiveV2TurnWire{{
			ID:          "turn",
			SpeakerID:   "legacy-speaker",
			Input:       "input",
			Reply:       "legacy-reply",
			Performance: performance,
		}},
	}}, nil)
	turn := decoded.Sessions[0].Turns[0]
	archiveV2RequireEqual(t, "action fallback", turn.Action, roleplay.ActionLegacy)
	archiveV2RequireEqual(t, "actor fallback", turn.ActorID, "legacy-speaker")
	archiveV2RequireEqual(t, "narration fallback", turn.Narration, "legacy-reply")
	archiveV2RequireEqual(t, "lines fallback", turn.Lines, performance)
}

func testArchiveV2BeforeStateResolution(t *testing.T) {
	t.Helper()
	stateWorld := archiveV2World("before")
	decoded := archiveV2DecodeParts(t,
		[]archiveV2SessionWire{{
			ID: "session",
			Turns: []archiveV2TurnWire{
				{ID: "turn-1", BeforeStateID: "before"},
				{ID: "turn-2", BeforeStateID: "before"},
			},
		}},
		[]archiveV2StateWire{{
			ID:      "before",
			Payload: archiveV2WorldJSON(t, stateWorld),
		}},
	)
	first := &decoded.Sessions[0].Turns[0]
	second := decoded.Sessions[0].Turns[1]
	archiveV2RequireEqual(t, "first before world exists", first.BeforeWorld != nil, true)
	archiveV2RequireEqual(t, "second before world exists", second.BeforeWorld != nil, true)
	archiveV2AssertWorldMarker(t, *first.BeforeWorld, "before")
	archiveV2AssertWorldMarker(t, *second.BeforeWorld, "before")
	archiveV2MutateWorld(first.BeforeWorld, "mutated")
	archiveV2RequireEqual(t, "first before world", first.BeforeWorld.PlayerLocationID, "mutated")
	archiveV2AssertWorldMarker(t, *second.BeforeWorld, "before")
}

func testArchiveV2MissingBeforeState(t *testing.T) {
	t.Helper()
	archiveV2DecodeErrorParts(t,
		[]archiveV2SessionWire{{
			ID:    "session",
			Turns: []archiveV2TurnWire{{ID: "turn", BeforeStateID: "missing"}},
		}},
		nil,
		"演绎存档格式无效: 演绎存档回合前置状态缺失: missing")
}

func testArchiveV2VariantMappingAndFallbacks(t *testing.T) {
	t.Helper()
	explicitWorld := archiveV2World("explicit-after")
	stateWorld := archiveV2World("after")
	createdAt := archiveV2Date(4)
	explicitLines := []roleplay.Line{{SpeakerID: "npc", Text: "explicit line"}}
	components := []roleplay.Component{{Kind: roleplay.ComponentNotice, Content: "content"}}
	suggestedActions := []roleplay.SuggestedAction{{Label: "next", AdvanceSlot: true}}
	performance := []roleplay.Line{{Text: "legacy performance"}}
	decoded := archiveV2DecodeParts(t,
		[]archiveV2SessionWire{{
			ID: "session",
			Turns: []archiveV2TurnWire{{
				ID: "turn",
				Variants: []archiveV2VariantWire{
					{
						ID:               "variant-1",
						Narration:        "explicit",
						Reply:            "legacy-reply",
						Lines:            explicitLines,
						Performance:      performance,
						Components:       components,
						SuggestedActions: suggestedActions,
						AfterStateID:     "missing-after",
						AfterWorld:       &explicitWorld,
						CreatedAt:        createdAt,
					},
					{
						ID:           "variant-2",
						Reply:        "legacy-reply",
						Performance:  performance,
						AfterStateID: "after",
					},
				},
			}},
		}},
		[]archiveV2StateWire{{
			ID:      "after",
			Payload: archiveV2WorldJSON(t, stateWorld),
		}},
	)
	variants := decoded.Sessions[0].Turns[0].Variants
	archiveV2RequireEqual(t, "variants count", len(variants), 2)
	first := variants[0]
	actualFirst := first
	actualFirst.AfterWorld = nil
	actualFirst.CreatedAt = models.Date{}
	wantFirst := roleplay.TurnVariant{
		ID:               "variant-1",
		Narration:        "explicit",
		Lines:            explicitLines,
		Components:       components,
		SuggestedActions: suggestedActions,
	}
	archiveV2RequireEqual(t, "variant mapping", actualFirst, wantFirst)
	archiveV2RequireEqual(t, "variant created at", first.CreatedAt.Equal(createdAt.Time), true)
	archiveV2RequireEqual(t, "variant after world exists", first.AfterWorld != nil, true)
	archiveV2AssertWorldMarker(t, *first.AfterWorld, "explicit-after")
	second := variants[1]
	actualSecond := second
	actualSecond.AfterWorld = nil
	wantSecond := roleplay.TurnVariant{
		ID:        "variant-2",
		Narration: "legacy-reply",
		Lines:     performance,
	}
	archiveV2RequireEqual(t, "variant fallbacks", actualSecond, wantSecond)
	archiveV2RequireEqual(t, "resolved after world exists", second.AfterWorld != nil, true)
	archiveV2AssertWorldMarker(t, *second.AfterWorld, "after")
}

func testArchiveV2AfterStateClone(t *testing.T) {
	t.Helper()
	stateWorld := archiveV2World("after")
	decoded := archiveV2DecodeParts(t,
		[]archiveV2SessionWire{{
			ID: "session",
			Turns: []archiveV2TurnWire{{
				ID: "turn",
				Variants: []archiveV2VariantWire{
					{ID: "variant-1", AfterStateID: "after"},
					{ID: "variant-2", AfterStateID: "after"},
				},
			}},
		}},
		[]archiveV2StateWire{{
			ID:      "after",
			Payload: archiveV2WorldJSON(t, stateWorld),
		}},
	)
	variants := decoded.Sessions[0].Turns[0].Variants
	archiveV2RequireEqual(t, "first after world exists", variants[0].AfterWorld != nil, true)
	archiveV2RequireEqual(t, "second after world exists", variants[1].AfterWorld != nil, true)
	archiveV2MutateWorld(variants[0].AfterWorld, "mutated")
	archiveV2RequireEqual(t, "first after world", variants[0].AfterWorld.PlayerLocationID, "mutated")
	archiveV2AssertWorldMarker(t, *variants[1].AfterWorld, "after")
}

func testArchiveV2MissingAfterState(t *testing.T) {
	t.Helper()
	archiveV2DecodeErrorParts(t,
		[]archiveV2SessionWire{{
			ID: "session",
			Turns: []archiveV2TurnWire{{
				ID:       "turn",
				Variants: []archiveV2VariantWire{{ID: "variant", AfterStateID: "missing"}},
			}},
		}},
		nil,
		"演绎存档格式无效: 演绎存档变体状态缺失: missing")
}

func archiveV2AssertSharedWorldIsolation(t *testing.T, decoded roleplay.Archive) {
	t.Helper()
	first := &decoded.Sessions[0]
	second := &decoded.Sessions[1]
	firstBefore := first.Turns[0].BeforeWorld
	firstAfter := first.Turns[0].Variants[0].AfterWorld
	secondBefore := second.Turns[0].BeforeWorld
	secondAfter := second.Turns[0].Variants[0].AfterWorld
	archiveV2RequireEqual(t, "first before exists", firstBefore != nil, true)
	archiveV2RequireEqual(t, "first after exists", firstAfter != nil, true)
	archiveV2RequireEqual(t, "second before exists", secondBefore != nil, true)
	archiveV2RequireEqual(t, "second after exists", secondAfter != nil, true)
	archiveV2MutateWorld(&first.World, "mutated-session")
	archiveV2RequireEqual(t, "session mutated", first.World.PlayerLocationID, "mutated-session")
	archiveV2AssertWorldMarker(t, decoded.World, "shared")
	archiveV2AssertWorldMarker(t, second.World, "shared")
	archiveV2AssertWorldMarker(t, *firstBefore, "shared")
	archiveV2AssertWorldMarker(t, *firstAfter, "shared")
	archiveV2AssertWorldMarker(t, *secondBefore, "shared")
	archiveV2AssertWorldMarker(t, *secondAfter, "shared")
	archiveV2MutateWorld(firstBefore, "mutated-before")
	archiveV2RequireEqual(t, "before mutated", firstBefore.PlayerLocationID, "mutated-before")
	archiveV2AssertWorldMarker(t, *firstAfter, "shared")
	archiveV2AssertWorldMarker(t, *secondBefore, "shared")
	archiveV2MutateWorld(firstAfter, "mutated-after")
	archiveV2RequireEqual(t, "after mutated", firstAfter.PlayerLocationID, "mutated-after")
	archiveV2AssertWorldMarker(t, *secondAfter, "shared")
}

func archiveV2Decode(t *testing.T, wire archiveV2Wire) roleplay.Archive {
	t.Helper()
	raw := archiveV2Encode(t, wire)
	decoded, err := roleplay.DecodeArchive(raw)
	if err != nil {
		t.Fatalf("DecodeArchive: %v\npayload: %s", err, raw)
	}
	return decoded
}

func archiveV2DecodeParts(t *testing.T, sessions []archiveV2SessionWire, states []archiveV2StateWire) roleplay.Archive {
	t.Helper()
	return archiveV2Decode(t, archiveV2Wire{
		FormatVersion: roleplay.ArchiveFormatV2,
		Sessions:      sessions,
		States:        states,
	})
}

func archiveV2DecodeError(t *testing.T, wire archiveV2Wire, wantMessage string) {
	t.Helper()
	raw := archiveV2Encode(t, wire)
	_, err := roleplay.DecodeArchive(raw)
	if err == nil {
		t.Fatalf("DecodeArchive succeeded, want corrupted archive error\npayload: %s", raw)
	}
	if !errors.Is(err, roleplay.ErrCorruptedArchive) {
		t.Fatalf("errors.Is(%v, ErrCorruptedArchive) = false", err)
	}
	if err.Error() != wantMessage {
		t.Fatalf("error = %q, want %q", err, wantMessage)
	}
}

func archiveV2DecodeErrorParts(t *testing.T, sessions []archiveV2SessionWire, states []archiveV2StateWire, wantMessage string) {
	t.Helper()
	archiveV2DecodeError(t, archiveV2Wire{
		FormatVersion: roleplay.ArchiveFormatV2,
		Sessions:      sessions,
		States:        states,
	}, wantMessage)
}

func archiveV2Encode(t *testing.T, wire archiveV2Wire) []byte {
	t.Helper()
	raw, err := json.Marshal(wire)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return raw
}

func archiveV2WorldJSON(t *testing.T, world roleplay.World) string {
	t.Helper()
	raw, err := json.Marshal(world)
	if err != nil {
		t.Fatalf("json.Marshal(world): %v", err)
	}
	return string(raw)
}

func archiveV2RequireEqual(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s = %#v, want %#v", name, got, want)
	}
}

func archiveV2AssertWorldMarker(t *testing.T, world roleplay.World, marker string) {
	t.Helper()
	checks := []archiveV2Check{
		{name: "player location", got: world.PlayerLocationID, want: marker},
		{name: "location name", got: world.Locations[0].Name, want: marker},
		{name: "hiding spot", got: world.Locations[0].HidingSpots[0].Name, want: marker},
		{name: "action requires", got: world.Locations[0].Actions[0].Requires, want: map[string]string{"key": marker}},
		{name: "character mood", got: world.CharacterStates["npc"].Mood, want: marker},
		{name: "character status tags", got: world.CharacterStates["npc"].StatusTags, want: []string{marker}},
		{name: "story arc condition", got: world.StoryArcs[0].Stages[0].Condition.VarValue, want: marker},
	}
	for _, check := range checks {
		archiveV2RequireEqual(t, check.name, check.got, check.want)
	}
}

func archiveV2MutateWorld(world *roleplay.World, marker string) {
	world.PlayerLocationID = marker
	world.Locations[0].Name = marker
	world.Locations[0].HidingSpots[0].Name = marker
	world.Locations[0].Actions[0].Requires["key"] = marker
	character := world.CharacterStates["npc"]
	character.Mood = marker
	character.StatusTags[0] = marker
	world.CharacterStates["npc"] = character
	world.StoryArcs[0].Stages[0].Condition.VarValue = marker
}

func archiveV2World(marker string) roleplay.World {
	world := roleplay.World{
		Enabled:          true,
		PlayerLocationID: marker,
		Clock:            roleplay.WorldClock{Year: 2, Month: 5, Day: 6, Slot: roleplay.SlotEvening},
		Locations: []roleplay.Location{{
			ID:   marker,
			Name: marker,
			HidingSpots: []roleplay.HidingSpot{{
				ID:   "hiding",
				Name: marker,
			}},
			Actions: []roleplay.SceneAction{{
				ID:       "action",
				Label:    "Action",
				Requires: map[string]string{"key": marker},
			}},
		}},
		CharacterStates: map[string]roleplay.CharacterState{
			"npc": {
				LocationID: marker,
				Mood:       marker,
				StatusTags: []string{marker},
			},
		},
		StoryArcs: []roleplay.StoryArc{{
			ID: "arc",
			Stages: []roleplay.ArcStage{{
				ID:        "stage",
				Condition: &roleplay.ArcCondition{VarValue: marker},
			}},
		}},
	}
	world.Normalize()
	return world
}

func archiveV2Date(hour int) models.Date {
	return models.Date{Time: time.Date(2025, 2, 3, hour, 5, 6, 0, time.UTC)}
}
