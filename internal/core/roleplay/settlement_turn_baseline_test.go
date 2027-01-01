package roleplay_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
)

func assertEqual[T comparable](t *testing.T, label string, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("%s = %v, want %v", label, got, want)
	}
}

func assertDeepEqual(t *testing.T, label string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s = %#v, want %#v", label, got, want)
	}
}

func assertStrings(t *testing.T, label string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("%s = %q, want %q", label, got, want)
	}
}

func assertContains(t *testing.T, label string, got []string, want string) {
	t.Helper()
	if !slices.Contains(got, want) {
		t.Fatalf("%s missing %q: %q", label, want, got)
	}
}

func assertNotContains(t *testing.T, label string, got []string, want string) {
	t.Helper()
	if slices.Contains(got, want) {
		t.Fatalf("%s unexpectedly contains %q", label, want)
	}
}

func assertHexID(t *testing.T, label, id, prefix string) {
	t.Helper()
	suffix := strings.TrimPrefix(id, prefix)
	if suffix == id || len(suffix) != 8 {
		t.Fatalf("%s = %q, want %q + 8 hex chars", label, id, prefix)
	}
	if strings.Trim(suffix, "0123456789abcdef") != "" {
		t.Fatalf("%s suffix %q is not lowercase hex", label, suffix)
	}
}

func assertUUID(t *testing.T, label, id string) {
	t.Helper()
	parts := strings.Split(id, "-")
	if len(parts) != 5 {
		t.Fatalf("%s = %q, want uuid", label, id)
	}
	lengths := []int{8, 4, 4, 4, 12}
	for i, part := range parts {
		if len(part) != lengths[i] || strings.Trim(part, "0123456789abcdef") != "" {
			t.Fatalf("%s = %q, want lowercase hex uuid", label, id)
		}
	}
}

func parseProposal(t *testing.T, raw string) roleplay.DirectorProposal {
	t.Helper()
	proposal, err := roleplay.ParseDirectorProposal(raw)
	if err != nil {
		t.Fatalf("ParseDirectorProposal: %v", err)
	}
	return proposal
}

func settleWorld() roleplay.World {
	return roleplay.World{
		Enabled:          true,
		Clock:            roleplay.WorldClock{Year: 1, Month: 4, Day: 2, Slot: roleplay.SlotAfternoon},
		PlayerLocationID: "a",
		Locations: []roleplay.Location{
			{ID: "root"},
			{ID: "a", Name: "Alpha", ParentID: "root", Facilities: []roleplay.Facility{{ID: "fac1"}, {ID: "fac2"}}},
			{ID: "b", Name: "Beta", ParentID: "root"},
			{ID: "c", Name: "Gamma", ParentID: "b"},
		},
		CharacterStates: map[string]roleplay.CharacterState{
			"alive": {LocationID: "a", KnownFactIDs: []string{"f1", "f2"}},
			"dead":  {LocationID: "a", Deceased: true, KnownFactIDs: []string{"f1"}},
			"far":   {LocationID: "c", KnownFactIDs: []string{"k1", "k2"}},
			"same":  {LocationID: "a"},
			"adj":   {LocationID: "b"},
			"npc":   {LocationID: "a", DailyActivity: "休息"},
		},
	}
}

func settleChars() []models.CharacterCard {
	return []models.CharacterCard{
		{ID: "alive", Name: "小满"},
		{ID: "dead", Name: "亡者"},
		{ID: "far", Name: "远客"},
		{ID: "nanashi"},
		{ID: "npc", Name: "小满", Schedule: []models.CharacterScheduleSlot{{Slot: "AFTERNOON", LocationID: "b", Activity: "巡逻"}}},
	}
}

func settleSession() roleplay.Session {
	return roleplay.Session{ID: "session-1", Revision: 4, World: settleWorld()}
}

func assertWorldNormalized(t *testing.T, world roleplay.World) {
	t.Helper()
	assertEqual(t, "clock", world.Clock, roleplay.WorldClock{Year: 1, Month: 4, Day: 1, Slot: roleplay.SlotMorning})
	nils := map[string]bool{
		"locations": world.Locations == nil, "routes": world.Routes == nil,
		"states": world.CharacterStates == nil, "facts": world.Facts == nil,
		"dimensions": world.Relationships.Dimensions == nil, "edges": world.Relationships.Edges == nil,
		"numbers": world.Numbers == nil, "variables": world.Variables == nil,
		"actions": world.GlobalActions == nil, "events": world.PresetEvents == nil,
		"mailbox": world.Mailbox == nil, "moments": world.Moments == nil,
		"records": world.BackgroundRecords == nil, "arcs": world.StoryArcs == nil,
		"topics": world.DialogueTopics == nil,
	}
	for name, isNil := range nils {
		if isNil {
			t.Fatalf("%s is nil after Normalize", name)
		}
	}
}

func numberValues(numbers []roleplay.SceneNumber) []int {
	values := make([]int, len(numbers))
	for i := range numbers {
		values[i] = numbers[i].Value
	}
	return values
}

func variableValues(vars []roleplay.SceneVariable) []string {
	values := make([]string, len(vars))
	for i := range vars {
		values[i] = vars[i].Value
	}
	return values
}

func factIDs(facts []roleplay.WorldFact) []string {
	ids := make([]string, len(facts))
	for i := range facts {
		ids[i] = facts[i].ID
	}
	return ids
}

func backgroundRecords(n int) []roleplay.BackgroundRecord {
	records := make([]roleplay.BackgroundRecord, n)
	for i := range records {
		records[i] = roleplay.BackgroundRecord{ID: fmt.Sprintf("old-%d", i)}
	}
	return records
}

func TestSettleTurnNilSession(t *testing.T) {
	turn, result, err := roleplay.SettleTurn(nil, roleplay.TurnRequest{}, roleplay.DirectorProposal{}, nil)
	if err == nil || err.Error() != "session is nil" {
		t.Fatalf("error = %v, want session is nil", err)
	}
	assertDeepEqual(t, "turn", turn, roleplay.Turn{})
	assertDeepEqual(t, "result", result, roleplay.SettlementResult{})
}

func TestSettleTurnNormalizesWorldAndRecordsTurn(t *testing.T) {
	session := roleplay.Session{Revision: 4, World: roleplay.World{}}
	req := roleplay.TurnRequest{ID: "turn-1", Action: roleplay.ActionSpeak, ActorID: "player", Input: "hello"}
	turn, result, err := roleplay.SettleTurn(&session, req, roleplay.DirectorProposal{Narration: "  narration  "}, nil)
	if err != nil {
		t.Fatalf("SettleTurn: %v", err)
	}
	assertWorldNormalized(t, session.World)
	assertEqual(t, "turn id", turn.ID, "turn-1")
	assertEqual(t, "turn action", turn.Action, roleplay.ActionSpeak)
	assertEqual(t, "turn actor", turn.ActorID, "player")
	assertEqual(t, "turn input", turn.Input, "hello")
	assertEqual(t, "turn narration", turn.Narration, "narration")
	assertEqual(t, "result narration", result.Narration, "narration")
	if turn.Lines == nil || len(turn.Lines) != 0 {
		t.Fatalf("lines = %#v, want non-nil empty slice", turn.Lines)
	}
	if turn.CreatedAt.IsZero() || !turn.CreatedAt.Equal(session.UpdatedAt.Time) {
		t.Fatalf("createdAt = %v, updatedAt = %v", turn.CreatedAt, session.UpdatedAt)
	}
	assertEqual(t, "revision", session.Revision, int64(5))
	assertEqual(t, "turns", len(session.Turns), 1)
	assertDeepEqual(t, "recorded turn", session.Turns[0], turn)
	if result.AppliedNumberDeltas != nil {
		t.Fatalf("applied deltas = %v, want nil", result.AppliedNumberDeltas)
	}
	emptySession := roleplay.Session{}
	generated, _, err := roleplay.SettleTurn(&emptySession, roleplay.TurnRequest{}, roleplay.DirectorProposal{}, nil)
	if err != nil {
		t.Fatalf("SettleTurn generated id: %v", err)
	}
	assertUUID(t, "generated turn id", generated.ID)
}

func TestSettleTurnSpeakersAndLines(t *testing.T) {
	session := settleSession()
	chars := append(settleChars(), models.CharacterCard{ID: "cardonly", Name: "无状态"})
	proposal := roleplay.DirectorProposal{Speakers: []roleplay.DirectorSpeaker{
		{ID: "ghost", Text: "x"},
		{ID: "dead", Text: "x"},
		{ID: "alive", BasisFactIDs: []string{" f2 ", "bad", "f1", "f2"}},
		{ID: "nanashi", Text: "   "},
		{ID: "alive", Text: " Hello "},
		{ID: "nanashi", Text: " hi "},
		{ID: "cardonly"},
	}}
	turn, result, err := roleplay.SettleTurn(&session, roleplay.TurnRequest{}, proposal, chars)
	if err != nil {
		t.Fatalf("SettleTurn: %v", err)
	}
	assertStrings(t, "rejected", result.RejectedReasons, []string{"speaker ghost not found", "speaker dead is deceased"})
	assertEqual(t, "speakers", len(result.Speakers), 5)
	assertStrings(t, "alive basis", result.Speakers[0].BasisFactIDs, []string{"f2", "f1"})
	if result.Speakers[1].BasisFactIDs != nil {
		t.Fatalf("nanashi basis = %v, want nil", result.Speakers[1].BasisFactIDs)
	}
	assertStrings(t, "second alive basis", result.Speakers[2].BasisFactIDs, nil)
	wantLines := []roleplay.Line{
		{SpeakerID: "alive", SpeakerName: "小满", Text: "Hello"},
		{SpeakerID: "nanashi", SpeakerName: "nanashi", Text: "hi"},
	}
	assertDeepEqual(t, "lines", turn.Lines, wantLines)
}

func TestSettleTurnComponents(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		want     []roleplay.Component
		rejected []string
	}{
		{
			name: "accepts five whitelisted kinds",
			raw: `{"components":[
				{"component":" message ","title":" 标题 ","content":" 内容 ","referenceId":"far"},
				{"kind":"NOTICE","text":" 通知 "},
				{"component":"document","referenceId":"fac1","content":" docs "},
				{"component":"choice","text":" pick ","options":[" A ","B","   ",""]},
				{"component":"ITEM","referenceId":"fac2","content":"item"}]}`,
			want: []roleplay.Component{
				{Kind: roleplay.ComponentMessage, Title: "标题", Content: "内容", ReferenceID: "far"},
				{Kind: roleplay.ComponentNotice, Content: "通知"},
				{Kind: roleplay.ComponentDocument, Content: "docs", ReferenceID: "fac1"},
				{Kind: roleplay.ComponentChoice, Content: "pick", Options: []string{"A", "B"}},
				{Kind: roleplay.ComponentItem, Content: "item", ReferenceID: "fac2"},
			},
		},
		{
			name:     "rejects unknown kind",
			raw:      `{"components":[{"component":"TIME_SKIP","content":"x"}]}`,
			rejected: []string{"component kind TIME_SKIP rejected"},
		},
		{
			name:     "rejects choice below minimum",
			raw:      `{"components":[{"component":"CHOICE","options":["a"]}]}`,
			rejected: []string{"CHOICE component must have 2-4 options"},
		},
		{
			name:     "rejects choice above maximum",
			raw:      `{"components":[{"component":"CHOICE","options":["a","b","c","d","e"]}]}`,
			rejected: []string{"CHOICE component must have 2-4 options"},
		},
		{
			name:     "rejects choice after trimming blanks",
			raw:      `{"components":[{"component":"CHOICE","options":["a","   "," "]}]}`,
			rejected: []string{"CHOICE component must have 2-4 options"},
		},
		{
			name:     "rejects document reference outside location",
			raw:      `{"components":[{"component":"DOCUMENT","referenceId":"nope"}]}`,
			rejected: []string{"DOCUMENT reference nope not in current location"},
		},
		{
			name:     "rejects item reference outside location",
			raw:      `{"components":[{"component":"ITEM","referenceId":"nope"}]}`,
			rejected: []string{"ITEM reference nope not in current location"},
		},
		{
			name:     "rejects message sender in same scene",
			raw:      `{"components":[{"component":"MESSAGE","referenceId":"same"}]}`,
			rejected: []string{"MESSAGE sender same is in same scene"},
		},
		{
			name: "accepts message sender outside scene",
			raw:  `{"components":[{"component":"MESSAGE","content":"hi","referenceId":"nobody"}]}`,
			want: []roleplay.Component{{Kind: roleplay.ComponentMessage, Content: "hi", ReferenceID: "nobody"}},
		},
		{
			name: "accepts document without reference",
			raw:  `{"components":[{"component":"DOCUMENT","content":"d"}]}`,
			want: []roleplay.Component{{Kind: roleplay.ComponentDocument, Content: "d"}},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			session := settleSession()
			proposal := parseProposal(t, testCase.raw)
			turn, result, err := roleplay.SettleTurn(&session, roleplay.TurnRequest{}, proposal, settleChars())
			if err != nil {
				t.Fatalf("SettleTurn: %v", err)
			}
			assertDeepEqual(t, "components", result.Components, testCase.want)
			assertDeepEqual(t, "turn components", turn.Components, testCase.want)
			assertStrings(t, "rejected", result.RejectedReasons, testCase.rejected)
		})
	}
}

func TestSettleTurnRelationships(t *testing.T) {
	aff := roleplay.RelationshipDimension{ID: "aff", Name: "好感", Initial: 10, Min: 0, Max: 100, MaxStep: 10}
	narrow := roleplay.RelationshipDimension{ID: "narrow", Initial: 0, Min: -2, Max: 2, MaxStep: 10}
	def := roleplay.RelationshipDimension{ID: "def", Initial: 0}
	tests := []struct {
		name         string
		dimensions   []roleplay.RelationshipDimension
		edges        []roleplay.RelationshipEdge
		changes      []roleplay.RelationshipChange
		wantApplied  []roleplay.RelationshipChange
		wantChanges  []string
		wantRejected []string
		wantEdges    []roleplay.RelationshipEdge
	}{
		{
			name:       "net sum trims and merges",
			dimensions: []roleplay.RelationshipDimension{aff},
			edges:      []roleplay.RelationshipEdge{{SourceID: "alive", TargetID: "far", Values: map[string]int{"aff": 12}}},
			changes: []roleplay.RelationshipChange{
				{SourceID: " alive ", TargetID: " far ", DimensionID: " aff ", Delta: 4},
				{SourceID: "alive", TargetID: "far", DimensionID: "aff", Delta: 3, Reason: "解释"},
			},
			wantApplied: []roleplay.RelationshipChange{{SourceID: "alive", TargetID: "far", DimensionID: "aff", Delta: 7, Reason: "解释"}},
			wantChanges: []string{"小满 的好感 +7（当前 19）"},
			wantEdges:   []roleplay.RelationshipEdge{{SourceID: "alive", TargetID: "far", Values: map[string]int{"aff": 19}}},
		},
		{
			name:       "net sum exceeding max step is rejected",
			dimensions: []roleplay.RelationshipDimension{aff},
			changes: []roleplay.RelationshipChange{
				{SourceID: "alive", TargetID: "far", DimensionID: "aff", Delta: 6},
				{SourceID: "alive", TargetID: "far", DimensionID: "aff", Delta: 5},
			},
			wantRejected: []string{"relationship alive->far.aff net delta 11 exceeds maxStep 10"},
			wantEdges:    []roleplay.RelationshipEdge{},
		},
		{
			name:       "out of bounds rejects and still creates edge",
			dimensions: []roleplay.RelationshipDimension{narrow},
			changes: []roleplay.RelationshipChange{
				{SourceID: "alive", TargetID: "far", DimensionID: "narrow", Delta: -3},
				{SourceID: "alive", TargetID: "npc", DimensionID: "narrow", Delta: 3},
			},
			wantRejected: []string{
				"relationship alive->far.narrow value -3 out of [-2,2]",
				"relationship alive->npc.narrow value 3 out of [-2,2]",
			},
			wantEdges: []roleplay.RelationshipEdge{
				{SourceID: "alive", TargetID: "far", Values: map[string]int{}, Revealed: true},
				{SourceID: "alive", TargetID: "npc", Values: map[string]int{}, Revealed: true},
			},
		},
		{
			name:       "bounds accepted and zero delta applied",
			dimensions: []roleplay.RelationshipDimension{narrow},
			changes: []roleplay.RelationshipChange{
				{SourceID: "alive", TargetID: "far", DimensionID: "narrow", Delta: 2, Reason: "满"},
				{SourceID: "alive", TargetID: "npc", DimensionID: "narrow", Delta: 0},
			},
			wantApplied: []roleplay.RelationshipChange{
				{SourceID: "alive", TargetID: "far", DimensionID: "narrow", Delta: 2, Reason: "满"},
				{SourceID: "alive", TargetID: "npc", DimensionID: "narrow", Delta: 0},
			},
			wantChanges: []string{"小满 的narrow +2（当前 2）"},
			wantEdges: []roleplay.RelationshipEdge{
				{SourceID: "alive", TargetID: "far", Values: map[string]int{"narrow": 2}, Revealed: true},
				{SourceID: "alive", TargetID: "npc", Values: map[string]int{}, Revealed: true},
			},
		},
		{
			name:       "invalid endpoints and unknown dimension rejected",
			dimensions: []roleplay.RelationshipDimension{aff},
			changes: []roleplay.RelationshipChange{
				{SourceID: "", TargetID: "far", DimensionID: "aff", Delta: 1},
				{SourceID: "alive", TargetID: "alive", DimensionID: "aff", Delta: 1},
				{SourceID: "alive", TargetID: "far", DimensionID: "missing", Delta: 1},
			},
			wantRejected: []string{"invalid relationship endpoints", "invalid relationship endpoints", "unknown relationship dimension missing"},
			wantEdges:    []roleplay.RelationshipEdge{},
		},
		{
			name:       "default dimension limits",
			dimensions: []roleplay.RelationshipDimension{def},
			changes: []roleplay.RelationshipChange{
				{SourceID: "alive", TargetID: "far", DimensionID: "def", Delta: -10},
				{SourceID: "alive", TargetID: "npc", DimensionID: "def", Delta: 11},
			},
			wantApplied:  []roleplay.RelationshipChange{{SourceID: "alive", TargetID: "far", DimensionID: "def", Delta: -10}},
			wantChanges:  []string{"小满 的def -10（当前 -10）"},
			wantRejected: []string{"relationship alive->npc.def net delta 11 exceeds maxStep 10"},
			wantEdges:    []roleplay.RelationshipEdge{{SourceID: "alive", TargetID: "far", Values: map[string]int{"def": -10}, Revealed: true}},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			session := settleSession()
			session.World.Relationships = roleplay.RelationshipGraph{Dimensions: testCase.dimensions, Edges: slices.Clone(testCase.edges)}
			_, result, err := roleplay.SettleTurn(&session, roleplay.TurnRequest{}, roleplay.DirectorProposal{Relationships: testCase.changes}, settleChars())
			if err != nil {
				t.Fatalf("SettleTurn: %v", err)
			}
			assertDeepEqual(t, "applied", result.AppliedRelationships, testCase.wantApplied)
			assertStrings(t, "changes", result.Changes, testCase.wantChanges)
			assertStrings(t, "rejected", result.RejectedReasons, testCase.wantRejected)
			assertDeepEqual(t, "edges", session.World.Relationships.Edges, testCase.wantEdges)
		})
	}
}

func TestSettleTurnNumberDeltas(t *testing.T) {
	session := settleSession()
	session.World.Numbers = []roleplay.SceneNumber{
		{ID: "hp", Name: "生命", Value: 50, Min: 0, Max: 100, MaxStep: 10},
		{ID: "low", Value: 1, Min: 0, Max: 10},
		{ID: "high", Value: 9, Min: 0, Max: 10},
		{ID: "free", Value: 0},
		{ID: "stepneg", Value: 5, MaxStep: 3},
		{ID: "sat", Value: 10, Min: 0, Max: 10},
		{ID: "untouched", Value: 7, Min: 0, Max: 10},
	}
	deltas := map[string]int{"hp": 25, "low": -5, "high": 5, "free": 5, "stepneg": -10, "sat": 5, "untouched": 0, "missing": 9}
	_, result, err := roleplay.SettleTurn(&session, roleplay.TurnRequest{}, roleplay.DirectorProposal{NumberDeltas: deltas}, nil)
	if err != nil {
		t.Fatalf("SettleTurn: %v", err)
	}
	assertDeepEqual(t, "values", numberValues(session.World.Numbers), []int{60, 0, 10, 5, 2, 10, 7})
	assertDeepEqual(t, "applied", result.AppliedNumberDeltas, map[string]int{"hp": 10, "low": -1, "high": 1, "free": 5, "stepneg": -3})
	assertStrings(t, "changes", result.Changes, []string{
		"生命 +10（当前 60）", "low -1（当前 0）", "high +1（当前 10）",
		"free +5（当前 5）", "stepneg -3（当前 2）",
	})
}

func TestSettleTurnVariables(t *testing.T) {
	session := settleSession()
	session.World.Variables = []roleplay.SceneVariable{
		{ID: "weather", Name: "天气", Value: "sunny", Allowed: []string{"sunny", "rain"}},
		{ID: "mood", Value: "calm", Allowed: []string{"calm"}},
		{ID: "free", Value: "a"},
		{ID: "same", Name: "同", Value: "x", Allowed: []string{"x"}},
	}
	changes := map[string]string{"weather": "rain", "mood": "angry", "free": "b", "same": "x", "missing": "z"}
	_, result, err := roleplay.SettleTurn(&session, roleplay.TurnRequest{}, roleplay.DirectorProposal{VariableChanges: changes}, nil)
	if err != nil {
		t.Fatalf("SettleTurn: %v", err)
	}
	assertDeepEqual(t, "values", variableValues(session.World.Variables), []string{"rain", "calm", "b", "x"})
	assertStrings(t, "rejected", result.RejectedReasons, []string{`variable mood value "angry" not allowed`})
	assertContains(t, "changes", result.Changes, "天气 设为 rain")
	assertContains(t, "changes", result.Changes, "free 设为 b")
	assertNotContains(t, "changes", result.Changes, "同 设为 x")
	assertNotContains(t, "changes", result.Changes, "mood 设为 angry")
}

func TestSettleTurnCandidateFactsValidation(t *testing.T) {
	tests := []struct {
		name       string
		worldFacts []roleplay.WorldFact
		candidates []roleplay.CandidateFactProposal
		wantAdded  int
		wantReject []string
	}{
		{name: "accepts trimmed claim", candidates: []roleplay.CandidateFactProposal{{Type: " Claim ", Summary: "  new clue  "}}, wantAdded: 1},
		{name: "rejects type with raw value", candidates: []roleplay.CandidateFactProposal{{Type: " rumor ", Summary: "s"}}, wantReject: []string{`candidate fact type " rumor " rejected`}},
		{name: "rejects empty summary", candidates: []roleplay.CandidateFactProposal{{Type: "claim", Summary: "  "}}, wantReject: []string{"candidate fact summary is empty"}},
		{name: "rejects unknown location", candidates: []roleplay.CandidateFactProposal{{Type: "claim", Summary: "s", LocationID: "nowhere"}}, wantReject: []string{"candidate fact location nowhere not found"}},
		{name: "rejects duplicate existing id", worldFacts: []roleplay.WorldFact{{ID: "existing"}}, candidates: []roleplay.CandidateFactProposal{{ID: " existing ", Type: "claim", Summary: "s"}}, wantReject: []string{"duplicate fact id existing"}},
		{
			name: "rejects duplicate id later in proposal",
			candidates: []roleplay.CandidateFactProposal{
				{ID: "dup", Type: "claim", Summary: "a"},
				{ID: " dup ", Type: "claim", Summary: "b"},
			},
			wantAdded: 1, wantReject: []string{"duplicate fact id dup"},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			session := settleSession()
			session.World.Facts = testCase.worldFacts
			_, result, err := roleplay.SettleTurn(&session, roleplay.TurnRequest{}, roleplay.DirectorProposal{CandidateFacts: testCase.candidates}, nil)
			if err != nil {
				t.Fatalf("SettleTurn: %v", err)
			}
			assertEqual(t, "added", len(result.AddedFacts), testCase.wantAdded)
			assertStrings(t, "rejected", result.RejectedReasons, testCase.wantReject)
			assertEqual(t, "world facts", len(session.World.Facts), len(testCase.worldFacts)+testCase.wantAdded)
		})
	}
}

func TestSettleTurnCandidateFactFieldsAndLimit(t *testing.T) {
	expires := 5
	session := settleSession()
	session.World.Clock = roleplay.WorldClock{Year: 1, Month: 4, Day: 3, Slot: roleplay.SlotNight}
	proposal := roleplay.DirectorProposal{CandidateFacts: []roleplay.CandidateFactProposal{
		{
			ID: " fact-1 ", Type: " CLUE ", Summary: " 完整事实 ", SubjectID: "sub", TargetID: "tar",
			LocationID: "b", Witnesses: []string{"w1"}, Visibility: "public", IdempotencyKey: "key", ExpiresDay: &expires,
		},
		{Type: "claim", Summary: "默认值", Visibility: "bogus"},
	}}
	turn, result, err := roleplay.SettleTurn(&session, roleplay.TurnRequest{}, proposal, nil)
	if err != nil {
		t.Fatalf("SettleTurn: %v", err)
	}
	assertEqual(t, "added", len(result.AddedFacts), 2)
	want := roleplay.WorldFact{
		ID: "fact-1", Type: "clue", Summary: "完整事实", SubjectID: "sub", TargetID: "tar", LocationID: "b",
		Day: 3, Slot: roleplay.SlotNight, Witnesses: []string{"w1"}, Visibility: roleplay.FactPublic,
		Authority: roleplay.FactModelCandidate, Status: roleplay.FactActive, IdempotencyKey: "key", ExpiresDay: &expires,
	}
	assertDeepEqual(t, "explicit fact", result.AddedFacts[0], want)
	generated := result.AddedFacts[1]
	assertEqual(t, "generated type", generated.Type, "claim")
	assertEqual(t, "generated summary", generated.Summary, "默认值")
	assertEqual(t, "generated location", generated.LocationID, "a")
	assertEqual(t, "generated visibility", generated.Visibility, roleplay.FactPrivate)
	assertEqual(t, "generated authority", generated.Authority, roleplay.FactModelCandidate)
	assertEqual(t, "generated status", generated.Status, roleplay.FactActive)
	assertHexID(t, "generated fact id", generated.ID, "claim:")
	assertDeepEqual(t, "world facts", session.World.Facts, result.AddedFacts)
	assertDeepEqual(t, "added facts", result.AddedFacts, []roleplay.WorldFact{want, generated})
	assertContains(t, "changes", result.Changes, "新增事实：完整事实")
	assertContains(t, "changes", result.Changes, "新增事实：默认值")
	assertDeepEqual(t, "turn changes", turn.Changes, result.Changes)

	limitSession := settleSession()
	candidates := make([]roleplay.CandidateFactProposal, 6)
	for i := range candidates {
		candidates[i] = roleplay.CandidateFactProposal{ID: fmt.Sprintf("f%d", i+1), Type: "claim", Summary: fmt.Sprintf("s%d", i+1)}
	}
	_, limitResult, err := roleplay.SettleTurn(&limitSession, roleplay.TurnRequest{}, roleplay.DirectorProposal{CandidateFacts: candidates}, nil)
	if err != nil {
		t.Fatalf("SettleTurn limit: %v", err)
	}
	assertEqual(t, "limited added", len(limitResult.AddedFacts), 4)
	assertStrings(t, "limited ids", factIDs(limitResult.AddedFacts), []string{"f1", "f2", "f3", "f4"})
	assertStrings(t, "limited rejected", limitResult.RejectedReasons, nil)
	assertEqual(t, "limited world facts", len(limitSession.World.Facts), 4)
}

func TestSettleTurnSuggestedActions(t *testing.T) {
	session := settleSession()
	proposal := roleplay.DirectorProposal{SuggestedActions: []roleplay.SuggestedAction{
		{Label: " ", Description: "skip"},
		{Label: " A ", Description: " da ", AdvanceSlot: true},
		{Label: "", Description: "skip"},
		{Label: "B", AdvanceSlot: true},
		{Label: "C", Description: " dc "},
		{Label: "D"},
	}}
	turn, result, err := roleplay.SettleTurn(&session, roleplay.TurnRequest{}, proposal, nil)
	if err != nil {
		t.Fatalf("SettleTurn: %v", err)
	}
	want := []roleplay.SuggestedAction{
		{Label: "A", Description: "da"},
		{Label: "B"},
		{Label: "C", Description: "dc"},
	}
	assertDeepEqual(t, "actions", result.SuggestedActions, want)
	assertDeepEqual(t, "turn actions", turn.SuggestedActions, want)
}

func TestSettleTurnProactiveMessages(t *testing.T) {
	session := settleSession()
	session.World.CharacterStates["deadfar"] = roleplay.CharacterState{LocationID: "c", Deceased: true}
	proposal := roleplay.DirectorProposal{ProactiveMessages: []roleplay.ProactiveMessageProposal{
		{SenderID: "same", IntentTag: "试探"},
		{SenderID: "adj", IntentTag: "试探"},
		{SenderID: "deadfar", IntentTag: "试探"},
		{SenderID: "ghost", IntentTag: "试探"},
		{SenderID: " ", IntentTag: "试探"},
		{SenderID: "far", IntentTag: " "},
		{SenderID: " far ", IntentTag: " 试探 ", BasisFactIDs: []string{" k2 ", "bad", "k1", "k2"}},
		{SenderID: "far", IntentTag: "试探", BasisFactIDs: []string{"k1"}},
		{SenderID: "far", IntentTag: "其它"},
		{SenderID: "far", IntentTag: "第三"},
	}}
	_, result, err := roleplay.SettleTurn(&session, roleplay.TurnRequest{}, proposal, nil)
	if err != nil {
		t.Fatalf("SettleTurn: %v", err)
	}
	assertEqual(t, "messages", len(result.ProactiveMessages), 2)
	assertEqual(t, "first sender", result.ProactiveMessages[0].SenderID, " far ")
	assertEqual(t, "first tag", result.ProactiveMessages[0].IntentTag, " 试探 ")
	assertStrings(t, "first basis", result.ProactiveMessages[0].BasisFactIDs, []string{"k2", "k1"})
	assertEqual(t, "second sender", result.ProactiveMessages[1].SenderID, "far")
	assertEqual(t, "second tag", result.ProactiveMessages[1].IntentTag, "其它")
	if result.ProactiveMessages[1].BasisFactIDs != nil {
		t.Fatalf("second basis = %v, want nil", result.ProactiveMessages[1].BasisFactIDs)
	}
	assertStrings(t, "rejected", result.RejectedReasons, nil)
}

func TestSettleTurnBackgroundInteractions(t *testing.T) {
	session := settleSession()
	session.World.CharacterStates["n1"] = roleplay.CharacterState{LocationID: "b", KnownFactIDs: []string{"old"}}
	session.World.CharacterStates["n2"] = roleplay.CharacterState{LocationID: "b"}
	session.World.CharacterStates["dead"] = roleplay.CharacterState{LocationID: "b", Deceased: true}
	session.World.CharacterStates["inplayer"] = roleplay.CharacterState{LocationID: "a"}
	chars := append(settleChars(), models.CharacterCard{ID: "cardonly", Name: "无状态"})
	proposal := roleplay.DirectorProposal{BackgroundInteractions: []roleplay.BackgroundInteractionProposal{
		{
			ParticipantIDs: []string{" n1 ", "n1", "", "n2", "dead", "inplayer", "cardonly", "stranger"},
			LocationID:     "b", Summary: "  talk  ", Kind: "chat", EvidenceFactIDs: []string{"e1", "e2"},
		},
		{LocationID: "a", Summary: "skip player location", ParticipantIDs: []string{"n1"}},
		{LocationID: "", Summary: "skip missing location", ParticipantIDs: []string{"n1"}},
		{LocationID: "b", Summary: "   ", ParticipantIDs: []string{"n1"}},
		{LocationID: "b", Summary: "no participants", ParticipantIDs: []string{"dead", "inplayer", "stranger", " "}},
		{LocationID: "b", Summary: "second", ParticipantIDs: []string{"n2"}},
		{LocationID: "b", Summary: "third", ParticipantIDs: []string{"n1"}},
	}}
	_, result, err := roleplay.SettleTurn(&session, roleplay.TurnRequest{}, proposal, chars)
	if err != nil {
		t.Fatalf("SettleTurn: %v", err)
	}
	wantInteractions := []roleplay.BackgroundInteractionProposal{
		{ParticipantIDs: []string{"n1", "n2", "cardonly"}, LocationID: "b", Summary: "  talk  ", Kind: "chat", EvidenceFactIDs: []string{"e1", "e2"}},
		{ParticipantIDs: []string{"n2"}, LocationID: "b", Summary: "second"},
	}
	assertDeepEqual(t, "interactions", result.BackgroundInteractions, wantInteractions)
	assertEqual(t, "records", len(session.World.BackgroundRecords), 2)
	record := session.World.BackgroundRecords[0]
	assertHexID(t, "record id", record.ID, "bg:")
	assertEqual(t, "record time", record.Time, "第1年4月2日 下午")
	assertStrings(t, "record participants", record.ParticipantIDs, []string{"n1", "n2", "cardonly"})
	assertEqual(t, "record location", record.LocationID, "b")
	assertEqual(t, "record summary", record.Summary, "talk")
	assertEqual(t, "record kind", record.Kind, "chat")
	assertEqual(t, "facts", len(session.World.Facts), 2)
	fact0 := session.World.Facts[0]
	assertHexID(t, "fact0 id", fact0.ID, "bgfact:")
	fact0.ID = ""
	wantFact0 := roleplay.WorldFact{
		Type: "background", Summary: "talk", LocationID: "b", Day: 2, Slot: roleplay.SlotAfternoon,
		Witnesses: []string{"n1", "n2", "cardonly"}, Visibility: roleplay.FactPrivate,
		Authority: roleplay.FactModelCandidate, Status: roleplay.FactActive, EvidenceFactIDs: []string{"e1", "e2"},
	}
	assertDeepEqual(t, "fact0", fact0, wantFact0)
	fact1 := session.World.Facts[1]
	assertHexID(t, "fact1 id", fact1.ID, "bgfact:")
	assertDeepEqual(t, "added facts", result.AddedFacts, session.World.Facts)
	assertStrings(t, "n1 known", session.World.CharacterStates["n1"].KnownFactIDs, []string{"old", session.World.Facts[0].ID})
	assertStrings(t, "n2 known", session.World.CharacterStates["n2"].KnownFactIDs, []string{session.World.Facts[0].ID, fact1.ID})
	assertStrings(t, "cardonly known", session.World.CharacterStates["cardonly"].KnownFactIDs, []string{session.World.Facts[0].ID})
	if _, ok := session.World.CharacterStates["stranger"]; ok {
		t.Fatal("stranger should not gain a character state")
	}
}

func TestSettleTurnBackgroundRecordCap(t *testing.T) {
	session := settleSession()
	session.World.BackgroundRecords = backgroundRecords(60)
	proposal := roleplay.DirectorProposal{BackgroundInteractions: []roleplay.BackgroundInteractionProposal{{
		ParticipantIDs: []string{"far"}, LocationID: "b", Summary: "fresh",
	}}}
	_, result, err := roleplay.SettleTurn(&session, roleplay.TurnRequest{}, proposal, settleChars())
	if err != nil {
		t.Fatalf("SettleTurn: %v", err)
	}
	assertEqual(t, "records", len(session.World.BackgroundRecords), 50)
	assertEqual(t, "first record", session.World.BackgroundRecords[0].ID, "old-11")
	assertEqual(t, "fresh summary", session.World.BackgroundRecords[49].Summary, "fresh")
	assertHexID(t, "fresh id", session.World.BackgroundRecords[49].ID, "bg:")
	assertEqual(t, "interactions", len(result.BackgroundInteractions), 1)
}

func TestSettleTurnEventsAndPlanning(t *testing.T) {
	session := settleSession()
	session.World.ResolvedEventIDs = []string{"already"}
	session.World.PresetEvents = []roleplay.SceneEvent{{ID: "pre", Label: "既有"}}
	session.World.TimeLockEventIDs = []string{"stale"}
	proposal := roleplay.DirectorProposal{
		EventIDs: []string{" ev1 ", "ev1", "", "already"},
		PlannedEvents: []roleplay.PlannedEventProposal{
			{Title: " 集市 ", Summary: " 人来人往 ", LocationID: " b ", WhenLabel: " 明天 "},
			{Title: "   "},
			{Title: "第二"},
		},
		TimeLockEventIDs: []string{" ev1 ", "", "director-evt-x", "lock1", " lock1 ", "lock2", "lock3", "lock4", "lock5"},
	}
	_, result, err := roleplay.SettleTurn(&session, roleplay.TurnRequest{}, proposal, nil)
	if err != nil {
		t.Fatalf("SettleTurn: %v", err)
	}
	assertStrings(t, "world resolved", session.World.ResolvedEventIDs, []string{"already", "ev1"})
	assertStrings(t, "result resolved", result.ResolvedEventIDs, []string{"ev1"})
	assertStrings(t, "changes", result.Changes, []string{"触发事件：ev1"})
	assertEqual(t, "preset events", len(session.World.PresetEvents), 2)
	first := session.World.PresetEvents[1]
	assertHexID(t, "preset id", first.ID, "director-evt-")
	assertEqual(t, "preset label", first.Label, "集市")
	assertEqual(t, "preset summary", first.Summary, "人来人往")
	assertEqual(t, "preset location", first.LocationID, " b ")
	assertEqual(t, "preset when", first.WhenLabel, " 明天 ")
	wantLocks := []string{"lock1", "lock2", "lock3", "lock4"}
	assertStrings(t, "locks", result.TimeLockEventIDs, wantLocks)
	assertStrings(t, "world locks", session.World.TimeLockEventIDs, wantLocks)

	defaultSession := settleSession()
	defaultProposal := roleplay.DirectorProposal{PlannedEvents: []roleplay.PlannedEventProposal{{Title: "默认"}}}
	_, _, err = roleplay.SettleTurn(&defaultSession, roleplay.TurnRequest{}, defaultProposal, nil)
	if err != nil {
		t.Fatalf("SettleTurn default planned event: %v", err)
	}
	assertEqual(t, "default preset location", defaultSession.World.PresetEvents[0].LocationID, "a")
	assertEqual(t, "default preset when", defaultSession.World.PresetEvents[0].WhenLabel, "稍后")
}

func TestSettleTurnAdvanceSlot(t *testing.T) {
	morning := roleplay.WorldClock{Year: 1, Month: 4, Day: 1, Slot: roleplay.SlotMorning}
	afternoon := roleplay.WorldClock{Year: 1, Month: 4, Day: 1, Slot: roleplay.SlotAfternoon}
	tests := []struct {
		name           string
		advance        bool
		locks          []string
		wantClock      roleplay.WorldClock
		wantNPC        roleplay.CharacterState
		wantLocks      []string
		wantBackground int
		wantChanges    []string
	}{
		{
			name: "advance disabled", wantClock: morning,
			wantNPC: roleplay.CharacterState{LocationID: "a", DailyActivity: "休息"},
		},
		{
			name: "advance blocked by lock", advance: true, locks: []string{"lock1"}, wantClock: morning,
			wantNPC: roleplay.CharacterState{LocationID: "a", DailyActivity: "休息"}, wantLocks: []string{"lock1"},
		},
		{
			name: "advance runs schedule", advance: true, wantClock: afternoon,
			wantNPC: roleplay.CharacterState{LocationID: "b", DailyActivity: "巡逻"}, wantBackground: 1,
			wantChanges: []string{"时间推进至：第1年4月1日 下午", "小满前往Beta（巡逻）"},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			session := settleSession()
			session.World.Clock = morning
			session.World.TimeLockEventIDs = []string{"stale"}
			req := roleplay.TurnRequest{AdvanceSlot: testCase.advance}
			proposal := roleplay.DirectorProposal{TimeLockEventIDs: testCase.locks}
			_, result, err := roleplay.SettleTurn(&session, req, proposal, settleChars())
			if err != nil {
				t.Fatalf("SettleTurn: %v", err)
			}
			assertEqual(t, "clock", session.World.Clock, testCase.wantClock)
			assertDeepEqual(t, "npc", session.World.CharacterStates["npc"], testCase.wantNPC)
			assertStrings(t, "locks", result.TimeLockEventIDs, testCase.wantLocks)
			assertStrings(t, "world locks", session.World.TimeLockEventIDs, testCase.wantLocks)
			assertStrings(t, "changes", result.Changes, testCase.wantChanges)
			assertEqual(t, "records", len(session.World.BackgroundRecords), testCase.wantBackground)
			if testCase.wantBackground == 1 {
				record := session.World.BackgroundRecords[0]
				assertHexID(t, "schedule id", record.ID, "sched:")
				assertEqual(t, "schedule kind", record.Kind, "schedule")
				assertEqual(t, "schedule summary", record.Summary, "小满前往Beta（巡逻）")
			}
		})
	}
}

func TestSettleTurnEvaluatesStoryArcs(t *testing.T) {
	session := settleSession()
	session.World.Numbers = []roleplay.SceneNumber{{ID: "hp", Name: "生命", Value: 5, Min: 0, Max: 10}}
	session.World.Variables = []roleplay.SceneVariable{{ID: "weather", Name: "天气", Value: "sunny", Allowed: []string{"sunny", "rain"}}}
	minValue := 10
	session.World.StoryArcs = []roleplay.StoryArc{{
		ID: "arc1", Title: "主线", Status: "ACTIVE", ActiveStageIndex: 0,
		Stages: []roleplay.ArcStage{
			{ID: "s1", Title: "开始", Condition: &roleplay.ArcCondition{Slot: roleplay.SlotAfternoon, LocationID: "a"}},
			{ID: "s2", Title: "完成", Condition: &roleplay.ArcCondition{Slot: roleplay.SlotAfternoon, NumberID: "hp", MinValue: &minValue, VarKey: "weather", VarValue: "rain"}},
		},
	}}
	proposal := roleplay.DirectorProposal{NumberDeltas: map[string]int{"hp": 5}, VariableChanges: map[string]string{"weather": "rain"}}
	_, result, err := roleplay.SettleTurn(&session, roleplay.TurnRequest{}, proposal, nil)
	if err != nil {
		t.Fatalf("SettleTurn: %v", err)
	}
	assertEqual(t, "clock", session.World.Clock, roleplay.WorldClock{Year: 1, Month: 4, Day: 2, Slot: roleplay.SlotAfternoon})
	assertEqual(t, "hp", session.World.Numbers[0].Value, 10)
	assertEqual(t, "weather", session.World.Variables[0].Value, "rain")
	arc := session.World.StoryArcs[0]
	assertEqual(t, "arc status", arc.Status, "COMPLETED")
	assertEqual(t, "arc stage", arc.ActiveStageIndex, 2)
	assertStrings(t, "changes", result.Changes, []string{
		"生命 +5（当前 10）", "天气 设为 rain", "剧情弧「主线」推进至：完成", "剧情弧「主线」已完成",
	})
}
