package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/engine/runtime"
)

// snapshotWithTokens builds a record whose size is known, so the budget test can
// reason about the trim without estimating anything.
func snapshotWithTokens(tokens int) models.RequestSnapshot {
	created := models.Now()
	return models.RequestSnapshot{
		ID:                   models.NewID(),
		CreatedAt:            created,
		ModelID:              "test-model",
		Messages:             []models.LLMMessage{models.UserMessage("写一段")},
		EstimatedInputTokens: tokens,
		InputBudgetTokens:    200_000,
	}
}

// Thirty prompts alone can make the payload expensive to encrypt, so request
// snapshots are trimmed by total tokens as well as by count. Both caps are asserted
// here.
func TestRequestSnapshotsTrimByCountAndBudget(t *testing.T) {
	payload := models.NewProjectPayload()
	for range 40 {
		payload.RequestSnapshots = append(payload.RequestSnapshots, snapshotWithTokens(10))
	}
	runtime.TrimRequestSnapshots(&payload)
	if len(payload.RequestSnapshots) != runtime.SnapshotLimit {
		t.Fatalf("the count cap kept %d records", len(payload.RequestSnapshots))
	}

	payload = models.NewProjectPayload()
	for range 10 {
		payload.RequestSnapshots = append(payload.RequestSnapshots, snapshotWithTokens(60_000))
	}
	newest := payload.RequestSnapshots[len(payload.RequestSnapshots)-1].ID
	runtime.TrimRequestSnapshots(&payload)
	total := 0
	for _, snapshot := range payload.RequestSnapshots {
		total += snapshot.EstimatedInputTokens
	}
	if total > runtime.SnapshotTokenBudget {
		t.Fatalf("the budget kept %d tokens in %d records", total, len(payload.RequestSnapshots))
	}
	if len(payload.RequestSnapshots) != 3 {
		t.Fatalf("the budget kept %d records", len(payload.RequestSnapshots))
	}
	if payload.RequestSnapshots[len(payload.RequestSnapshots)-1].ID != newest {
		t.Fatalf("the trim dropped the newest record")
	}
}

func TestTrimmedSnapshotsReleaseBackingReferences(t *testing.T) {
	payload := models.NewProjectPayload()
	for range 40 {
		payload.RequestSnapshots = append(payload.RequestSnapshots, snapshotWithTokens(10))
	}
	runtime.TrimRequestSnapshots(&payload)
	backing := payload.RequestSnapshots[:cap(payload.RequestSnapshots)]
	for i := len(payload.RequestSnapshots); i < len(backing); i++ {
		if backing[i].ID != "" || backing[i].Messages != nil {
			t.Fatalf("trimmed slot %d still holds a snapshot reference", i)
		}
	}
}

func TestOpeningOversizedSnapshotLogTrimsIt(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("超预算回看")
	s := a.session
	for range 10 {
		s.Payload.RequestSnapshots = append(s.Payload.RequestSnapshots, snapshotWithTokens(60_000))
	}
	newest := s.Payload.RequestSnapshots[len(s.Payload.RequestSnapshots)-1].ID
	a.SaveSession()

	a.shelf.loadProject(s.Project)
	opened := a.session
	if opened == nil {
		t.Fatalf("project failed to open: %q", a.lastError)
	}
	total := 0
	for _, snapshot := range opened.Payload.RequestSnapshots {
		total += snapshot.EstimatedInputTokens
	}
	if len(opened.Payload.RequestSnapshots) != 3 || total > runtime.SnapshotTokenBudget {
		t.Fatalf("open kept %d records with %d tokens", len(opened.Payload.RequestSnapshots), total)
	}
	if opened.Payload.RequestSnapshots[len(opened.Payload.RequestSnapshots)-1].ID != newest {
		t.Fatalf("open dropped the newest snapshot")
	}
}

// One oversized prompt is still kept: an author who sends a huge request must be able
// to open it afterwards.
func TestAnOversizedSnapshotSurvivesAlone(t *testing.T) {
	payload := models.NewProjectPayload()
	payload.RequestSnapshots = []models.RequestSnapshot{
		snapshotWithTokens(190_000),
		snapshotWithTokens(190_000),
	}
	runtime.TrimRequestSnapshots(&payload)
	if len(payload.RequestSnapshots) != 1 {
		t.Fatalf("kept %d records", len(payload.RequestSnapshots))
	}
	if payload.RequestSnapshots[0].EstimatedInputTokens != 190_000 {
		t.Fatalf("kept the wrong record")
	}
}

// The review page offers the two ways of dropping a record, which the desktop did not
// have at all: the log only ever grew.
func TestPromptReviewDeletesSnapshot(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("回看的页面")
	s := a.session
	s.Payload.RequestSnapshots = []models.RequestSnapshot{snapshotWithTokens(100), snapshotWithTokens(100)}
	a.router.Replace("/prompts/" + s.Project.ID)

	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	if err := tt.Click("删除这条"); err != nil {
		t.Fatalf("the review page has no delete action: %v", err)
	}
	waitFor(t, "the deleted record", func() bool { return len(s.Payload.RequestSnapshots) == 1 })

	tt.Frame()
	if err := tt.Click("清空记录"); err != nil {
		t.Fatalf("the review page has no clear action: %v", err)
	}
	waitFor(t, "the confirmation", func() bool {
		tt.Frame()
		return a.confirm.open.Peek()
	})
	tt.Frame()
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("the confirmation has no accept action: %v", err)
	}
	waitFor(t, "the cleared log", func() bool { return len(s.Payload.RequestSnapshots) == 0 })
}

func TestDeletingAndClearingRequestSnapshots(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("回看的书")
	s := a.session
	first := snapshotWithTokens(100)
	second := snapshotWithTokens(100)
	s.Payload.RequestSnapshots = []models.RequestSnapshot{first, second}

	runtime.DeleteRequestSnapshots(&s.Payload, []string{first.ID})
	if len(s.Payload.RequestSnapshots) != 1 || s.Payload.RequestSnapshots[0].ID != second.ID {
		t.Fatalf("the delete left %+v", s.Payload.RequestSnapshots)
	}

	runtime.ClearRequestSnapshots(&s.Payload)
	if len(s.Payload.RequestSnapshots) != 0 {
		t.Fatalf("the clear left %d records", len(s.Payload.RequestSnapshots))
	}
}
