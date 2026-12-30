package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRouteToAnotherBookReplacesMismatchedSession(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("甲")
	first := a.session

	second, err := a.ws.Store().CreateProject("乙")
	if err != nil {
		t.Fatal(err)
	}
	a.shelf.RefreshProjects()
	a.shelf.OpenProject(second)
	if a.session == nil || a.session.Project.ID != second.ID {
		t.Fatalf("second book did not open: %+v", a.session)
	}

	a.router.Replace("/write/" + first.Project.ID)
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	if a.session == nil || a.session.Project.ID != first.Project.ID {
		t.Fatalf("route did not restore the matching session: %+v", a.session)
	}
	if tt.HasText("正在打开书项目…") {
		t.Fatalf("writer stayed on the loading page: %q", tt.Texts())
	}
}
