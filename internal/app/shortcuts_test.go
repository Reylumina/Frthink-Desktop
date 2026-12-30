package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The keys every word processor has. They go through the window rather than the focused
// field, so they work while the author is typing in the manuscript.
func TestTheWindowShortcutsReachTheirPages(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("快捷键的书")
	id := a.session.Project.ID
	a.session.Body.Set("第一章 雨\n灯亮着。")
	a.router.Replace("/write/" + id)

	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	tt.Key(ui.Cmd, ui.KeyS)
	waitFor(t, "the save toast", func() bool {
		tt.Frame()
		return tt.HasText("已保存")
	})
	payload, err := a.ws.Store().LoadPayload(id)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(payload.Manuscript, "灯亮着") {
		t.Fatalf("the saved manuscript is %q", payload.Manuscript)
	}

	tt.Key(ui.Cmd, ui.Key2)
	tt.Frame()
	if got := a.router.Path(); got != "/read/"+id {
		t.Fatalf("Cmd+2 went to %q", got)
	}

	tt.Key(ui.Cmd, ui.Key1)
	tt.Frame()
	if got := a.router.Path(); got != "/write/"+id {
		t.Fatalf("Cmd+1 went to %q", got)
	}

	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	if got := a.router.Path(); got != "/settings" {
		t.Fatalf("Cmd+, went to %q", got)
	}
}

// Without an open book the page keys go to the shelf instead of opening a route that has
// nothing to show.
func TestThePageShortcutsFallBackToTheShelf(t *testing.T) {
	a := newTestApp(t)
	a.router.Replace("/library")
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()

	tt.Key(ui.Cmd, ui.Key2)
	tt.Frame()
	if got := a.router.Path(); got != "/library" {
		t.Fatalf("Cmd+2 with no book went to %q", got)
	}
}
