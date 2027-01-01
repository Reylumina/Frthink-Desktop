package roleplay

import (
	"maps"
	"reflect"
	"testing"

	"frthink/internal/core/models"
)

type relationshipBaselineCase struct {
	name         string
	dimensions   []RelationshipDimension
	edges        []RelationshipEdge
	changes      []RelationshipChange
	charByID     map[string]models.CharacterCard
	wantApplied  []RelationshipChange
	wantChanges  []string
	wantRejected []string
	wantEdges    []RelationshipEdge
}

func TestBaselineApplyRelationshipChanges(t *testing.T) {
	tests := []relationshipBaselineCase{
		{
			name: "empty changes preserve graph",
			dimensions: []RelationshipDimension{
				{ID: "aff", Min: -10, Max: 10, MaxStep: 5},
			},
			edges: []RelationshipEdge{
				{SourceID: "alive", TargetID: "far", Values: map[string]int{"aff": 3}, Revealed: false},
				{SourceID: "alive", TargetID: "npc", Values: nil, Revealed: true},
			},
			wantEdges: []RelationshipEdge{
				{SourceID: "alive", TargetID: "far", Values: map[string]int{"aff": 3}, Revealed: false},
				{SourceID: "alive", TargetID: "npc", Values: nil, Revealed: true},
			},
		},
		{
			name: "zero net delta still applied without summary",
			dimensions: []RelationshipDimension{
				{ID: "aff", Initial: 2, Min: -10, Max: 10, MaxStep: 5},
			},
			edges: []RelationshipEdge{{SourceID: "alive", TargetID: "far", Values: map[string]int{"aff": 2}, Revealed: false}},
			changes: []RelationshipChange{
				{SourceID: "alive", TargetID: "far", DimensionID: "aff", Delta: 3, Reason: "加"},
				{SourceID: "alive", TargetID: "far", DimensionID: "aff", Delta: -3, Reason: "减"},
			},
			wantApplied: []RelationshipChange{
				{SourceID: "alive", TargetID: "far", DimensionID: "aff", Delta: 0, Reason: "加"},
			},
			wantEdges: []RelationshipEdge{{SourceID: "alive", TargetID: "far", Values: map[string]int{"aff": 2}, Revealed: false}},
		},
		{
			name: "merge preserves order and first nonempty reason",
			dimensions: []RelationshipDimension{
				{ID: "aff", Name: "好感", Initial: 1, Min: -10, Max: 10, MaxStep: 10},
			},
			edges: []RelationshipEdge{{SourceID: "alive", TargetID: "far", Values: nil, Revealed: false}},
			changes: []RelationshipChange{
				{SourceID: " alive ", TargetID: " far ", DimensionID: " aff ", Delta: 2, Reason: "第一次"},
				{SourceID: "alive", TargetID: "far", DimensionID: "aff", Delta: 3, Reason: "第二次"},
				{SourceID: "alive", TargetID: "npc", DimensionID: "aff", Delta: -1},
			},
			charByID: map[string]models.CharacterCard{
				"alive": {ID: "alive", Name: "小满"},
				"npc":   {ID: "npc", Name: "阿舟"},
			},
			wantApplied: []RelationshipChange{
				{SourceID: "alive", TargetID: "far", DimensionID: "aff", Delta: 5, Reason: "第一次"},
				{SourceID: "alive", TargetID: "npc", DimensionID: "aff", Delta: -1},
			},
			wantChanges: []string{
				"小满 的好感 +5（当前 6）",
				"小满 的好感 -1（当前 0）",
			},
			wantEdges: []RelationshipEdge{
				{SourceID: "alive", TargetID: "far", Values: map[string]int{"aff": 6}, Revealed: false},
				{SourceID: "alive", TargetID: "npc", Values: map[string]int{"aff": 0}, Revealed: true},
			},
		},
		{
			name: "fills reason from later duplicate and rejects negative max step",
			dimensions: []RelationshipDimension{
				{ID: "trust", Initial: 0, Min: -10, Max: 10, MaxStep: 4},
			},
			changes: []RelationshipChange{
				{SourceID: "alive", TargetID: "far", DimensionID: "trust", Delta: 1},
				{SourceID: "alive", TargetID: "far", DimensionID: "trust", Delta: 2, Reason: "补全"},
				{SourceID: "alive", TargetID: "npc", DimensionID: "trust", Delta: -5},
			},
			wantApplied: []RelationshipChange{
				{SourceID: "alive", TargetID: "far", DimensionID: "trust", Delta: 3, Reason: "补全"},
			},
			wantChanges:  []string{"alive 的trust +3（当前 3）"},
			wantRejected: []string{"relationship alive->npc.trust net delta -5 exceeds maxStep 4"},
			wantEdges:    []RelationshipEdge{{SourceID: "alive", TargetID: "far", Values: map[string]int{"trust": 3}, Revealed: true}},
		},
		{
			name: "default limits and out of range",
			dimensions: []RelationshipDimension{
				{ID: "def", Initial: 0},
				{ID: "narrow", Initial: 0, Min: -1, Max: 1, MaxStep: 10},
			},
			edges: []RelationshipEdge{{SourceID: "alive", TargetID: "edge", Values: map[string]int{"def": 95}}},
			changes: []RelationshipChange{
				{SourceID: "alive", TargetID: "far", DimensionID: "def", Delta: -10},
				{SourceID: "alive", TargetID: "npc", DimensionID: "def", Delta: 11},
				{SourceID: "alive", TargetID: "edge", DimensionID: "def", Delta: 10},
				{SourceID: "alive", TargetID: "npc", DimensionID: "narrow", Delta: 2},
			},
			wantApplied: []RelationshipChange{
				{SourceID: "alive", TargetID: "far", DimensionID: "def", Delta: -10},
			},
			wantChanges: []string{"alive 的def -10（当前 -10）"},
			wantRejected: []string{
				"relationship alive->npc.def net delta 11 exceeds maxStep 10",
				"relationship alive->edge.def value 105 out of [-100,100]",
				"relationship alive->npc.narrow value 2 out of [-1,1]",
			},
			wantEdges: []RelationshipEdge{
				{SourceID: "alive", TargetID: "edge", Values: map[string]int{"def": 95}},
				{SourceID: "alive", TargetID: "far", Values: map[string]int{"def": -10}, Revealed: true},
				{SourceID: "alive", TargetID: "npc", Values: map[string]int{}, Revealed: true},
			},
		},
		{
			name: "invalid inputs and unknown dimension",
			dimensions: []RelationshipDimension{
				{ID: "aff", Min: -10, Max: 10, MaxStep: 5},
			},
			changes: []RelationshipChange{
				{SourceID: " ", TargetID: "far", DimensionID: "aff", Delta: 1},
				{SourceID: "alive", TargetID: "alive", DimensionID: "aff", Delta: 1},
				{SourceID: "alive", TargetID: "far", DimensionID: "missing", Delta: 1},
			},
			wantRejected: []string{
				"invalid relationship endpoints",
				"invalid relationship endpoints",
				"unknown relationship dimension missing",
			},
			wantEdges: nil,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			checkRelationshipBaselineCase(t, testCase)
		})
	}
}

func checkRelationshipBaselineCase(t *testing.T, testCase relationshipBaselineCase) {
	world := World{Relationships: RelationshipGraph{
		Dimensions: testCase.dimensions,
		Edges:      cloneRelationshipEdges(testCase.edges),
	}}
	applied, changes, rejected := applyRelationshipChanges(&world, testCase.changes, testCase.charByID)
	if !reflect.DeepEqual(applied, testCase.wantApplied) {
		t.Fatalf("applied = %#v, want %#v", applied, testCase.wantApplied)
	}
	if !reflect.DeepEqual(changes, testCase.wantChanges) {
		t.Fatalf("changes = %#v, want %#v", changes, testCase.wantChanges)
	}
	if !reflect.DeepEqual(rejected, testCase.wantRejected) {
		t.Fatalf("rejected = %#v, want %#v", rejected, testCase.wantRejected)
	}
	if !reflect.DeepEqual(world.Relationships.Edges, testCase.wantEdges) {
		t.Fatalf("edges = %#v, want %#v", world.Relationships.Edges, testCase.wantEdges)
	}
}

func cloneRelationshipEdges(edges []RelationshipEdge) []RelationshipEdge {
	if edges == nil {
		return nil
	}
	out := make([]RelationshipEdge, len(edges))
	for i, edge := range edges {
		out[i] = edge
		if edge.Values != nil {
			out[i].Values = maps.Clone(edge.Values)
		}
	}
	return out
}

func TestBaselineMatchPortraitVariant(t *testing.T) {
	card := models.CharacterCard{PortraitVariants: []models.PortraitVariant{
		{ID: " calm ", Label: " 平静 ", Trigger: "平静, 冷静"},
		{ID: "smile", Label: "", Trigger: "开心"},
		{ID: " wink ", Label: " 眨眼 ", Trigger: "俏皮"},
	}}
	tests := []struct {
		name      string
		card      models.CharacterCard
		explicit  string
		selfState *NPCSelfState
		text      string
		want      string
	}{
		{name: "no variants returns trimmed explicit", explicit: " smile ", want: "smile"},
		{name: "empty variants and explicit", want: ""},
		{name: "explicit matches id", card: card, explicit: " CALM ", want: "平静"},
		{name: "explicit matches label", card: card, explicit: " 平静 ", want: "平静"},
		{name: "explicit id with empty label", card: card, explicit: "smile", want: "smile"},
		{name: "explicit unknown preserved", card: card, explicit: " custom ", selfState: &NPCSelfState{Mood: "平静"}, text: "平静", want: "custom"},
		{name: "mood exact label", card: card, selfState: &NPCSelfState{Mood: " 平静 "}, want: "平静"},
		{name: "mood contains label", card: card, selfState: &NPCSelfState{Mood: "非常平静"}, want: "平静"},
		{name: "mood label contains term", card: card, selfState: &NPCSelfState{Mood: "平"}, want: "平静"},
		{name: "mood matches id case insensitive", card: card, selfState: &NPCSelfState{Mood: "CALM"}, want: "平静"},
		{name: "mood matches trigger substring", card: card, selfState: &NPCSelfState{Mood: "冷静"}, want: "平静"},
		{name: "status tag matches trigger", card: card, selfState: &NPCSelfState{Mood: "无关", StatusTags: []string{"", "开心"}}, want: "smile"},
		{name: "mood wins over status tags", card: card, selfState: &NPCSelfState{Mood: "开心", StatusTags: []string{"平静"}}, want: "smile"},
		{name: "text matches label only", card: card, text: "她露出眨眼的神情", want: "眨眼"},
		{name: "text does not match empty label by id", card: card, text: "smile", want: ""},
		{name: "nil self state and empty text", card: card, text: "  ", want: ""},
		{name: "blank terms skipped before text", card: card, selfState: &NPCSelfState{Mood: " ", StatusTags: []string{" "}}, text: "平静", want: "平静"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := MatchPortraitVariant(testCase.card, testCase.explicit, testCase.selfState, testCase.text); got != testCase.want {
				t.Fatalf("MatchPortraitVariant() = %q, want %q", got, testCase.want)
			}
		})
	}
}
