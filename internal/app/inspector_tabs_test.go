package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The right column carries three pages on a desktop: the plot map, the materials
// that go into the prompt, and the request log. iOS shows each as its own sheet
// because a phone has room for one at a time; here they share one column, so the
// tabs have to switch it without leaving the desk.
func TestTheRightColumnSwitchesPages(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1600, 900)
	newBook(t, tt)
	tt.Frame()

	a.inspectorHidden = false
	tt.Frame()

	if err := tt.Click("信息栏 · 资料"); err != nil {
		t.Fatalf("the materials tab is missing: %v", err)
	}
	if a.inspectorTab != inspectorTabMaterial {
		t.Fatalf("tab = %q", a.inspectorTab)
	}
	tt.Frame()
	if err := tt.Click("信息栏 · 提示词"); err != nil {
		t.Fatalf("the request log tab is missing: %v", err)
	}
	if a.inspectorTab != inspectorTabPrompt {
		t.Fatalf("tab = %q", a.inspectorTab)
	}
	tt.Frame()
	if err := tt.Click("信息栏 · 剧情"); err != nil {
		t.Fatalf("the plot tab is missing: %v", err)
	}
	if a.inspectorTab != inspectorTabPlot {
		t.Fatalf("tab = %q", a.inspectorTab)
	}
}

// The column keeps its shape when hidden and reopened: the author returns to the
// page they were reading rather than to the first tab.
func TestTheHiddenColumnReopensOnTheSamePage(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1600, 900)
	newBook(t, tt)
	tt.Frame()

	a.inspectorHidden = false
	a.inspectorTab = inspectorTabPrompt
	tt.Frame()
	if err := tt.Click("隐藏信息栏"); err != nil {
		t.Fatalf("the hide control is missing: %v", err)
	}
	if !a.inspectorHidden {
		t.Fatal("the column stayed open")
	}
	a.inspectorHidden = false
	tt.Frame()
	if a.inspectorTab != inspectorTabPrompt {
		t.Fatalf("reopened on %q", a.inspectorTab)
	}
}
