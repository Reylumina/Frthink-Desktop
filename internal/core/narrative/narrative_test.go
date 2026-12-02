package narrative

import (
	"encoding/json"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestDirectiveScopeJSON(t *testing.T) {
	global, err := json.Marshal(GlobalScope())
	if err != nil {
		t.Fatal(err)
	}
	if string(global) != `{"global":{}}` {
		t.Fatalf("global = %s", global)
	}
	entity, err := json.Marshal(EntityScope("c_lin"))
	if err != nil {
		t.Fatal(err)
	}
	if string(entity) != `{"entity":{"id":"c_lin"}}` {
		t.Fatalf("entity = %s", entity)
	}
	var decoded DirectiveScope
	if err := json.Unmarshal(entity, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Kind != ScopeEntity || decoded.ID != "c_lin" {
		t.Fatalf("decoded = %+v", decoded)
	}
}

func TestDirectiveLedgerAppendAndSupersede(t *testing.T) {
	var ledger AuthorDirectiveLedger
	now := models.DateFromMillis(1000)
	first := ledger.AppendVerbatim("禁止现代网络流行语。", GlobalScope(), nil, "d1", now)
	if first.ID != "d1" || len(ledger.Directives) != 1 {
		t.Fatalf("first = %+v", first)
	}
	duplicate := ledger.AppendVerbatim("  禁止现代网络流行语。 ", GlobalScope(), nil, "d2", now)
	if duplicate.ID != "d1" || len(ledger.Directives) != 1 {
		t.Fatalf("duplicate = %+v", duplicate)
	}
	replacement := NewAuthorDirective("允许江湖切口。", GlobalScope(), nil, "d2", now)
	if !ledger.Supersede("d1", &replacement, now) {
		t.Fatal("supersede failed")
	}
	if ledger.Directives[0].Status != DirectiveSuperseded || ledger.Directives[0].SupersededByID == nil || *ledger.Directives[0].SupersededByID != "d2" {
		t.Fatalf("ledger = %+v", ledger.Directives)
	}
	active := ledger.ActiveDirectives("", "", nil)
	if len(active) != 1 || active[0].ID != "d2" {
		t.Fatalf("active = %+v", active)
	}
}

func TestReducerAuthorityAndEpistemicSeparation(t *testing.T) {
	state := NewMaterializedState("root")
	Apply(PlotNodeDelta{
		EntityPageUpserts: []EntityPage{NewEntityPage("c_lin", EntityCharacter, "某人")},
		FactEvents: []WorldFactEvent{{
			ID: "f1", EntityID: "c_lin", Attribute: "location", Value: "栈桥",
			NodeID: "n1", Authority: AuthorityCanon, CreatedAt: models.Now(),
		}},
	}, "n1", &state)

	Apply(PlotNodeDelta{
		FactEvents: []WorldFactEvent{{
			ID: "f2", EntityID: "c_lin", Attribute: "location", Value: "城门",
			NodeID: "n2", Authority: AuthorityInferred, CreatedAt: models.Now(),
		}},
		EpistemicBeliefs: []EpistemicBelief{{
			ID: "b1", CharacterID: "c_lin", Topic: "anchor", BelievedTruth: "锚在栈桥下",
			Authority: AuthorityCanon, UpdatedAtNodeID: "n2", UpdatedAt: models.Now(),
		}},
	}, "n2", &state)

	facts := state.FactsFor("c_lin")
	if len(facts) != 1 || facts[0].Value != "栈桥" {
		t.Fatalf("facts = %+v", facts)
	}
	if len(state.ConflictWarnings) != 1 || !strings.Contains(state.ConflictWarnings[0].Message, "保留高权威") {
		t.Fatalf("warnings = %+v", state.ConflictWarnings)
	}
	beliefs := state.BeliefsFor("c_lin")
	if len(beliefs) != 1 || beliefs[0].BelievedTruth != "锚在栈桥下" {
		t.Fatalf("beliefs = %+v", beliefs)
	}
	if facts[0].Value == beliefs[0].BelievedTruth {
		t.Fatal("objective facts and beliefs were merged")
	}
}

func TestReducerThreadLifecycle(t *testing.T) {
	state := NewMaterializedState("root")
	goal := "锈锚"
	Apply(PlotNodeDelta{ThreadEvents: []ProspectiveThreadEvent{{
		ID: "t1e", ThreadID: "t1", Kind: ThreadPlant, Goal: &goal,
		Authority: AuthorityCanon, NodeID: "n1", CreatedAt: models.Now(),
	}}}, "n1", &state)
	thread := state.Threads["t1"]
	if thread.State != ThreadPending || thread.Goal != "锈锚" {
		t.Fatalf("thread = %+v", thread)
	}
	Apply(PlotNodeDelta{ThreadEvents: []ProspectiveThreadEvent{{
		ID: "t2e", ThreadID: "t1", Kind: ThreadMarkEnacted,
		Authority: AuthorityCanon, NodeID: "n2", CreatedAt: models.Now(),
	}}}, "n2", &state)
	Apply(PlotNodeDelta{ThreadEvents: []ProspectiveThreadEvent{{
		ID: "t3e", ThreadID: "t1", Kind: ThreadPromoteReady,
		Authority: AuthorityInferred, NodeID: "n3", CreatedAt: models.Now(),
	}}}, "n3", &state)
	if state.Threads["t1"].State != ThreadEnacted || len(state.ConflictWarnings) != 1 {
		t.Fatalf("thread = %+v warnings = %+v", state.Threads["t1"], state.ConflictWarnings)
	}
	Apply(PlotNodeDelta{ThreadEvents: []ProspectiveThreadEvent{{
		ID: "t4e", ThreadID: "t1", Kind: ThreadMarkSatisfied,
		Authority: AuthorityAuthor, NodeID: "n4", CreatedAt: models.Now(),
	}}}, "n4", &state)
	if state.Threads["t1"].State != ThreadSatisfied {
		t.Fatalf("thread = %+v", state.Threads["t1"])
	}
}

func TestSnapshotDeltaRebuildsState(t *testing.T) {
	state := NewMaterializedState("root")
	threadGoal := "锈锚"
	Apply(PlotNodeDelta{
		DirectiveAdds:     []AuthorDirective{NewAuthorDirective("保持第三人称。", GlobalScope(), nil, "d1", models.DateFromMillis(1000))},
		EntityPageUpserts: []EntityPage{NewEntityPage("c_lin", EntityCharacter, "某人")},
		FactEvents: []WorldFactEvent{{
			ID: "f1", EntityID: "c_lin", Attribute: "location", Value: "栈桥",
			NodeID: "root", Authority: AuthorityCanon, CreatedAt: models.DateFromMillis(1100),
		}},
		ThreadEvents: []ProspectiveThreadEvent{{
			ID: "t1", ThreadID: "t1", Kind: ThreadPlant, Goal: &threadGoal,
			Authority: AuthorityCanon, NodeID: "root", CreatedAt: models.DateFromMillis(1200),
		}},
	}, "root", &state)

	delta := SnapshotDelta(state)
	restored := NewMaterializedState("root")
	Apply(delta, "root", &restored)
	if restored.FactsFor("c_lin")[0].Value != "栈桥" {
		t.Fatalf("facts = %+v", restored.ActiveFacts)
	}
	if len(restored.DirectiveLedger.ActiveDirectives("", "", nil)) != 1 {
		t.Fatalf("directives = %+v", restored.DirectiveLedger.Directives)
	}
	if restored.Threads["t1"].Goal != "锈锚" {
		t.Fatalf("threads = %+v", restored.Threads)
	}
}

func TestNarrativeStateRoundTrip(t *testing.T) {
	state := NewMaterializedState("root")
	Apply(PlotNodeDelta{
		DirectiveAdds: []AuthorDirective{NewAuthorDirective(
			"保持第三人称。", GlobalScope(), nil, "d1", models.DateFromMillis(1000),
		)},
		FactEvents: []WorldFactEvent{{
			ID: "f1", EntityID: "c_lin", Attribute: "condition", Value: "受伤",
			NodeID: "n1", Authority: AuthorityCanon, CreatedAt: models.DateFromMillis(2000),
		}},
	}, "n1", &state)
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	var restored MaterializedNarrativeState
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.AtNodeID != "n1" || len(restored.DirectiveLedger.Directives) != 1 || len(restored.ActiveFacts) != 1 {
		t.Fatalf("restored = %+v", restored)
	}
	if restored.FactsFor("c_lin")[0].Value != "受伤" {
		t.Fatalf("facts = %+v", restored.FactsFor("c_lin"))
	}
}
