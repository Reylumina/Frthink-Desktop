package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"frthink/internal/core/store"
)

// readProjectSnapshot is the blocking half of an open, so the fault a missing
// payload produces must come back as data rather than as a UI call.
func TestReadProjectSnapshotReportsAMissingPayload(t *testing.T) {
	a := newTestApp(t)
	project, err := a.store.CreateProject("断简")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(a.store.ProjectDir(project.ID), "payload.json")); err != nil {
		t.Fatal(err)
	}

	snapshot := readProjectSnapshot(a.store, project)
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

	snapshot := readProjectSnapshot(st, project)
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
	project, err := a.store.CreateProject("雾港")
	if err != nil {
		t.Fatal(err)
	}
	a.pendingRoute = "/write/" + project.ID
	a.applyProjectSnapshot(readProjectSnapshot(a.store, project))
	if a.session == nil {
		t.Fatalf("the book did not open: %q", a.lastError)
	}
	if a.pendingRoute != "" {
		t.Fatalf("the route was not consumed: %q", a.pendingRoute)
	}
	if got := a.router.Path(); got != "/write/"+project.ID {
		t.Fatalf("path = %q", got)
	}

	b := newTestApp(t)
	missing, err := b.store.CreateProject("无载荷")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(b.store.ProjectDir(missing.ID), "payload.json")); err != nil {
		t.Fatal(err)
	}
	b.pendingRoute = "/write/" + missing.ID
	b.applyProjectSnapshot(readProjectSnapshot(b.store, missing))
	if b.session != nil {
		t.Fatalf("a book with no payload opened")
	}
	if b.pendingRoute != "" {
		t.Fatalf("a failed open kept its route: %q", b.pendingRoute)
	}
	if !strings.Contains(b.lastError, "payload.json 不存在") {
		t.Fatalf("lastError = %q", b.lastError)
	}
}

// Without a window there is no thread to hand work to, so an open completes before
// it returns. Most of the suite opens a book and reads the session on the next line.
func TestOpeningABookCompletesBeforeItReturns(t *testing.T) {
	a := newTestApp(t)
	project, err := a.store.CreateProject("灯下")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := a.store.LoadPayload(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	payload.Manuscript = "灯下有人在写字。"
	if err := a.store.SavePayload(project.ID, payload); err != nil {
		t.Fatal(err)
	}

	a.OpenProject(project)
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
