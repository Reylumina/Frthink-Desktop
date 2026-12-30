package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/engine/workspace"
)

// readProjectSnapshot is the blocking half of an open, so the fault a missing
// payload produces must come back as data rather than as a UI call.
func TestReadProjectSnapshotReportsAMissingPayload(t *testing.T) {
	a := newTestApp(t)
	project, err := a.ws.Store().CreateProject("断简")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(a.ws.Store().ProjectDir(project.ID), "payload.json")); err != nil {
		t.Fatal(err)
	}

	snapshot := readProjectSnapshot(a.ws, project)
	if snapshot.failed == nil || !strings.Contains(snapshot.failed.Error(), "payload.json 不存在") {
		t.Fatalf("failed = %v", snapshot.failed)
	}
}

// A readable book comes back complete, so the UI half has nothing left to read.
func TestReadProjectSnapshotCarriesTheWholeBook(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("完篇")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := st.LoadPayload(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	payload.Manuscript = "灯亮着，风从窗缝里进来。"
	if err := st.SavePayload(project.ID, payload); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveSource(project.ID, "The lamp was on."); err != nil {
		t.Fatal(err)
	}

	snapshot := readProjectSnapshot(workspace.New(st), project)
	if snapshot.failed != nil {
		t.Fatalf("failed = %v", snapshot.failed)
	}
	if snapshot.payload.Manuscript != "灯亮着，风从窗缝里进来。" {
		t.Fatalf("payload = %q", snapshot.payload.Manuscript)
	}
	if snapshot.source != "The lamp was on." {
		t.Fatalf("source = %q", snapshot.source)
	}
}

// The route waits for the session, so a book that cannot be opened leaves the shelf
// on screen and an open that cannot install clears the route it was holding.
func TestTheRouteWaitsForTheSession(t *testing.T) {
	a := newTestApp(t)
	project, err := a.ws.Store().CreateProject("雾港")
	if err != nil {
		t.Fatal(err)
	}
	a.shelf.pendingRoute = "/write/" + project.ID
	a.shelf.applyProjectSnapshot(readProjectSnapshot(a.ws, project))
	if a.session == nil {
		t.Fatalf("the book did not open: %q", a.lastError)
	}
	if a.shelf.pendingRoute != "" {
		t.Fatalf("the route was not consumed: %q", a.shelf.pendingRoute)
	}
	if got := a.router.Path(); got != "/write/"+project.ID {
		t.Fatalf("path = %q", got)
	}

	b := newTestApp(t)
	missing, err := b.ws.Store().CreateProject("无载荷")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(b.ws.Store().ProjectDir(missing.ID), "payload.json")); err != nil {
		t.Fatal(err)
	}
	b.shelf.pendingRoute = "/write/" + missing.ID
	b.shelf.applyProjectSnapshot(readProjectSnapshot(b.ws, missing))
	if b.session != nil {
		t.Fatalf("a book with no payload opened")
	}
	if b.shelf.pendingRoute != "" {
		t.Fatalf("a failed open kept its route: %q", b.shelf.pendingRoute)
	}
	if !strings.Contains(b.lastError, "payload.json 不存在") {
		t.Fatalf("lastError = %q", b.lastError)
	}
}

// Without a window there is no thread to hand work to, so an open completes before
// it returns. Most of the suite opens a book and reads the session on the next line.
func TestOpeningABookCompletesBeforeItReturns(t *testing.T) {
	a := newTestApp(t)
	project, err := a.ws.Store().CreateProject("灯下")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := a.ws.Store().LoadPayload(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	payload.Manuscript = "灯下有人在写字。"
	if err := a.ws.Store().SavePayload(project.ID, payload); err != nil {
		t.Fatal(err)
	}

	a.shelf.OpenProject(project)
	if a.session == nil {
		t.Fatalf("the book was not installed on return: %q", a.lastError)
	}
	if a.session.Payload.Manuscript != "灯下有人在写字。" {
		t.Fatalf("body = %q", a.session.Payload.Manuscript)
	}
	if got := a.router.Path(); got != "/write/"+project.ID {
		t.Fatalf("path = %q", got)
	}
}

// A deep link is checked on every frame until the session exists. While the
// store read for that book is still in flight, the route guard must not start
// another open that cancels the one before it.
func TestEnsureSessionForRouteSkipsAnInFlightOpen(t *testing.T) {
	a := &App{
		router: ui.NewRouter("/write/book-1"),
	}
	a.shelf = &shelfController{
		app:              a,
		projects:         []models.Project{{ID: "book-1"}},
		openingProjectID: "book-1",
	}
	a.shelf.ensureSessionForRoute()
	if a.shelf.openRun != 0 {
		t.Fatalf("the route guard restarted the in-flight open: openRun = %d", a.shelf.openRun)
	}
	if a.session != nil {
		t.Fatal("the route guard installed a session without a store read")
	}
}

// A deep link whose book cannot be read must land on the shelf instead of
// retrying the failed open on every frame.
func TestFailedOpenReturnsToTheShelf(t *testing.T) {
	a := newTestApp(t)
	missing, err := a.ws.Store().CreateProject("无常")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(a.ws.Store().ProjectDir(missing.ID), "payload.json")); err != nil {
		t.Fatal(err)
	}
	a.router.Replace("/write/" + missing.ID)
	a.shelf.pendingRoute = "/write/" + missing.ID

	a.shelf.applyProjectSnapshot(readProjectSnapshot(a.ws, missing))

	if got := a.router.Path(); got != "/library" {
		t.Fatalf("path after a failed open = %q, want /library", got)
	}
	if a.shelf.openingProjectID != "" {
		t.Fatalf("openingProjectID = %q after a failed open", a.shelf.openingProjectID)
	}
}
