package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// iOS reports payloadUnavailable when a project has no payload.json. The desktop
// must stop the same way: a blank book on the shelf would be saved over the remains
// of the original on the first keystroke.
func TestOpeningABookWithoutItsPayloadReportsAnError(t *testing.T) {
	a := newTestApp(t)
	project, err := a.store.CreateProject("断简")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(a.store.ProjectDir(project.ID), "payload.json")); err != nil {
		t.Fatal(err)
	}

	a.loadProject(project)

	if a.session != nil {
		t.Fatalf("opened a book with no payload: %+v", a.session.Project)
	}
	if !strings.Contains(a.lastError, "payload.json 不存在") {
		t.Fatalf("lastError = %q", a.lastError)
	}
}

// A readable payload still opens, so the guard cannot swallow every open.
func TestOpeningABookKeepsWorkingWithItsPayload(t *testing.T) {
	a := newTestApp(t)
	project, err := a.store.CreateProject("完篇")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := a.store.LoadPayload(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	payload.Manuscript = "灯亮着。"
	if err := a.store.SavePayload(project.ID, payload); err != nil {
		t.Fatal(err)
	}

	a.loadProject(project)

	if a.session == nil {
		t.Fatalf("a book with a payload did not open: %q", a.lastError)
	}
	if got := a.session.Editor.String(); got != "灯亮着。" {
		t.Fatalf("body = %q", got)
	}
}
