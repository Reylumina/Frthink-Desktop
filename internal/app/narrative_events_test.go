package app

import (
	"encoding/json"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// seedEvent puts one event in the open book's ledger the way a commit would.
func seedEvent(t *testing.T, a *App, title, arc string, status narrative.EpisodicEventStatus) narrative.EpisodicEvent {
	t.Helper()
	event := narrative.NewEpisodicEvent(title)
	event.ArcTitle = arc
	event.Status = status
	event.Authority = narrative.AuthorityCanon
	event.NodeID = a.session.NarrativeGraph.HeadNodeID
	event.UpdatedAt = models.Now()
	event.Cause = "账册被人换过。"
	a.session.ApplyNarrative(a, narrative.PlotNodeDelta{EpisodicEvents: []narrative.EpisodicEvent{event}})
	stored := a.session.NarrativeState.SortedEpisodicEvents()
	if len(stored) == 0 {
		t.Fatalf("the event never reached the ledger")
	}
	return stored[0]
}

// ledgerPage opens the narrative workspace, which lists the ledger below the other
// sections.
func ledgerPage(t *testing.T, a *App) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Push("/narrative/" + a.session.Project.ID)
	tt.Frame()
	return tt
}

// clickAfterScrolling finds a control on a long page: the ledger sits below the fold, so the
// test scrolls in steps instead of guessing one offset.
func clickAfterScrolling(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	clickOnLongPage(t, tt, name)
}

// The ledger lists an event under its storyline and shows the open count, which is
// what the section head promises the author.
func TestTheLedgerListsAnEventUnderItsStoryline(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("事件台账")
	seedEvent(t, a, "雾港码头夜审", "南疆追查线", narrative.EpisodicOngoing)
	tt := ledgerPage(t, a)

	for _, want := range []string{"关键事件", "南疆追查线（1）", "雾港码头夜审", "起因：账册被人换过。", "1 条进行中 / 1 条"} {
		if !tt.HasText(want) {
			t.Fatalf("the ledger is missing %q: %v", want, tt.Texts())
		}
	}
}

// Creating an event through the inline editor writes it into the book file, so it
// survives closing the book.
func TestCreatingAnEventThroughTheEditorSavesIt(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("事件台账")
	tt := ledgerPage(t, a)

	clickAfterScrolling(t, tt, "新建关键事件")
	if !a.eventDraft.open {
		t.Fatalf("the editor did not open: %v", tt.Texts())
	}
	if !tt.HasText("添加") || !tt.HasText("此事已完结") {
		t.Fatalf("the editor shows no fields: %v", tt.Texts())
	}
	a.eventDraft.title = "账房失窃"
	a.eventDraft.arcTitle = "南疆追查线"
	a.eventDraft.outcome = "守卫没有察觉。"
	clickAfterScrolling(t, tt, "添加")

	events := a.session.NarrativeState.SortedEpisodicEvents()
	if len(events) != 1 || events[0].Title != "账房失窃" {
		t.Fatalf("ledger = %+v", events)
	}
	if events[0].Authority != narrative.AuthorityAuthor {
		t.Fatalf("an authored event has authority %v", events[0].Authority)
	}
	a.session.SaveNow(a)
	data, err := a.store.LoadNarrative(a.session.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	var stored narrative.MaterializedNarrativeState
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatalf("the narrative file does not decode: %v (%s)", err, data)
	}
	if len(stored.EpisodicEvents) != 1 {
		t.Fatalf("the book file holds %d events", len(stored.EpisodicEvents))
	}
	if !tt.HasText("关键事件已保存") {
		t.Fatalf("no confirmation: %v", tt.Texts())
	}
}

// The row action closes an event, and the 进行中 filter then hides it while the
// 已完结 filter shows it.
func TestTheLedgerRowActionClosesAndFiltersAnEvent(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("事件台账")
	seedEvent(t, a, "雾港码头夜审", "", narrative.EpisodicOngoing)
	tt := ledgerPage(t, a)

	clickAfterScrolling(t, tt, "标为已完结")
	if !tt.HasText("已标为已完结") {
		t.Fatalf("no confirmation: %v", tt.Texts())
	}
	if !tt.HasText("眼下暂无进行中的关键事件，写到关键转折时会自动收进来。") {
		t.Fatalf("the closed event is still listed as open: %v", tt.Texts())
	}
	if err := tt.Click("已完结"); err != nil {
		t.Fatalf("click the filter: %v", err)
	}
	tt.Frame()
	if !tt.HasText("雾港码头夜审") {
		t.Fatalf("the resolved event is missing from its filter: %v", tt.Texts())
	}
	if !tt.HasText("重新打开") {
		t.Fatalf("a closed event offers no reopen action: %v", tt.Texts())
	}
}

// Deleting an event is the only way to lose one, and it takes it out of the book.
func TestDeletingAnEventRemovesItFromTheLedger(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("事件台账")
	seedEvent(t, a, "雾港码头夜审", "", narrative.EpisodicOngoing)
	tt := ledgerPage(t, a)

	clickAfterScrolling(t, tt, "删除")
	if len(a.session.NarrativeState.EpisodicEvents) != 0 {
		t.Fatalf("ledger = %+v", a.session.NarrativeState.EpisodicEvents)
	}
	if !tt.HasText("已删除事件") {
		t.Fatalf("no confirmation: %v", tt.Texts())
	}
}

// The editor's participant chips offer only pages the book has, and the chosen ones
// end up on the event in the order the archive lists them.
func TestTheEditorCollectsParticipantsFromTheArchive(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("事件台账")
	for _, name := range []string{"某人", "萧禾"} {
		page := narrative.NewEntityPage("character_"+name, narrative.EntityCharacter, name)
		page.Enabled = true
		a.session.ApplyNarrative(a, narrative.PlotNodeDelta{
			EntityPageUpserts: []narrative.EntityPage{page},
		})
	}
	a.openEventDraft(a.session, "")
	a.eventDraft.title = "码头夜谈"
	a.eventDraft.participants = map[string]bool{"character_萧禾": true, "character_某人": true}
	a.saveEpisodicEvent(a.session)

	events := a.session.NarrativeState.SortedEpisodicEvents()
	if len(events) != 1 {
		t.Fatalf("ledger = %+v", events)
	}
	participants := events[0].ParticipantEntityIDs
	if len(participants) != 2 || participants[0] != "character_某人" || participants[1] != "character_萧禾" {
		t.Fatalf("participants = %v", participants)
	}
	if got := a.participantNames(a.session, participants); got != "某人、萧禾" {
		t.Fatalf("names = %q", got)
	}
}
