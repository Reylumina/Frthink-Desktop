package narrative

import (
	"encoding/json"
	"testing"

	"frthink/internal/core/models"
)

func eventFixture(title string) EpisodicEvent {
	event := NewEpisodicEvent(title)
	event.NodeID = "n1"
	event.UpdatedAt = models.DateFromMillis(1000)
	return event
}

// A first pass records the event, and the ledger lists it under its storyline with
// the main line used when no storyline was given.
func TestAnEventIsRecordedAndListedNewestFirst(t *testing.T) {
	state := NewMaterializedState("root")
	first := eventFixture("雾港码头夜审")
	first.ArcTitle = "南疆追查线"
	second := eventFixture("账房失窃")
	second.UpdatedAt = models.DateFromMillis(2000)
	Apply(PlotNodeDelta{EpisodicEvents: []EpisodicEvent{first, second}}, "n1", &state)

	events := state.SortedEpisodicEvents()
	if len(events) != 2 || events[0].Title != "账房失窃" {
		t.Fatalf("ledger = %+v", events)
	}
	if got := events[1].ArcLabel(); got != "南疆追查线" {
		t.Fatalf("arc = %q", got)
	}
	if got := events[0].ArcLabel(); got != "主线事件" {
		t.Fatalf("arc = %q", got)
	}
	if !events[0].UpdatedAt.Equal(models.DateFromMillis(2000).Time) {
		t.Fatalf("updatedAt = %v", events[0].UpdatedAt)
	}
}

// The same title from a second pass merges into the record instead of adding a copy.
func TestTheSameTitleMergesIntoOneEvent(t *testing.T) {
	state := NewMaterializedState("root")
	first := eventFixture("雾港码头夜审")
	first.ParticipantEntityIDs = []string{"character_lin"}
	Apply(PlotNodeDelta{EpisodicEvents: []EpisodicEvent{first}}, "n1", &state)

	repeat := eventFixture("雾港码头夜审")
	repeat.ID = ""
	repeat.NodeID = ""
	repeat.ParticipantEntityIDs = []string{"character_lin", "character_xiao"}
	Apply(PlotNodeDelta{EpisodicEvents: []EpisodicEvent{repeat}}, "n2", &state)

	if len(state.EpisodicEvents) != 1 {
		t.Fatalf("the ledger holds %d events", len(state.EpisodicEvents))
	}
	merged := state.SortedEpisodicEvents()[0]
	if len(merged.ParticipantEntityIDs) != 2 {
		t.Fatalf("participants = %v", merged.ParticipantEntityIDs)
	}
	if merged.NodeID != "n2" {
		t.Fatalf("node = %q", merged.NodeID)
	}
}

// A weaker pass may fill what is still empty and nothing else: the author's wording
// is not overwritten by an inference.
func TestAWeakerPassOnlyFillsTheEmptyFields(t *testing.T) {
	author := eventFixture("雾港码头夜审")
	author.Authority = AuthorityAuthor
	author.Cause = "作者写的起因。"
	author.Scene = "码头"
	weaker := eventFixture("雾港码头夜审")
	weaker.Authority = AuthorityInferred
	weaker.Cause = "模型猜的起因。"

	merged := mergeEpisodicEvent(author, weaker, "n2")
	if merged.Cause != "作者写的起因。" {
		t.Fatalf("cause = %q", merged.Cause)
	}
	if merged.Scene != "码头" {
		t.Fatalf("scene = %q", merged.Scene)
	}
	if merged.Authority != AuthorityAuthor {
		t.Fatalf("authority = %v", merged.Authority)
	}
}

// An equal or stronger pass appends the causal sentences, so a second look at the
// same scene adds detail rather than replacing the record.
func TestAStrongerPassAppendsTheCausalFields(t *testing.T) {
	recorded := eventFixture("雾港码头夜审")
	recorded.Authority = AuthorityCanon
	recorded.Cause = "账册被换。"
	incoming := eventFixture("雾港码头夜审")
	incoming.Authority = AuthorityCanon
	incoming.Cause = "账册被换。有人替他打了掩护。"
	incoming.Outcome = "守卫没有察觉。"

	merged := mergeEpisodicEvent(recorded, incoming, "n2")
	if merged.Cause != "账册被换。有人替他打了掩护。" {
		t.Fatalf("cause = %q", merged.Cause)
	}
	if merged.Outcome != "守卫没有察觉。" {
		t.Fatalf("outcome = %q", merged.Outcome)
	}
}

// A resolved event stays resolved when a weaker pass calls it ongoing again, and the
// author can reopen it.
func TestAClosedEventOnlyReopensFromTheAuthor(t *testing.T) {
	closed := eventFixture("雾港码头夜审")
	closed.Status = EpisodicResolved
	closed.Authority = AuthorityCanon

	weaker := eventFixture("雾港码头夜审")
	weaker.Authority = AuthorityInferred
	weaker.Status = EpisodicOngoing
	if merged := mergeEpisodicEvent(closed, weaker, "n2"); merged.Status != EpisodicResolved {
		t.Fatalf("status = %q", merged.Status)
	}

	// A pass at the recorded rank is not enough either: it can describe the event but
	// not overturn the author's decision to close it.
	recorded := eventFixture("雾港码头夜审")
	recorded.Authority = AuthorityCanon
	recorded.Status = EpisodicOngoing
	if merged := mergeEpisodicEvent(closed, recorded, "n2"); merged.Status != EpisodicResolved {
		t.Fatalf("an equal pass reopened the event: %q", merged.Status)
	}

	author := eventFixture("雾港码头夜审")
	author.Authority = AuthorityAuthor
	author.Status = EpisodicOngoing
	if merged := mergeEpisodicEvent(closed, author, "n2"); merged.Status != EpisodicOngoing {
		t.Fatalf("status = %q", merged.Status)
	}
}

// A weaker authority cannot close an event either; an equal one can. The ledger
// therefore only loses an event's open state to a pass at least as trustworthy.
func TestResolutionNeedsAnEqualOrStrongerPass(t *testing.T) {
	open := eventFixture("雾港码头夜审")
	weakClosing := eventFixture("雾港码头夜审")
	weakClosing.Authority = AuthorityInferred
	weakClosing.Status = EpisodicResolved
	if merged := mergeEpisodicEvent(open, weakClosing, "n1"); merged.Status != EpisodicOngoing {
		t.Fatalf("a weaker pass closed the event: %q", merged.Status)
	}

	equalClosing := eventFixture("雾港码头夜审")
	equalClosing.Status = EpisodicResolved
	if merged := mergeEpisodicEvent(open, equalClosing, "n1"); merged.Status != EpisodicResolved {
		t.Fatalf("status = %q", merged.Status)
	}
}

// The extraction keeps an event the excerpt can ground and drops one it cannot, so a
// guessed scene never enters the ledger.
func TestTheExtractionKeepsOnlyGroundedEvents(t *testing.T) {
	excerpt := "他推开码头的木门。账册被换过了，页脚还有新墨。"
	raw := `{"events":[
		{"title":"账册被换过了","cause":"有人动过账册","quote":"账册被换过了"},
		{"title":"城门口的伏击","cause":"完全没有发生"},
		{"id":"evt_old_1","title":"多年前的旧事","status":"resolved"}
	]}`
	result, err := ParseDelta(raw, excerpt, "n1", 0, 0, nil, models.DateFromMillis(1000))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Delta.EpisodicEvents) != 2 {
		t.Fatalf("events = %+v", result.Delta.EpisodicEvents)
	}
	if result.DroppedSpeculative != 1 {
		t.Fatalf("dropped = %d", result.DroppedSpeculative)
	}
	kept := result.Delta.EpisodicEvents[0]
	if kept.Authority != AuthorityCanon || kept.QuoteAnchor == nil {
		t.Fatalf("grounded event = %+v", kept)
	}
	if result.Delta.EpisodicEvents[1].Status != EpisodicResolved {
		t.Fatalf("status = %q", result.Delta.EpisodicEvents[1].Status)
	}
}

// A participant written by name resolves to its page, and one the archive does not
// hold is dropped.
func TestParticipantsResolveByNameAndDropUnknowns(t *testing.T) {
	pages := []EntityPage{NewEntityPage("character_lin", EntityCharacter, "某人")}
	pages[0].Aliases = []string{"阿昭"}
	excerpt := "某人在码头等人。"
	raw := `{"events":[{"title":"码头等人","participants":["某人","阿昭","character_lin","路人甲"],"quote":"码头等人"}]}`
	result, err := ParseDelta(raw, excerpt, "n1", 0, 0, pages, models.DateFromMillis(1000))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Delta.EpisodicEvents) != 1 {
		t.Fatalf("events = %+v", result.Delta.EpisodicEvents)
	}
	participants := result.Delta.EpisodicEvents[0].ParticipantEntityIDs
	if len(participants) != 1 || participants[0] != "character_lin" {
		t.Fatalf("participants = %v", participants)
	}
}

// A state file written before the ledger existed decodes with no events and still
// accepts one, so opening an older book does not lose the feature.
func TestAnOlderStateStillAcceptsAnEvent(t *testing.T) {
	var state MaterializedNarrativeState
	if err := json.Unmarshal([]byte(`{"atNodeID":"root","pathNodeIDs":[],"threads":{}}`), &state); err != nil {
		t.Fatal(err)
	}
	Apply(PlotNodeDelta{EpisodicEvents: []EpisodicEvent{eventFixture("雾港码头夜审")}}, "n1", &state)
	if len(state.EpisodicEvents) != 1 {
		t.Fatalf("ledger = %+v", state.EpisodicEvents)
	}
	if got := FormatEpisodicEventCount(state.SortedEpisodicEvents()); got != "1 条进行中 / 1 条" {
		t.Fatalf("count = %q", got)
	}
}

// Removing an event is how the ledger's delete action works, and it survives the
// delta round trip that carries it.
func TestAnEventCanBeRemoved(t *testing.T) {
	state := NewMaterializedState("root")
	event := eventFixture("雾港码头夜审")
	Apply(PlotNodeDelta{EpisodicEvents: []EpisodicEvent{event}}, "n1", &state)

	encoded, err := json.Marshal(PlotNodeDelta{RemovedEpisodicEventIDs: []string{event.ID}})
	if err != nil {
		t.Fatal(err)
	}
	var decoded PlotNodeDelta
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	Apply(decoded, "n2", &state)
	if len(state.EpisodicEvents) != 0 {
		t.Fatalf("ledger = %+v", state.EpisodicEvents)
	}
}
