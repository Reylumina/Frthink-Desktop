package roleplay_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
)

func TestActionClockAndRoute(t *testing.T) {
	testActionLabels(t)
	testDaySlots(t)
	testAdvanceClock(t)
	testRouteCost(t)
}

func testActionLabels(t *testing.T) {
	actions := []struct {
		action       roleplay.ActionType
		wantLabel    string
		wantReplayOK bool
	}{
		{action: roleplay.ActionMove, wantLabel: "移动"},
		{action: roleplay.ActionPhoneRead, wantLabel: "已读", wantReplayOK: true},
		{action: roleplay.ActionType("CUSTOM"), wantLabel: "CUSTOM"},
	}
	for _, testCase := range actions {
		if got := testCase.action.Label(); got != testCase.wantLabel {
			t.Fatalf("%q Label() = %q, want %q", testCase.action, got, testCase.wantLabel)
		}
		if got := testCase.action.ReplaySafe(); got != testCase.wantReplayOK {
			t.Fatalf("%q ReplaySafe() = %v, want %v", testCase.action, got, testCase.wantReplayOK)
		}
	}
}

func testDaySlots(t *testing.T) {
	slots := []struct {
		raw    string
		want   roleplay.DaySlot
		wantOK bool
	}{
		{raw: " Morning ", want: roleplay.SlotMorning, wantOK: true},
		{raw: "清晨", want: roleplay.SlotMorning, wantOK: true},
		{raw: "NIGHT", want: roleplay.SlotNight, wantOK: true},
		{raw: "", want: "", wantOK: false},
		{raw: "midday", want: "", wantOK: false},
	}
	for _, testCase := range slots {
		got, ok := roleplay.ParseDaySlot(testCase.raw)
		if got != testCase.want || ok != testCase.wantOK {
			t.Fatalf("ParseDaySlot(%q) = (%q, %v), want (%q, %v)", testCase.raw, got, ok, testCase.want, testCase.wantOK)
		}
	}
	if got := roleplay.DaySlot("").Label(); got != "上午" {
		t.Fatalf("zero DaySlot label = %q", got)
	}
	if got := (roleplay.WorldClock{}).Label(); got != "第1年1月1日 上午" {
		t.Fatalf("zero WorldClock label = %q", got)
	}
}

func testAdvanceClock(t *testing.T) {
	clocks := []struct {
		clock roleplay.WorldClock
		slots int
		want  roleplay.WorldClock
	}{
		{clock: roleplay.WorldClock{}, want: roleplay.WorldClock{Year: 1, Month: 4, Day: 1, Slot: roleplay.SlotMorning}},
		{clock: roleplay.WorldClock{}, slots: 4, want: roleplay.WorldClock{Year: 1, Month: 4, Day: 2, Slot: roleplay.SlotMorning}},
		{clock: roleplay.WorldClock{Year: 1, Month: 4, Day: 30, Slot: roleplay.SlotNight}, slots: 1, want: roleplay.WorldClock{Year: 1, Month: 5, Day: 1, Slot: roleplay.SlotMorning}},
		{clock: roleplay.WorldClock{Year: 1, Month: 12, Day: 30, Slot: roleplay.SlotNight}, slots: 1, want: roleplay.WorldClock{Year: 2, Month: 1, Day: 1, Slot: roleplay.SlotMorning}},
		{clock: roleplay.WorldClock{Year: 1, Month: 4, Day: 10, Slot: roleplay.SlotAfternoon}, slots: -3, want: roleplay.WorldClock{Year: 1, Month: 4, Day: 10, Slot: roleplay.SlotAfternoon}},
	}
	for _, testCase := range clocks {
		if got := roleplay.AdvanceClock(testCase.clock, testCase.slots); got != testCase.want {
			t.Fatalf("AdvanceClock(%+v, %d) = %+v, want %+v", testCase.clock, testCase.slots, got, testCase.want)
		}
	}
}

func testRouteCost(t *testing.T) {
	world := roleplay.World{
		Locations: []roleplay.Location{
			{ID: "root"},
			{ID: "a", ParentID: "root"},
			{ID: "b", ParentID: "root"},
			{ID: "c", ParentID: "a"},
			{ID: "island"},
		},
		Routes: []roleplay.Route{
			{FromID: "a", ToID: "b", CostSlots: 3},
			{FromID: "a", ToID: "island", CostSlots: -2},
		},
	}
	routes := []struct {
		from string
		to   string
		want int
	}{
		{from: "", to: "a", want: 0},
		{from: "a", to: "a", want: 0},
		{from: "a", to: "b", want: 3},
		{from: "b", to: "a", want: 3},
		{from: "a", to: "island", want: 0},
		{from: "a", to: "c", want: 0},
		{from: "root", to: "c", want: 1},
		{from: "a", to: "missing", want: 1},
	}
	for _, testCase := range routes {
		if got := roleplay.RouteCost(world, testCase.from, testCase.to); got != testCase.want {
			t.Fatalf("RouteCost(%q, %q) = %d, want %d", testCase.from, testCase.to, got, testCase.want)
		}
	}
	if got := roleplay.RouteCost(roleplay.World{}, "a", "b"); got != 1 {
		t.Fatalf("RouteCost(zero world) = %d, want 1", got)
	}
}

func TestDeterministicMovementAndTimeAdvance(t *testing.T) {
	testMoveCases(t)
	testTimeAdvanceCases(t)
}

func baselineRoleplayWorld() roleplay.World {
	return roleplay.World{
		Enabled:              true,
		Clock:                roleplay.WorldClock{Year: 1, Month: 4, Day: 1, Slot: roleplay.SlotMorning},
		PlayerLocationID:     "a",
		PlayerHiddenInSpotID: "hide",
		Locations: []roleplay.Location{
			{ID: "root"},
			{ID: "a", Name: "Alpha", ParentID: "root"},
			{ID: "b", Name: "Beta", ParentID: "root"},
			{ID: "c", Name: "Gamma", ParentID: "root"},
		},
		Routes:          []roleplay.Route{{FromID: "a", ToID: "c", CostSlots: 1}},
		CharacterStates: map[string]roleplay.CharacterState{"npc": {LocationID: "a", DailyActivity: "休息"}},
	}
}

func baselineRoleplaySession() roleplay.Session {
	return roleplay.Session{ID: "session-1", World: baselineRoleplayWorld(), Turns: []roleplay.Turn{}}
}

func baselineScheduledCharacter() models.CharacterCard {
	return models.CharacterCard{
		ID: "npc", Name: "小满",
		Schedule: []models.CharacterScheduleSlot{{Slot: "AFTERNOON", LocationID: "c", Activity: "巡逻"}},
	}
}

func testMoveCases(t *testing.T) {
	morning := roleplay.WorldClock{Year: 1, Month: 4, Day: 1, Slot: roleplay.SlotMorning}
	afternoon := roleplay.WorldClock{Year: 1, Month: 4, Day: 1, Slot: roleplay.SlotAfternoon}
	character := baselineScheduledCharacter()
	moves := []struct {
		name           string
		destination    string
		chars          []models.CharacterCard
		wantErr        bool
		wantLocation   string
		wantHidden     string
		wantClock      roleplay.WorldClock
		wantNpcLoc     string
		wantActivity   string
		wantBackground int
	}{
		{name: "same location", destination: "a", wantLocation: "a", wantHidden: "", wantClock: morning, wantNpcLoc: "a", wantActivity: "休息"},
		{name: "route schedule", destination: "c", chars: []models.CharacterCard{character}, wantLocation: "c", wantHidden: "", wantClock: afternoon, wantNpcLoc: "c", wantActivity: "巡逻", wantBackground: 1},
		{name: "unknown", destination: "missing", wantErr: true, wantLocation: "a", wantHidden: "hide", wantClock: morning, wantNpcLoc: "a", wantActivity: "休息"},
	}
	for _, testCase := range moves {
		t.Run("move "+testCase.name, func(t *testing.T) {
			session := baselineRoleplaySession()
			turn, err := roleplay.ApplyMoveWithChars(&session, testCase.destination, testCase.chars)
			if (err != nil) != testCase.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, testCase.wantErr)
			}
			state := session.World.CharacterStates["npc"]
			if session.World.PlayerLocationID != testCase.wantLocation || session.World.PlayerHiddenInSpotID != testCase.wantHidden ||
				session.World.Clock != testCase.wantClock || len(session.World.BackgroundRecords) != testCase.wantBackground ||
				state.LocationID != testCase.wantNpcLoc || state.DailyActivity != testCase.wantActivity {
				t.Fatalf("state = location %q hidden %q clock %+v records %d npc %+v", session.World.PlayerLocationID, session.World.PlayerHiddenInSpotID, session.World.Clock, len(session.World.BackgroundRecords), state)
			}
			if !testCase.wantErr && (turn.Action != roleplay.ActionMove || len(session.Turns) != 1) {
				t.Fatalf("turn = %+v", turn)
			}
		})
	}
}

type timeAdvanceCase struct {
	name           string
	slots          int
	locked         bool
	chars          []models.CharacterCard
	wantErr        bool
	wantClock      roleplay.WorldClock
	wantNpcLoc     string
	wantActivity   string
	wantBackground int
}

func testTimeAdvanceCases(t *testing.T) {
	morning := roleplay.WorldClock{Year: 1, Month: 4, Day: 1, Slot: roleplay.SlotMorning}
	afternoon := roleplay.WorldClock{Year: 1, Month: 4, Day: 1, Slot: roleplay.SlotAfternoon}
	character := baselineScheduledCharacter()
	advances := []timeAdvanceCase{
		{name: "zero", slots: 0, wantErr: true, wantClock: morning, wantNpcLoc: "a", wantActivity: "休息"},
		{name: "locked", slots: 1, locked: true, wantErr: true, wantClock: morning, wantNpcLoc: "a", wantActivity: "休息"},
		{name: "one slot", slots: 1, wantClock: afternoon, wantNpcLoc: "a", wantActivity: "休息"},
		{name: "schedule", slots: 1, chars: []models.CharacterCard{character}, wantClock: afternoon, wantNpcLoc: "c", wantActivity: "巡逻", wantBackground: 1},
	}
	for _, testCase := range advances {
		t.Run("advance "+testCase.name, func(t *testing.T) {
			assertTimeAdvanceCase(t, testCase)
		})
	}
}

func assertTimeAdvanceCase(t *testing.T, testCase timeAdvanceCase) {
	session := baselineRoleplaySession()
	if testCase.locked {
		session.World.TimeLockEventIDs = []string{"event-1"}
	}
	turn, err := roleplay.ApplyTimeAdvanceWithChars(&session, testCase.slots, testCase.chars)
	if (err != nil) != testCase.wantErr {
		t.Fatalf("error = %v, wantErr %v", err, testCase.wantErr)
	}
	state := session.World.CharacterStates["npc"]
	if session.World.Clock != testCase.wantClock || len(session.World.BackgroundRecords) != testCase.wantBackground ||
		state.LocationID != testCase.wantNpcLoc || state.DailyActivity != testCase.wantActivity {
		t.Fatalf("state = clock %+v records %d npc %+v", session.World.Clock, len(session.World.BackgroundRecords), state)
	}
	if !testCase.wantErr && (turn.Action != roleplay.ActionTime || turn.Input != testCase.wantClock.Label() || len(session.Turns) != 1) {
		t.Fatalf("turn = %+v", turn)
	}
}

func TestArchiveRoundTrips(t *testing.T) {
	testDesktopArchiveRoundTrips(t)
	testAndroidArchiveWire(t)
}

type archiveRoundTripCase struct {
	name       string
	format     int
	wantFormat int
	zero       bool
}

func testDesktopArchiveRoundTrips(t *testing.T) {
	tests := []archiveRoundTripCase{
		{name: "zero", format: 0, wantFormat: roleplay.ArchiveFormatV1, zero: true},
		{name: "v1", format: roleplay.ArchiveFormatV1, wantFormat: roleplay.ArchiveFormatV1},
		{name: "v2", format: roleplay.ArchiveFormatV2, wantFormat: roleplay.ArchiveFormatV2},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			assertDesktopArchiveRoundTrip(t, testCase)
		})
	}
}

func assertDesktopArchiveRoundTrip(t *testing.T, testCase archiveRoundTripCase) {
	source := roleplay.Archive{}
	if !testCase.zero {
		source = baselineArchive(testCase.format)
	}
	raw, err := roleplay.EncodeArchive(source)
	if err != nil {
		t.Fatalf("EncodeArchive: %v", err)
	}
	var document map[string]json.RawMessage
	if err := json.Unmarshal(raw, &document); err != nil || document["formatVersion"] == nil {
		t.Fatalf("encoded archive = %s, error %v", raw, err)
	}
	decoded, err := roleplay.DecodeArchive(raw)
	if err != nil {
		t.Fatalf("DecodeArchive: %v", err)
	}
	want := source
	want.FormatVersion = testCase.wantFormat
	want.Normalize()
	decodedJSON, err := json.Marshal(decoded)
	if err != nil {
		t.Fatalf("marshal decoded: %v", err)
	}
	wantJSON, err := json.Marshal(want)
	if err != nil {
		t.Fatalf("marshal want: %v", err)
	}
	if decoded.FormatVersion != testCase.wantFormat || !bytes.Equal(decodedJSON, wantJSON) {
		t.Fatalf("round trip mismatch\ngot:  %s\nwant: %s", decodedJSON, wantJSON)
	}
}

func testAndroidArchiveWire(t *testing.T) {
	raw := encodeAndroidArchiveWire(t)
	assertAndroidArchiveDecoded(t, raw)
}

func encodeAndroidArchiveWire(t *testing.T) []byte {
	source := baselineArchive(roleplay.ArchiveFormatV1)
	raw, err := roleplay.EncodeArchiveAndroidV1(source)
	if err != nil {
		t.Fatalf("EncodeArchiveAndroidV1: %v", err)
	}
	var wire struct {
		FormatVersion int `json:"formatVersion"`
		Sessions      []struct {
			ID string `json:"id"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil || wire.FormatVersion != roleplay.ArchiveFormatV1 || len(wire.Sessions) != 1 || wire.Sessions[0].ID != "session-1" {
		t.Fatalf("android wire = %+v, error %v", wire, err)
	}
	return raw
}

func assertAndroidArchiveDecoded(t *testing.T, raw []byte) {
	decoded, err := roleplay.DecodeArchive(raw)
	if err != nil || decoded.ActiveID != "session-1" || len(decoded.Sessions) != 1 {
		t.Fatalf("decode android archive = %+v, error %v", decoded, err)
	}
	assertAndroidSession(t, decoded.Sessions[0])
}

func assertAndroidSession(t *testing.T, session roleplay.Session) {
	if session.ID != "session-1" || session.Title != "Session" || session.PlayerCharacterID != "player-1" ||
		session.Revision != 7 || session.World.PlayerLocationID != "b" || session.World.Clock.Slot != roleplay.SlotAfternoon ||
		len(session.World.Locations) != 2 || len(session.Turns) != 1 {
		t.Fatalf("android session = %+v", session)
	}
	assertAndroidTurn(t, session.Turns[0])
}

func assertAndroidTurn(t *testing.T, turn roleplay.Turn) {
	if turn.ID != "turn-1" || turn.Input != "move" || turn.Narration != "moved" ||
		len(turn.Lines) != 1 || turn.Lines[0].Text != "Hello" || len(turn.Variants) != 1 ||
		turn.Variants[0].ID != "variant-1" || turn.Variants[0].Narration != "alternate" {
		t.Fatalf("android turn = %+v", turn)
	}
}

func TestDecodeArchiveErrors(t *testing.T) {
	tests := []struct {
		name            string
		raw             string
		wantUnsupported bool
	}{
		{name: "empty", raw: ""},
		{name: "whitespace", raw: " \n\t"},
		{name: "non object", raw: "[]"},
		{name: "malformed", raw: "{"},
		{name: "version too new", raw: `{"formatVersion":3}`, wantUnsupported: true},
		{name: "version invalid", raw: `{"formatVersion":-1}`, wantUnsupported: true},
		{name: "v2 missing state", raw: `{"formatVersion":2,"states":[],"sessions":[{"id":"s1","worldStateId":"missing"}]}`},
		{name: "v2 invalid state", raw: `{"formatVersion":2,"states":[{"id":"w","payload":"{"}],"sessions":[]}`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := roleplay.DecodeArchive([]byte(testCase.raw))
			if err == nil {
				t.Fatal("expected an error")
			}
			want := roleplay.ErrCorruptedArchive
			if testCase.wantUnsupported {
				want = roleplay.ErrUnsupportedArchiveVersion
			}
			if !errors.Is(err, want) {
				t.Fatalf("error = %v, want %v", err, want)
			}
		})
	}

	legacy, err := roleplay.DecodeArchive([]byte("{}"))
	if err != nil || legacy.FormatVersion != roleplay.ArchiveFormatV1 || legacy.Sessions == nil ||
		len(legacy.Sessions) != 0 || legacy.World.Clock.Year != 1 || legacy.World.Clock.Month != 4 {
		t.Fatalf("DecodeArchive({}) = %+v, error %v", legacy, err)
	}
}

func TestNilSafeOperations(t *testing.T) {
	if roleplay.MarkPhoneRead(nil, "peer") {
		t.Fatal("MarkPhoneRead(nil) = true")
	}
	if got := roleplay.EvaluateStoryArcs(nil); got != nil {
		t.Fatalf("EvaluateStoryArcs(nil) = %v", got)
	}
	roleplay.ApplyTopicHint(nil, "npc", &roleplay.NPCTopicHint{Ref: "topic"})
	roleplay.ResolveEvent(nil, "event")
	roleplay.MergeExtractedMap(nil, []roleplay.Location{{ID: "a"}}, []roleplay.Route{{FromID: "a", ToID: "b"}})
	roleplay.SyncLastTurnAfterWorld(nil, nil)

	archive := &roleplay.Archive{}
	branch := roleplay.CreateBranch(archive, "")
	if branch.ID == "" || branch.Title != "新分支" || branch.World.CharacterStates == nil ||
		len(archive.Sessions) != 1 || archive.ActiveID != branch.ID {
		t.Fatalf("CreateBranch(zero archive) = %+v, archive %+v", branch, archive)
	}
	cloned := roleplay.CloneSession(roleplay.Session{})
	if cloned.World.CharacterStates == nil || cloned.World.Locations == nil {
		t.Fatalf("CloneSession(zero) = %+v", cloned.World)
	}
}

func baselineArchive(format int) roleplay.Archive {
	fixedDate := models.Date{Time: time.Date(2025, 2, 3, 4, 5, 6, 0, time.UTC)}
	before := roleplay.World{
		Enabled:           true,
		PlayerCharacterID: "player-1",
		Clock:             roleplay.WorldClock{Year: 1, Month: 4, Day: 1, Slot: roleplay.SlotMorning},
		PlayerLocationID:  "a",
		Locations:         []roleplay.Location{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}},
		Routes:            []roleplay.Route{{FromID: "a", ToID: "b", CostSlots: 2}},
		CharacterStates:   map[string]roleplay.CharacterState{"npc": {LocationID: "a", Mood: "calm"}},
	}
	before.Normalize()
	after := roleplay.CloneWorld(before)
	after.PlayerLocationID = "b"
	after.Clock = roleplay.WorldClock{Year: 1, Month: 4, Day: 1, Slot: roleplay.SlotAfternoon}
	archive := roleplay.Archive{
		FormatVersion: format,
		ActiveID:      "session-1",
		World:         roleplay.CloneWorld(after),
		Sessions: []roleplay.Session{{
			ID: "session-1", Title: "Session", PlayerCharacterID: "player-1", Revision: 7,
			World: roleplay.CloneWorld(after),
			Turns: []roleplay.Turn{{
				ID: "turn-1", Action: roleplay.ActionMove, ActorID: "player-1", Input: "move",
				Narration: "moved", Lines: []roleplay.Line{{SpeakerID: "npc", Text: "Hello"}},
				Changes: []string{"moved"}, BeforeWorld: &before,
				Variants: []roleplay.TurnVariant{{
					ID: "variant-1", Narration: "alternate", Lines: []roleplay.Line{{Text: "Alternate"}},
					AfterWorld: &after, CreatedAt: fixedDate,
				}},
				CreatedAt: fixedDate,
			}},
			PendingTransition: &roleplay.PendingTransition{Time: "later", DestinationID: "b", AdvanceSlots: 2, Reason: "rest"},
			PlaybackTurnID:    "turn-1", PlaybackOffset: 2, CreatedAt: fixedDate, UpdatedAt: fixedDate,
		}},
	}
	archive.Normalize()
	return archive
}
