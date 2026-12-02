package narrative

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestDreamingAuditFindsAndCleans(t *testing.T) {
	now := models.DateFromMillis(1000)
	graph := NewStoryGraph("root", "主线", "", now)
	horizon := 1
	page := NewEntityPage("c1", EntityCharacter, "某人")
	page.Summary = strings.Repeat("长", 401)
	page.HardBoundaries = []string{"不杀人", "不杀人"}
	belief := EpistemicBelief{
		ID: "b1", CharacterID: "c1", Topic: "锚", BelievedTruth: "在城外",
		Authority: AuthorityCanon, UpdatedAtNodeID: "n1", UpdatedAt: now,
	}
	ungrounded := EpistemicBelief{
		ID: "b2", CharacterID: "c1", Topic: "传闻", BelievedTruth: "有鬼",
		Authority: AuthorityInferred, UpdatedAtNodeID: "n1", UpdatedAt: now,
	}
	appendDreamingNode(t, &graph, "n1", PlotNodeDelta{
		EntityPageUpserts: []EntityPage{page},
		EpistemicBeliefs:  []EpistemicBelief{belief, ungrounded},
		ThreadEvents: []ProspectiveThreadEvent{{
			ID: "te1", ThreadID: "t1", Kind: ThreadPlant, Goal: stringPtr("锈锚"),
			IntendedHorizonNodeOffset: &horizon, Authority: AuthorityCanon, NodeID: "n1", CreatedAt: now,
		}},
	})
	appendDreamingNode(t, &graph, "n2", PlotNodeDelta{FactEvents: []WorldFactEvent{{
		ID: "f1", EntityID: "c1", Attribute: "锚", Value: "在城内",
		NodeID: "n2", Authority: AuthorityCanon, CreatedAt: now,
	}}})
	appendDreamingNode(t, &graph, "n3", PlotNodeDelta{})
	state, err := graph.Replay(graph.HeadNodeID)
	if err != nil {
		t.Fatal(err)
	}

	report, err := AuditDreaming(&graph, state, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[DreamingIssueKind]int{}
	for _, finding := range report.Findings {
		kinds[finding.Kind]++
	}
	if kinds[DreamingStaleBelief] != 1 || kinds[DreamingEntityPageBloat] != 1 ||
		kinds[DreamingOverdueThread] != 1 || kinds[DreamingUngroundedFact] != 1 {
		t.Fatalf("findings = %+v", report.Findings)
	}
	if !strings.Contains(report.Summary, "4 项待处理") {
		t.Fatalf("summary = %q", report.Summary)
	}

	delta, cleaned := CleanupDelta(report.Findings, state, &graph, "cleanup", now)
	if cleaned != 3 {
		t.Fatalf("cleaned = %d delta = %+v", cleaned, delta)
	}
	if len(delta.EntityPageReplacements) != 1 || len([]rune(delta.EntityPageReplacements[0].Summary)) != 360 {
		t.Fatalf("replacements = %+v", delta.EntityPageReplacements)
	}
	if len(delta.EpistemicBeliefs) != 1 || delta.EpistemicBeliefs[0].BelievedTruth != "在城内" {
		t.Fatalf("beliefs = %+v", delta.EpistemicBeliefs)
	}
	if len(delta.ThreadEvents) != 1 || delta.ThreadEvents[0].Kind != ThreadPromoteReady {
		t.Fatalf("threads = %+v", delta.ThreadEvents)
	}
	appendDreamingNode(t, &graph, "cleanup", delta)
	cleanedState, err := graph.Replay("cleanup")
	if err != nil {
		t.Fatal(err)
	}
	if cleanedState.EpistemicBeliefs["c1\x1f锚"].BelievedTruth != "在城内" {
		t.Fatalf("state = %+v", cleanedState.EpistemicBeliefs)
	}
	if cleanedState.Threads["t1"].State != ThreadReady {
		t.Fatalf("thread = %+v", cleanedState.Threads["t1"])
	}
}

func TestDreamingAuditCleanBranch(t *testing.T) {
	graph := NewStoryGraph("root", "主线", "", models.Now())
	state, _ := graph.Replay("root")
	report, err := AuditDreaming(&graph, state, nil, models.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Findings) != 0 || !strings.Contains(report.Summary, "均无异常") {
		t.Fatalf("report = %+v", report)
	}
}

func appendDreamingNode(t *testing.T, graph *StoryGraph, id string, delta PlotNodeDelta) {
	t.Helper()
	parent := graph.HeadNodeID
	if err := graph.AppendNode(PlotNode{
		ID: id, ParentID: &parent, BranchLabel: "主线", Summary: id,
		SecondaryCausalParentIDs: []string{}, Delta: delta, CreatedAt: models.Now(),
	}, true); err != nil {
		t.Fatal(err)
	}
}

func stringPtr(value string) *string { return &value }
