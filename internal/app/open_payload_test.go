package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"frthink/internal/core/store"
)

// A project with no payload.json must fail to open and report it missing: a blank
// book on the shelf would be saved over the remains of the original on the first
// keystroke.
func TestOpenBookMissingPayload(t *testing.T) {
	a := newTestApp(t)
	project, err := a.ws.Store().CreateProject("断简")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(a.ws.Store().ProjectDir(project.ID), "payload.json")); err != nil {
		t.Fatal(err)
	}

	a.shelf.loadProject(project)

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
	project, err := a.ws.Store().CreateProject("完篇")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := a.ws.Store().LoadPayload(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	payload.Manuscript = "灯亮着。"
	if err := a.ws.Store().SavePayload(project.ID, payload); err != nil {
		t.Fatal(err)
	}

	a.shelf.loadProject(project)

	if a.session == nil {
		t.Fatalf("a book with a payload did not open: %q", a.lastError)
	}
	if got := a.session.Body.String(); got != "灯亮着。" {
		t.Fatalf("body = %q", got)
	}
}

func TestMissingPayload(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("缺载荷")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(st.ProjectDir(project.ID), "payload.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LoadPayload(project.ID); !errors.Is(err, store.ErrPayloadMissing) {
		t.Fatalf("LoadPayload missing err = %v, want ErrPayloadMissing", err)
	}
}

func TestBranchMissingPayload(t *testing.T) {
	a := newTestApp(t)
	project, err := a.ws.Store().CreateProject("缺载荷")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(a.ws.Store().ProjectDir(project.ID), "payload.json")); err != nil {
		t.Fatal(err)
	}
	a.shelf.CreateBranch(project)
	if !strings.Contains(a.lastError, "payload.json 不存在") {
		t.Fatalf("lastError = %q, want missing-payload error", a.lastError)
	}
	projects, err := a.ws.Store().LoadProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 {
		t.Fatalf("CreateBranch left a partial branch: %+v", projects)
	}
}
