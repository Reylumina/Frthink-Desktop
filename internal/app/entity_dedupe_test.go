package app

import (
	"context"
	"strings"
	"testing"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// dedupeStub answers only the merge round, so a test can drive the pass without a
// network. Every other request is an error the pass skips.
type dedupeStub struct {
	reply   string
	prompts []string
}

func (d *dedupeStub) Stream(context.Context, llm.Request) <-chan llm.Event {
	events := make(chan llm.Event)
	close(events)
	return events
}

func (d *dedupeStub) Complete(_ context.Context, req llm.Request) (string, error) {
	for _, message := range req.Messages {
		d.prompts = append(d.prompts, message.Content)
	}
	return d.reply, nil
}

func (d *dedupeStub) CompleteToolCall(context.Context, llm.Request) ([]models.LLMToolCall, error) {
	return nil, nil
}

func (d *dedupeStub) ListModels(context.Context) ([]string, error) { return nil, nil }

func (d *dedupeStub) TestConnection(context.Context) error { return nil }

func dedupeProvider() *models.ProviderSetting {
	return &models.ProviderSetting{ID: "p1", Kind: models.ProviderDeepSeek, Model: "deepseek-flash", MaxTokens: 4096}
}

// addPage puts one page with a fact, a belief, a thread reference and an event
// participation into the open book, so a merge has something to move.
func addPage(t *testing.T, a *App, id, name string, kind narrative.EntityKind) {
	t.Helper()
	addPageWithFact(t, a, id, name, kind, "location", "栈桥")
}

// addPageWithFact is addPage with the fact chosen by the caller, so two pages can hold
// facts in different slots and both survive a merge.
func addPageWithFact(t *testing.T, a *App, id, name string, kind narrative.EntityKind, attribute, value string) {
	t.Helper()
	page := narrative.NewEntityPage(id, kind, name)
	page.Enabled = true
	delta := narrative.PlotNodeDelta{EntityPageUpserts: []narrative.EntityPage{page}}
	if kind == narrative.EntityCharacter {
		delta.FactEvents = []narrative.WorldFactEvent{{
			ID: id + "-fact", EntityID: id, Attribute: attribute, Value: value,
			NodeID: "manual", Authority: narrative.AuthorityAuthor, CreatedAt: models.Now(),
		}}
		delta.EpistemicBeliefs = []narrative.EpistemicBelief{{
			ID: id + "-belief", CharacterID: id, Topic: "账册", BelievedTruth: "有人换过",
			Authority: narrative.AuthorityCanon, UpdatedAtNodeID: "manual", UpdatedAt: models.Now(),
		}}
		goal := "让他交出铜钥匙"
		delta.ThreadEvents = []narrative.ProspectiveThreadEvent{{
			ID: id + "-thread", ThreadID: id + "-thread-id", Kind: narrative.ThreadPlant,
			Goal: &goal, Authority: narrative.AuthorityAuthor, NodeID: "manual",
			RelatedEntityIDs: []string{id}, CreatedAt: models.Now(),
		}}
		event := narrative.NewEpisodicEvent("雾港码头夜审")
		event.ParticipantEntityIDs = []string{id}
		event.Authority = narrative.AuthorityAuthor
		event.NodeID = "manual"
		event.UpdatedAt = models.Now()
		delta.EpisodicEvents = []narrative.EpisodicEvent{event}
	}
	a.session.ApplyNarrative(a, delta)
}

// Folding one page into another keeps the survivor, carries its facts and beliefs over,
// and leaves nothing pointing at the page that went away.
func TestAMergeFoldsTheLoserIntoItsPage(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("合并档案")
	addPageWithFact(t, a, "character_lin", "某人", narrative.EntityCharacter, "location", "栈桥")
	addPageWithFact(t, a, "character_zhao", "阿昭", narrative.EntityCharacter, "possession", "腰牌")
	suggestion := narrative.EntityDedupeSuggestion{
		SourceID: "character_zhao", TargetID: "character_lin",
		CanonicalName: "某人", ExtraAliases: []string{"小昭"},
	}
	delta, merged := dedupeDelta(a.session.NarrativeState, []narrative.EntityDedupeSuggestion{suggestion}, models.Now())
	if merged != 1 {
		t.Fatalf("merged = %d", merged)
	}
	a.session.ApplyNarrative(a, delta)

	state := a.session.NarrativeState
	if _, ok := state.EntityPages["character_zhao"]; ok {
		t.Fatalf("the merged page is still in the archive")
	}
	survivor, ok := state.EntityPages["character_lin"]
	if !ok {
		t.Fatalf("the survivor is gone")
	}
	if len(survivor.Aliases) != 2 || !contains(survivor.Aliases, "阿昭") || !contains(survivor.Aliases, "小昭") {
		t.Fatalf("aliases = %v", survivor.Aliases)
	}
	facts := state.FactsFor("character_lin")
	if len(facts) != 2 {
		t.Fatalf("the survivor holds %d facts, want the migrated one too", len(facts))
	}
	for _, fact := range facts {
		if fact.NodeID == "dedupe" {
			continue
		}
		if fact.EntityID != "character_lin" {
			t.Fatalf("a fact still points at %q", fact.EntityID)
		}
	}
	for _, belief := range state.EpistemicBeliefs {
		if belief.CharacterID == "character_zhao" {
			t.Fatalf("a belief still points at the merged page")
		}
	}
	for _, thread := range state.Threads {
		if contains(thread.RelatedEntityIDs, "character_zhao") {
			t.Fatalf("a thread still points at the merged page: %v", thread.RelatedEntityIDs)
		}
	}
	for _, event := range state.EpisodicEvents {
		if contains(event.ParticipantEntityIDs, "character_zhao") {
			t.Fatalf("an event still lists the merged page: %v", event.ParticipantEntityIDs)
		}
	}
	if state.ActivePOVCharacterID != nil && *state.ActivePOVCharacterID == "character_zhao" {
		t.Fatalf("the POV still points at the merged page")
	}
}

// The pass asks the model once for the kind that has candidates and commits the merge as
// its own node, so the archive change can be replayed and undone.
func TestTheDedupePassCommitsAMergeNode(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("合并档案")
	addPage(t, a, "character_lin", "某人", narrative.EntityCharacter)
	addPage(t, a, "character_zhao", "阿昭", narrative.EntityCharacter)
	nodesBefore := len(a.session.NarrativeGraph.Nodes)

	client := &dedupeStub{reply: `{"resolutions":[
		{"id":0,"duplicate_candidate_id":0,"merge_with_new_id":-1}
	]}`}
	merged := a.dedupeEntitiesAfterSync(context.Background(), client, dedupeProvider(), a.session, a.narrativeSyncRun, []string{"character_zhao"})
	if merged != 1 {
		t.Fatalf("merged = %d (prompts: %d)", merged, len(client.prompts))
	}
	if len(client.prompts) == 0 || !strings.Contains(strings.Join(client.prompts, "\n"), "本轮新增候选") {
		t.Fatalf("no merge prompt was sent: %v", client.prompts)
	}
	if _, ok := a.session.NarrativeState.EntityPages["character_zhao"]; ok {
		t.Fatalf("the duplicate survived the pass")
	}
	head, ok := a.session.NarrativeGraph.Nodes[a.session.NarrativeGraph.HeadNodeID]
	if !ok {
		t.Fatalf("the merge node is missing")
	}
	if head.BranchLabel != "合并档案" || !strings.Contains(head.Summary, "1 条") {
		t.Fatalf("node = %+v", head)
	}
	if len(a.session.NarrativeGraph.Nodes) != nodesBefore+1 {
		t.Fatalf("the graph gained %d nodes", len(a.session.NarrativeGraph.Nodes)-nodesBefore)
	}
	// The merge has to survive a replay, because the next open rebuilds the workspace from
	// the graph: a removal the reducer ignored would bring the duplicate back.
	replayed, err := a.session.NarrativeGraph.Replay(a.session.NarrativeGraph.HeadNodeID)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := replayed.EntityPages["character_zhao"]; ok {
		t.Fatalf("the duplicate came back on replay")
	}
	if _, ok := replayed.EntityPages["character_lin"]; !ok {
		t.Fatalf("the survivor is missing from the replay")
	}
}

// Without candidates the pass makes no request at all.
func TestTheDedupePassSkipsAnEmptyRound(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("合并档案")
	addPage(t, a, "character_lin", "某人", narrative.EntityCharacter)
	client := &dedupeStub{reply: `{"resolutions":[{"id":0,"duplicate_candidate_id":-1,"merge_with_new_id":-1}]}`}
	if merged := a.dedupeEntitiesAfterSync(context.Background(), client, dedupeProvider(), a.session, a.narrativeSyncRun, nil); merged != 0 {
		t.Fatalf("merged = %d", merged)
	}
	if len(client.prompts) != 0 {
		t.Fatalf("a request was sent with no candidates: %v", client.prompts)
	}
}

// A reply that names a page which is not in the archive any more is skipped, not applied
// to the wrong record.
func TestAMergeIntoAMissingPageIsSkipped(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("合并档案")
	addPage(t, a, "character_lin", "某人", narrative.EntityCharacter)
	delta, merged := dedupeDelta(a.session.NarrativeState, []narrative.EntityDedupeSuggestion{{
		SourceID: "character_lin", TargetID: "character_gone",
	}}, models.Now())
	if merged != 0 || len(delta.EntityPageRemovals) != 0 {
		t.Fatalf("delta = %+v", delta)
	}
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
