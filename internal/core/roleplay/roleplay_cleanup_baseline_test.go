package roleplay

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func cleanupEqual(t *testing.T, label string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s = %#v, want %#v", label, got, want)
	}
}

func TestBaselineDecodeWorldFlex(t *testing.T) {
	for _, testCase := range decodeWorldFlexBaselineCases() {
		t.Run(testCase.name, func(t *testing.T) {
			checkDecodeWorldFlexBaseline(t, testCase)
		})
	}
}

type decodeWorldFlexBaselineCase struct {
	name        string
	input       string
	wantFacts   []WorldFact
	wantNumbers []SceneNumber
	wantVars    []SceneVariable
	wantMailbox []PhoneMessage
	wantErr     bool
}

func decodeWorldFlexBaselineCases() []decodeWorldFlexBaselineCase {
	return []decodeWorldFlexBaselineCase{
		{
			name:  "desktop arrays",
			input: `{"facts":[{"id":"f1","summary":"秘密"}],"numbers":[{"id":"n1","value":3}],"variableValues":{"v1":"x"},"mailbox":[{"id":"m1","text":"hi"}]}`,
			wantFacts: []WorldFact{
				{ID: "f1", Summary: "秘密"},
			},
			wantNumbers: []SceneNumber{
				{ID: "n1", Value: 3},
			},
			wantVars: []SceneVariable{
				{ID: "v1", Name: "v1", Value: "x", Initial: "x"},
			},
			wantMailbox: []PhoneMessage{
				{ID: "m1", Text: "hi"},
			},
		},
		{
			name:  "legacy maps sorted",
			input: `{"facts":{"b":"B","a":"A"},"numbers":{"z":2,"a":-1},"variableValues":{"v2":"y","v1":"x"},"mailbox":{"messages":[{"id":"m1","text":"hi"}]}}`,
			wantFacts: []WorldFact{
				{ID: "a", Type: "fact", Summary: "A", Visibility: FactPublic, Authority: FactLegacy, Status: FactActive},
				{ID: "b", Type: "fact", Summary: "B", Visibility: FactPublic, Authority: FactLegacy, Status: FactActive},
			},
			wantNumbers: []SceneNumber{
				{ID: "a", Name: "a", Value: -1, Initial: -1},
				{ID: "z", Name: "z", Value: 2, Initial: 2},
			},
			wantVars: []SceneVariable{
				{ID: "v1", Name: "v1", Value: "x", Initial: "x"},
				{ID: "v2", Name: "v2", Value: "y", Initial: "y"},
			},
			wantMailbox: []PhoneMessage{
				{ID: "m1", Text: "hi"},
			},
		},
		{
			name:        "existing variable updated",
			input:       `{"variables":[{"id":"v1","name":"旧","value":"old","initial":"init"}],"variableValues":{"v1":"new"}}`,
			wantFacts:   []WorldFact{},
			wantNumbers: []SceneNumber{},
			wantVars: []SceneVariable{
				{ID: "v1", Name: "旧", Value: "new", Initial: "init"},
			},
			wantMailbox: []PhoneMessage{},
		},
		{
			name:        "empty and null fields normalize",
			input:       `{"facts":[],"numbers":null,"mailbox":{},"variableValues":{}}`,
			wantFacts:   []WorldFact{},
			wantNumbers: []SceneNumber{},
			wantVars:    []SceneVariable{},
			wantMailbox: []PhoneMessage{},
		},
		{name: "invalid facts json", input: `{"facts":[}`, wantErr: true},
		{name: "invalid numbers json", input: `{"numbers":{bad`, wantErr: true},
		{name: "invalid mailbox json", input: `{"mailbox":[}`, wantErr: true},
	}
}

func checkDecodeWorldFlexBaseline(t *testing.T, testCase decodeWorldFlexBaselineCase) {
	world, err := decodeWorldFlex([]byte(testCase.input))
	if testCase.wantErr {
		cleanupEqual(t, "decode error present", err != nil, true)
		return
	}
	cleanupEqual(t, "decode error", err, error(nil))
	cleanupEqual(t, "facts", world.Facts, testCase.wantFacts)
	cleanupEqual(t, "numbers", world.Numbers, testCase.wantNumbers)
	cleanupEqual(t, "variables", world.Variables, testCase.wantVars)
	cleanupEqual(t, "mailbox", world.Mailbox, testCase.wantMailbox)
	cleanupEqual(t, "clock", world.Clock, WorldClock{Year: 1, Month: 4, Day: 1, Slot: SlotMorning})
	cleanupEqual(t, "normalized locations", world.Locations == nil, false)
	cleanupEqual(t, "normalized states", world.CharacterStates == nil, false)
	cleanupEqual(t, "normalized routes", world.Routes == nil, false)
}

func TestBaselineWorldNormalize(t *testing.T) {
	world := World{}
	world.Normalize()
	cleanupEqual(t, "clock", world.Clock, WorldClock{Year: 1, Month: 4, Day: 1, Slot: SlotMorning})
	assertWorldCollectionsInitialized(t, world)

	existing := World{
		Clock:           WorldClock{Year: 5, Month: 6, Day: 7, Slot: SlotNight},
		Locations:       []Location{{ID: "loc"}},
		CharacterStates: map[string]CharacterState{"c": {LocationID: "loc"}},
		DialogueTopics:  []DialogueTopic{{ID: "t"}},
	}
	existing.Normalize()
	cleanupEqual(t, "existing clock", existing.Clock, WorldClock{Year: 5, Month: 6, Day: 7, Slot: SlotNight})
	cleanupEqual(t, "existing locations", existing.Locations, []Location{{ID: "loc"}})
	cleanupEqual(t, "existing state", existing.CharacterStates["c"].LocationID, "loc")
	cleanupEqual(t, "existing topics", existing.DialogueTopics, []DialogueTopic{{ID: "t"}})
}

func assertWorldCollectionsInitialized(t *testing.T, world World) {
	checks := []struct {
		name string
		ok   bool
	}{
		{name: "Locations", ok: world.Locations != nil},
		{name: "Routes", ok: world.Routes != nil},
		{name: "CharacterStates", ok: world.CharacterStates != nil},
		{name: "Facts", ok: world.Facts != nil},
		{name: "RelationshipDimensions", ok: world.Relationships.Dimensions != nil},
		{name: "RelationshipEdges", ok: world.Relationships.Edges != nil},
		{name: "Numbers", ok: world.Numbers != nil},
		{name: "Variables", ok: world.Variables != nil},
		{name: "GlobalActions", ok: world.GlobalActions != nil},
		{name: "PresetEvents", ok: world.PresetEvents != nil},
		{name: "Mailbox", ok: world.Mailbox != nil},
		{name: "Moments", ok: world.Moments != nil},
		{name: "BackgroundRecords", ok: world.BackgroundRecords != nil},
		{name: "StoryArcs", ok: world.StoryArcs != nil},
		{name: "DialogueTopics", ok: world.DialogueTopics != nil},
	}
	for _, check := range checks {
		cleanupEqual(t, check.name+" initialized", check.ok, true)
	}
}

func TestBaselineCloneWorldDeepCopy(t *testing.T) {
	expires := 9
	minValue := 4
	src := World{
		Clock: WorldClock{Year: 1, Month: 4, Day: 2, Slot: SlotAfternoon},
		Locations: []Location{{
			ID:          "loc",
			HidingSpots: []HidingSpot{{ID: "h"}},
			Facilities:  []Facility{{ID: "f"}},
			Actions: []SceneAction{{
				ID:           "act",
				Requires:     map[string]string{"r": "1"},
				Effects:      map[string]string{"e": "2"},
				NumberDeltas: map[string]int{"n": 3},
			}},
		}},
		Routes: []Route{{FromID: "loc", ToID: "loc"}},
		CharacterStates: map[string]CharacterState{
			"c": {
				LocationID:     "loc",
				StatusTags:     []string{"tag"},
				KnownFactIDs:   []string{"known"},
				RefutedFactIDs: []string{"refuted"},
			},
		},
		Facts: []WorldFact{{
			ID:              "fact",
			Witnesses:       []string{"w"},
			EvidenceFactIDs: []string{"ev"},
			ExpiresDay:      &expires,
		}},
		Relationships: RelationshipGraph{
			Dimensions: []RelationshipDimension{{ID: "dim", Levels: []RelationshipLevel{{ID: "lv", Name: "lv"}}}},
			Edges: []RelationshipEdge{{
				SourceID:      "c",
				TargetID:      "d",
				Values:        map[string]int{"dim": 1},
				SourceFactIDs: []string{"fact"},
			}},
		},
		Numbers:       []SceneNumber{{ID: "num", BoundCharacterIDs: []string{"c"}}},
		Variables:     []SceneVariable{{ID: "var", Allowed: []string{"a"}}},
		GlobalActions: []SceneAction{{ID: "gact", Requires: map[string]string{"k": "v"}}},
		PresetEvents: []SceneEvent{{
			ID:           "event",
			Requires:     map[string]string{"k": "v"},
			Effects:      map[string]string{"e": "v"},
			NumberDeltas: map[string]int{"n": 1},
			Slots:        []DaySlot{SlotMorning},
		}},
		Mailbox:           []PhoneMessage{{ID: "m"}},
		Moments:           []MomentPost{{ID: "p", LikedBy: []string{"c"}, Comments: []MomentComment{{ID: "cm"}}}},
		BackgroundRecords: []BackgroundRecord{{ID: "b", ParticipantIDs: []string{"c"}}},
		StoryArcs: []StoryArc{{
			ID:     "arc",
			Stages: []ArcStage{{ID: "stage", Condition: &ArcCondition{MinValue: &minValue}}},
		}},
		DialogueTopics:   []DialogueTopic{{ID: "topic"}},
		ResolvedEventIDs: []string{"event"},
		TimeLockEventIDs: []string{"event"},
	}
	clone := CloneWorld(src)
	clone.Locations[0].HidingSpots[0].ID = "changed"
	clone.Locations[0].Actions[0].Requires["r"] = "changed"
	clone.CharacterStates["c"] = CharacterState{LocationID: "changed"}
	clone.Facts[0].Witnesses[0] = "changed"
	*clone.Facts[0].ExpiresDay = 99
	clone.Relationships.Dimensions[0].Levels[0].Name = "changed"
	clone.Relationships.Edges[0].Values["dim"] = 9
	clone.Numbers[0].BoundCharacterIDs[0] = "changed"
	clone.Variables[0].Allowed[0] = "changed"
	clone.GlobalActions[0].Requires["k"] = "changed"
	clone.PresetEvents[0].Slots[0] = SlotNight
	clone.Moments[0].LikedBy[0] = "changed"
	clone.BackgroundRecords[0].ParticipantIDs[0] = "changed"
	*clone.StoryArcs[0].Stages[0].Condition.MinValue = 99
	clone.DialogueTopics[0].ID = "changed"
	clone.ResolvedEventIDs[0] = "changed"

	cleanupEqual(t, "location hiding spot", src.Locations[0].HidingSpots[0].ID, "h")
	cleanupEqual(t, "location action requires", src.Locations[0].Actions[0].Requires["r"], "1")
	cleanupEqual(t, "character state", src.CharacterStates["c"].LocationID, "loc")
	cleanupEqual(t, "fact witness", src.Facts[0].Witnesses[0], "w")
	cleanupEqual(t, "fact expires", *src.Facts[0].ExpiresDay, 9)
	cleanupEqual(t, "relationship level", src.Relationships.Dimensions[0].Levels[0].Name, "lv")
	cleanupEqual(t, "relationship edge value", src.Relationships.Edges[0].Values["dim"], 1)
	cleanupEqual(t, "number binding", src.Numbers[0].BoundCharacterIDs[0], "c")
	cleanupEqual(t, "variable allowed", src.Variables[0].Allowed[0], "a")
	cleanupEqual(t, "global action requires", src.GlobalActions[0].Requires["k"], "v")
	cleanupEqual(t, "preset event slot", src.PresetEvents[0].Slots[0], SlotMorning)
	cleanupEqual(t, "moment liked by", src.Moments[0].LikedBy[0], "c")
	cleanupEqual(t, "background participant", src.BackgroundRecords[0].ParticipantIDs[0], "c")
	cleanupEqual(t, "story arc condition", *src.StoryArcs[0].Stages[0].Condition.MinValue, 4)
	cleanupEqual(t, "dialogue topic", src.DialogueTopics[0].ID, "topic")
	cleanupEqual(t, "resolved event", src.ResolvedEventIDs[0], "event")

	zero := World{}
	zeroClone := CloneWorld(zero)
	cleanupEqual(t, "zero source locations", zero.Locations == nil, true)
	cleanupEqual(t, "zero clone locations", zeroClone.Locations == nil, false)
	cleanupEqual(t, "zero clone states", zeroClone.CharacterStates == nil, false)
}

func TestBaselineEncodeArchiveV2(t *testing.T) {
	before := World{Locations: []Location{{ID: "loc2"}}}
	after := World{Locations: []Location{{ID: "loc3"}}}
	archive := Archive{
		FormatVersion: ArchiveFormatV2,
		ActiveID:      "s1",
		World:         World{Locations: []Location{{ID: "loc1"}}},
		Sessions: []Session{
			{
				ID:                "s1",
				Title:             "一",
				PlayerCharacterID: "p1",
				World:             World{Locations: []Location{{ID: "loc1"}}},
				Turns: []Turn{{
					ID:          "t1",
					Input:       "in",
					BeforeWorld: &before,
					Variants:    []TurnVariant{{ID: "v1", Narration: "alt", AfterWorld: &after}},
				}},
			},
			{ID: "s2", World: World{}},
		},
	}
	raw, err := encodeArchiveV2(archive)
	if err != nil {
		t.Fatalf("encodeArchiveV2() error = %v", err)
	}
	var stored storedArchiveV2
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatalf("unmarshal stored: %v", err)
	}
	cleanupEqual(t, "format", stored.FormatVersion, ArchiveFormatV2)
	cleanupEqual(t, "active", stored.ActiveID, "s1")
	if stored.World == nil || len(stored.World.Locations) != 1 || stored.World.Locations[0].ID != "loc1" {
		t.Fatalf("stored world = %+v", stored.World)
	}
	stateIDs := make([]string, 0, len(stored.States))
	for _, state := range stored.States {
		stateIDs = append(stateIDs, state.ID)
	}
	cleanupEqual(t, "state order", stateIDs, []string{"world:s1", "before:s1:t1", "var:s1:v1", "world:s2"})
	if stored.Sessions[0].WorldStateID != "world:s1" || stored.Sessions[0].Turns[0].BeforeStateID != "before:s1:t1" {
		t.Fatalf("state references = %+v", stored.Sessions[0])
	}
	if len(stored.Sessions[0].Turns[0].Variants) != 1 || stored.Sessions[0].Turns[0].Variants[0].AfterStateID != "var:s1:v1" {
		t.Fatalf("variant state reference = %+v", stored.Sessions[0].Turns[0].Variants)
	}
	for _, state := range stored.States {
		if strings.TrimSpace(state.Payload) == "" {
			t.Fatalf("state %s payload empty", state.ID)
		}
	}
}

func TestBaselineDecodeAndroidArchiveV1(t *testing.T) {
	input := `{
		"activeId":"s1",
		"sessions":[{
			"id":"s1","playerName":"玩家","playerCardId":"p1","revision":3,
			"world":{
				"clock":{"year":1,"month":4,"day":2,"slot":"afternoon"},
				"playerLocationId":"loc1",
				"locations":[{"id":"loc1","name":"起点"},{"id":"loc2","name":"终点"}],
				"facts":{"f1":"事实一"},
				"numbers":{"hp":5},
				"variableValues":{"v1":"a"},
				"mailbox":{"messages":[{"id":"m1","sender":"s","recipient":"r","text":"hi","time":"t"}]},
				"routes":[{"fromId":"loc1","toId":"loc2","slotCost":2}]
			},
			"turns":[{
				"id":"t1","input":"走","reply":"到了","summary":"摘要","locked":true,
				"before":{"facts":{"f2":"之前"},"numbers":{"hp":4}},
				"variants":[{"id":"v1","reply":"另一","after":{"facts":{"f3":"之后"}}}],
				"activeVariantIndex":1
			}]
		}]
	}`
	archive, err := decodeAndroidArchiveV1([]byte(input))
	cleanupEqual(t, "decode error", err, error(nil))
	cleanupEqual(t, "format", archive.FormatVersion, ArchiveFormatV1)
	cleanupEqual(t, "active", archive.ActiveID, "s1")
	cleanupEqual(t, "sessions", len(archive.Sessions), 1)
	session := archive.Sessions[0]
	cleanupEqual(t, "session id", session.ID, "s1")
	cleanupEqual(t, "session title", session.Title, "玩家")
	cleanupEqual(t, "session player", session.PlayerCharacterID, "p1")
	cleanupEqual(t, "session revision", session.Revision, int64(3))
	cleanupEqual(t, "world facts", session.World.Facts, []WorldFact{
		{ID: "f1", Type: "fact", Summary: "事实一", Visibility: FactPublic, Authority: FactLegacy, Status: FactActive},
	})
	cleanupEqual(t, "world numbers", session.World.Numbers, []SceneNumber{{ID: "hp", Name: "hp", Value: 5, Initial: 5}})
	cleanupEqual(t, "world variables", session.World.Variables, []SceneVariable{{ID: "v1", Name: "v1", Value: "a", Initial: "a"}})
	cleanupEqual(t, "world mailbox", session.World.Mailbox, []PhoneMessage{{ID: "m1", Sender: "s", Recipient: "r", Text: "hi", Time: "t"}})
	cleanupEqual(t, "routes", session.World.Routes, []Route{{FromID: "loc1", ToID: "loc2", CostSlots: 2}})
	cleanupEqual(t, "turns", len(session.Turns), 1)
	turn := session.Turns[0]
	cleanupEqual(t, "turn id", turn.ID, "t1")
	cleanupEqual(t, "turn input", turn.Input, "走")
	cleanupEqual(t, "turn narration", turn.Narration, "到了")
	cleanupEqual(t, "turn locked", turn.Locked, true)
	cleanupEqual(t, "turn variant index", turn.ActiveVariantIndex, 1)
	cleanupEqual(t, "before world facts", turn.BeforeWorld.Facts, []WorldFact{
		{ID: "f2", Type: "fact", Summary: "之前", Visibility: FactPublic, Authority: FactLegacy, Status: FactActive},
	})
	cleanupEqual(t, "variant count", len(turn.Variants), 1)
	cleanupEqual(t, "variant id", turn.Variants[0].ID, "v1")
	cleanupEqual(t, "after world facts", turn.Variants[0].AfterWorld.Facts, []WorldFact{
		{ID: "f3", Type: "fact", Summary: "之后", Visibility: FactPublic, Authority: FactLegacy, Status: FactActive},
	})

	_, err = decodeAndroidArchiveV1([]byte(`[]`))
	cleanupEqual(t, "corrupted error", errors.Is(err, ErrCorruptedArchive), true)
}

func TestBaselineArcConditionMatches(t *testing.T) {
	min5 := 5
	min6 := 6
	world := World{
		Clock:            WorldClock{Slot: SlotAfternoon},
		PlayerLocationID: "loc1",
		Numbers:          []SceneNumber{{ID: "n1", Value: 5}},
		Variables:        []SceneVariable{{ID: "v1", Value: "open"}},
	}
	tests := []struct {
		name string
		cond *ArcCondition
		want bool
	}{
		{name: "nil", cond: nil, want: false},
		{name: "empty", cond: &ArcCondition{}, want: false},
		{name: "slot match", cond: &ArcCondition{Slot: SlotAfternoon}, want: true},
		{name: "slot mismatch", cond: &ArcCondition{Slot: SlotNight}, want: false},
		{name: "location trimmed match", cond: &ArcCondition{LocationID: " loc1 "}, want: true},
		{name: "location mismatch", cond: &ArcCondition{LocationID: "loc2"}, want: false},
		{name: "number exists", cond: &ArcCondition{NumberID: " n1 "}, want: true},
		{name: "number min equal", cond: &ArcCondition{NumberID: "n1", MinValue: &min5}, want: true},
		{name: "number min fail", cond: &ArcCondition{NumberID: "n1", MinValue: &min6}, want: false},
		{name: "number missing", cond: &ArcCondition{NumberID: "missing"}, want: false},
		{name: "min without number id", cond: &ArcCondition{MinValue: &min5}, want: false},
		{name: "variable match", cond: &ArcCondition{VarKey: " v1 ", VarValue: "open"}, want: true},
		{name: "variable mismatch", cond: &ArcCondition{VarKey: "v1", VarValue: "closed"}, want: false},
		{name: "variable missing", cond: &ArcCondition{VarKey: "missing", VarValue: "open"}, want: false},
		{name: "combined match", cond: &ArcCondition{Slot: SlotAfternoon, LocationID: "loc1"}, want: true},
		{name: "combined mismatch", cond: &ArcCondition{Slot: SlotNight, LocationID: "loc1"}, want: false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cleanupEqual(t, "arcConditionMatches", arcConditionMatches(world, testCase.cond), testCase.want)
		})
	}
}

func TestBaselineAdvanceCharacterSchedules(t *testing.T) {
	if got := AdvanceCharacterSchedules(nil, nil); got != nil {
		t.Fatalf("nil world changes = %#v, want nil", got)
	}
	world := World{
		Clock: WorldClock{Year: 1, Month: 4, Day: 1, Slot: SlotMorning},
		Locations: []Location{
			{ID: "loc1", Name: "旧地点"},
			{ID: "loc2", Name: "新地点"},
		},
		CharacterStates: map[string]CharacterState{
			"c1": {LocationID: "loc1", DailyActivity: "旧活动"},
			"c2": {LocationID: "loc1", Deceased: true},
			"c3": {LocationID: "loc1", Locked: true},
			"c4": {LocationID: "loc1", DailyActivity: "旧活动"},
			"c5": {LocationID: "loc1", DailyActivity: "旧活动"},
			"c6": {LocationID: "loc1", DailyActivity: "旧活动"},
		},
	}
	cards := []models.CharacterCard{
		{ID: "c1", Name: "小满", Schedule: []models.CharacterScheduleSlot{
			{Slot: "清晨", LocationID: " loc2 ", Activity: " 读书 "},
		}},
		{ID: "c2", Name: "逝者", Schedule: []models.CharacterScheduleSlot{
			{Slot: "morning", LocationID: "loc2", Activity: "读书"},
		}},
		{ID: "c3", Name: "锁者", Schedule: []models.CharacterScheduleSlot{
			{Slot: "morning", LocationID: "loc2", Activity: "读书"},
		}},
		{ID: "c4", Name: "不动", Schedule: []models.CharacterScheduleSlot{
			{Slot: "morning", LocationID: "loc1", Activity: "旧活动"},
		}},
		{ID: "c5", Name: "", Schedule: []models.CharacterScheduleSlot{
			{Slot: "morning", Activity: "散步"},
		}},
		{ID: "c6", Name: "阿舟", Schedule: []models.CharacterScheduleSlot{
			{Slot: "morning", LocationID: "loc2"},
		}},
		{ID: "c7", Name: "关闭", Enabled: new(false), Schedule: []models.CharacterScheduleSlot{
			{Slot: "morning", LocationID: "loc2", Activity: "读书"},
		}},
	}
	changes := AdvanceCharacterSchedules(&world, cards)
	cleanupEqual(t, "changes", changes, []string{
		"小满前往新地点（读书）",
		"c5正在散步",
		"阿舟前往新地点",
	})
	cleanupEqual(t, "c1 state", world.CharacterStates["c1"], CharacterState{LocationID: "loc2", DailyActivity: "读书"})
	cleanupEqual(t, "c2 state", world.CharacterStates["c2"], CharacterState{LocationID: "loc1", Deceased: true})
	cleanupEqual(t, "c3 state", world.CharacterStates["c3"], CharacterState{LocationID: "loc1", Locked: true})
	cleanupEqual(t, "c5 state", world.CharacterStates["c5"], CharacterState{LocationID: "loc1", DailyActivity: "散步"})
	if len(world.BackgroundRecords) != 3 {
		t.Fatalf("background records = %d, want 3", len(world.BackgroundRecords))
	}
	record := world.BackgroundRecords[0]
	if record.Time != "第1年4月1日 上午" || record.LocationID != "loc2" || record.Summary != "小满前往新地点（读书）" ||
		record.Kind != "schedule" || !reflect.DeepEqual(record.ParticipantIDs, []string{"c1"}) {
		t.Fatalf("record = %+v", record)
	}
	if suffix := strings.TrimPrefix(record.ID, "sched:"); suffix == record.ID || len(suffix) != 8 {
		t.Fatalf("record id = %q, want sched:+8 chars", record.ID)
	}
}

func TestBaselineBootstrapWorldFromBook(t *testing.T) {
	book := models.WorldBook{
		Setting: " 世界背景 ",
		Characters: []models.CharacterCard{
			{
				ID:            "c1",
				Name:          "小满",
				InitialIntent: " 探索 ",
				Schedule: []models.CharacterScheduleSlot{
					{Slot: "night", LocationID: "loc:night", Activity: "睡觉"},
					{Slot: "清晨", LocationID: "loc:lab", Activity: " 实验 "},
				},
			},
			{ID: "c2", Name: "阿舟"},
			{ID: "c3", Name: "关闭", Enabled: new(false)},
		},
		Events: []models.EventCard{{ID: "e1", Title: "宴会", Development: "发生了什么"}},
	}
	world := BootstrapWorldFromBook(" 小镇 ", book)
	if !world.Enabled || world.StartLocationID != "loc:main" || world.PlayerLocationID != "loc:main" {
		t.Fatalf("identity fields = %+v", world)
	}
	cleanupEqual(t, "global rules", world.GlobalRules, "世界背景")
	cleanupEqual(t, "clock", world.Clock, WorldClock{Year: 1, Month: 4, Day: 1, Slot: SlotMorning})
	if len(world.Locations) != 2 || world.Locations[0].ID != "loc:main" || world.Locations[0].Name != "小镇" ||
		world.Locations[1].ID != "loc:lab" || world.Locations[1].Name != "loc:lab" {
		t.Fatalf("locations = %+v", world.Locations)
	}
	cleanupEqual(t, "relationship count", len(world.Relationships.Dimensions), 2)
	cleanupEqual(t, "affection", world.Relationships.Dimensions[0],
		RelationshipDimension{ID: "affection", Name: "好感", Initial: 0, Min: -100, Max: 100, MaxStep: 10})
	cleanupEqual(t, "trust", world.Relationships.Dimensions[1],
		RelationshipDimension{ID: "trust", Name: "信任", Initial: 0, Min: -100, Max: 100, MaxStep: 10})
	if len(world.CharacterStates) != 2 {
		t.Fatalf("states = %+v", world.CharacterStates)
	}
	cleanupEqual(t, "c1 state", world.CharacterStates["c1"],
		CharacterState{LocationID: "loc:lab", CurrentIntent: "探索", DailyActivity: "实验"})
	cleanupEqual(t, "c2 state", world.CharacterStates["c2"],
		CharacterState{LocationID: "loc:main"})
	cleanupEqual(t, "events", world.PresetEvents, []SceneEvent{
		{ID: "evt:e1", Label: "宴会", Summary: "发生了什么", LocationID: "loc:main", Public: false},
	})
	if world.Routes == nil || world.Facts == nil || world.Numbers == nil || world.DialogueTopics == nil {
		t.Fatalf("world not normalized: %+v", world)
	}

	emptyTitle := BootstrapWorldFromBook("   ", models.WorldBook{})
	cleanupEqual(t, "default location name", emptyTitle.Locations[0].Name, "主场景")
}

func TestBaselineMergeExtractedMap(t *testing.T) {
	MergeExtractedMap(nil, []Location{{ID: "a"}}, []Route{{FromID: "a", ToID: "b"}})

	world := World{
		Locations: []Location{{ID: "a"}, {ID: "b"}},
		Routes:    []Route{{FromID: "a", ToID: "b", CostSlots: 2}},
	}
	locs := []Location{
		{ID: " a "},
		{ID: " c ", Name: "C"},
		{ID: " "},
	}
	routes := []Route{
		{FromID: " a ", ToID: " c ", CostSlots: -3},
		{FromID: "a", ToID: "b"},
		{FromID: "a", ToID: "a"},
		{FromID: "a", ToID: "missing"},
		{FromID: "missing", ToID: "c"},
		{FromID: "a", ToID: "c", CostSlots: 5},
	}
	MergeExtractedMap(&world, locs, routes)
	cleanupEqual(t, "locations", world.Locations, []Location{{ID: "a"}, {ID: "b"}, {ID: "c", Name: "C"}})
	cleanupEqual(t, "routes", world.Routes, []Route{
		{FromID: "a", ToID: "b", CostSlots: 2},
		{FromID: "a", ToID: "c", CostSlots: 0},
	})
}

func TestBaselineBuildNPCMessages(t *testing.T) {
	world := World{
		Clock:            WorldClock{Year: 1, Month: 4, Day: 1, Slot: SlotMorning},
		PlayerLocationID: "loc1",
		Locations:        []Location{{ID: "loc1", Name: "图书馆"}},
		Facts: []WorldFact{
			{ID: "f1", Summary: "公开线索", Visibility: FactPublic, Status: FactActive},
			{ID: "f2", Summary: "私有线索", Visibility: FactPrivate, Status: FactActive},
		},
		CharacterStates: map[string]CharacterState{
			"npc": {
				LocationID:    "loc1",
				Mood:          "警觉",
				CurrentIntent: "观察",
				KnownFactIDs:  []string{"f2"},
			},
		},
		Mailbox: []PhoneMessage{
			{Time: "上午", Sender: "npc", Recipient: "player", Text: "你好"},
			{Time: "上午", Sender: "other", Recipient: "player", Text: "无关"},
		},
		DialogueTopics: []DialogueTopic{
			{ID: "t1", CharacterID: "npc", Title: "线索", Status: "OPEN"},
			{ID: "t2", CharacterID: "npc", Title: "已结", Status: "RESOLVED"},
			{ID: "t3", CharacterID: "other", Title: "别人", Status: "OPEN"},
		},
	}
	card := models.CharacterCard{
		ID:               "npc",
		Name:             "阿舟",
		Identity:         "身份",
		Personality:      "性格",
		Voice:            "声音",
		Goals:            "目标",
		Boundaries:       "边界",
		PortraitVariants: []models.PortraitVariant{{Label: "笑", Trigger: "开心"}},
	}
	msgs, err := BuildNPCMessages(Session{World: world}, card, "phone", " 你好 ")
	if err != nil {
		t.Fatalf("BuildNPCMessages() error = %v", err)
	}
	if len(msgs) != 2 || msgs[0].Role != "system" || msgs[1].Role != "user" {
		t.Fatalf("messages = %+v", msgs)
	}
	user := msgs[1].Content
	orderedParts := []string{
		"虚拟时间：第1年4月1日 上午",
		"渠道：phone",
		"人物：阿舟 · 身份 · 性格 · 声音",
		"目标：目标；边界：边界",
		"你当前心情：警觉；意图：观察",
		"可用差分立绘（满足触发条件时在台词最开头加 [立绘:名称]，否则不加使用常规立绘）：笑(开心)",
		"本人已知事实：",
		"- f1：公开线索",
		"- f2：私有线索",
		"本人手机聊天记录：",
		"- [上午] npc：你好",
		"你当前的未结话题：",
		"- [t1] 线索（OPEN）",
		"你所在：图书馆",
		"对方说：你好",
	}
	prev := -1
	for _, part := range orderedParts {
		idx := strings.Index(user, part)
		if idx < 0 {
			t.Fatalf("user prompt missing %q:\n%s", part, user)
		}
		if idx <= prev {
			t.Fatalf("user prompt section out of order %q at %d (prev %d)", part, idx, prev)
		}
		prev = idx
	}
	if strings.Contains(user, "无关") || strings.Contains(user, "t2") || strings.Contains(user, "t3") {
		t.Fatalf("user prompt contains filtered content:\n%s", user)
	}

	faceMsgs, err := BuildNPCMessages(Session{World: world}, card, "", "你好")
	if err != nil {
		t.Fatalf("face-to-face error = %v", err)
	}
	if !strings.Contains(faceMsgs[1].Content, "渠道：face_to_face") || strings.Contains(faceMsgs[1].Content, "本人手机聊天记录") {
		t.Fatalf("face-to-face prompt = %s", faceMsgs[1].Content)
	}
}

func TestBaselineBuildTransitionPredictionMessages(t *testing.T) {
	world := World{
		Clock:            WorldClock{Year: 1, Month: 4, Day: 1, Slot: SlotAfternoon},
		PlayerLocationID: "loc1",
		Locations: []Location{
			{ID: "loc1", Name: "起点"},
			{ID: "loc2", Name: "终点"},
		},
		CharacterStates: map[string]CharacterState{
			"c1": {LocationID: "loc1", Mood: "平静", DailyActivity: "看书"},
			"c2": {LocationID: "loc1", Mood: "无关"},
			"c3": {LocationID: "loc1", Deceased: true},
		},
		StoryArcs: []StoryArc{{
			ID:               "arc1",
			Title:            "主线",
			Status:           "ACTIVE",
			ActiveStageIndex: 0,
			Stages:           []ArcStage{{ID: "st1", Title: "开始", Goal: "旅途"}},
		}},
	}
	chars := []models.CharacterCard{
		{ID: "c1", Name: "小满"},
		{ID: "c2", Name: "关闭", Enabled: new(false)},
		{ID: "c3", Name: "逝者"},
	}
	session := Session{
		World:             world,
		PendingTransition: &PendingTransition{Reason: " 等待 "},
	}
	req := TransitionRequest{DestinationID: " loc2 ", AdvanceSlots: -2, Resume: true}
	msgs, err := BuildTransitionPredictionMessages(session, req, chars)
	if err != nil {
		t.Fatalf("BuildTransitionPredictionMessages() error = %v", err)
	}
	if len(msgs) != 2 || msgs[0].Role != "system" || msgs[1].Role != "user" {
		t.Fatalf("messages = %+v", msgs)
	}
	user := msgs[1].Content
	orderedParts := []string{
		"当前时间：第1年4月1日 下午",
		"当前地点：起点（ID=loc1）",
		"目标地点：终点（ID=loc2）",
		"计划推进时段：0",
		"本次为续接之前暂停的转场（继续前往）。",
		"此前暂停原因：等待",
		"可用地点：",
		"- 起点（ID=loc1）",
		"- 终点（ID=loc2）",
		"相关角色：",
		"- 小满（ID=c1，所在=起点，心情=平静，活动=看书）",
		"当前活跃剧情弧：",
		"- 主线：开始（目标：旅途）",
	}
	prev := -1
	for _, part := range orderedParts {
		idx := strings.Index(user, part)
		if idx < 0 {
			t.Fatalf("transition prompt missing %q:\n%s", part, user)
		}
		if idx <= prev {
			t.Fatalf("transition prompt out of order %q at %d (prev %d)", part, idx, prev)
		}
		prev = idx
	}
	if strings.Contains(user, "关闭") || strings.Contains(user, "逝者") {
		t.Fatalf("transition prompt contains filtered character:\n%s", user)
	}
}

func TestBaselineParseNPCReply(t *testing.T) {
	tests := []struct {
		name      string
		raw       string
		wantText  string
		wantTag   string
		wantMood  string
		wantTopic string
	}{
		{name: "plain", raw: " 你好 ", wantText: "你好"},
		{name: "halfwidth tag", raw: "[立绘: calm ] 你好", wantText: "你好", wantTag: "calm"},
		{name: "fullwidth tag and state", raw: "[立绘：微笑] 你好 {\"selfState\":{\"mood\":\"平静\"}}", wantText: "你好", wantTag: "微笑", wantMood: "平静"},
		{
			name:      "two trailing blocks",
			raw:       "你好 {\"topic\":{\"ref\":\"t1\",\"act\":\"ask\"}} {\"selfState\":{\"mood\":\"平静\"}}",
			wantText:  "你好",
			wantMood:  "平静",
			wantTopic: "t1",
		},
		{name: "combined block", raw: "你好 {\"selfState\":{\"mood\":\"x\"},\"topic\":{\"ref\":\"t\"}}", wantText: "你好", wantMood: "x", wantTopic: "t"},
		{name: "duplicate state keeps last parsed", raw: "你好 {\"selfState\":{\"mood\":\"a\"}} {\"selfState\":{\"mood\":\"b\"}}", wantText: "你好", wantMood: "b"},
		{name: "unknown json kept", raw: "你好 {\"foo\":1}", wantText: "你好 {\"foo\":1}"},
		{name: "unmatched brace kept", raw: "你好 }", wantText: "你好 }"},
		{name: "escaped brace in state", raw: "你好 {\"selfState\":{\"mood\":\"a\\\"}\\\"b\"}}", wantText: "你好", wantMood: "a\"}\"b"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			reply := ParseNPCReply(testCase.raw)
			cleanupEqual(t, "text", reply.Text, testCase.wantText)
			cleanupEqual(t, "portrait", reply.PortraitVariant, testCase.wantTag)
			gotMood, gotTopic := "", ""
			if reply.SelfState != nil {
				gotMood = reply.SelfState.Mood
			}
			if reply.Topic != nil {
				gotTopic = reply.Topic.Ref
			}
			cleanupEqual(t, "mood", gotMood, testCase.wantMood)
			cleanupEqual(t, "topic", gotTopic, testCase.wantTopic)
		})
	}
}

func TestBaselineFindMatchingOpenBrace(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{input: "{}", want: 0},
		{input: `{"a":{"b":1}}`, want: 0},
		{input: `abc{"x":"}"}`, want: 3},
		{input: `abc}`, want: -1},
		{input: `{"a":"\"}\""}`, want: 0},
		{input: "", want: -1},
	}
	for _, testCase := range tests {
		cleanupEqual(t, testCase.input, findMatchingOpenBrace(testCase.input), testCase.want)
	}
}
