package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// World shares Writer's Space6 workbench-header edge while its fields stay in
// the centered content band.
func TestWorldHeaderSharesWriterLeftEdge(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("对齐的书")
	id := a.session.Project.ID
	tt := ui.NewTester(a.View, 1440, 900)
	a.router.Replace("/write/" + id)
	settlePage(tt)
	writerX, ok := leftEdgeOf(tt, "对齐的书")
	if !ok {
		t.Fatalf("no writer header title: %v", tt.Texts())
	}
	a.router.Replace("/world/" + a.session.Project.ID)
	a.setWorldSection("概览")
	a.worldOverviewExpanded = true
	a.Invalidate()
	settlePage(tt)

	title, ok := leftEdgeOf(tt, "世界")
	if !ok {
		t.Fatalf("no masthead title: %v", tt.Texts())
	}
	if absFloat(title-writerX) > 1 {
		t.Fatalf("world header x = %.1f, want writer edge %.1f", title, writerX)
	}
	if field, ok := leftEdgeOf(tt, "世界设定"); !ok || field <= title {
		t.Fatalf("world field should remain in the content band: %q", tt.Texts())
	}
}

// leftEdgeOf returns the left edge of the first element showing this text outside the
// sidebar, which carries a nav row for every page name.
func leftEdgeOf(tt *ui.Tester, text string) (float32, bool) {
	for _, info := range tt.AccessAll() {
		if info.Name == text && info.Bounds.W > 0 && info.Bounds.X > SidebarWidthWide+1 {
			return info.Bounds.X, true
		}
	}
	return 0, false
}

func TestWorkbenchPagesShareTopBar(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("统一顶栏")
	id := a.session.Project.ID
	tt := ui.NewTester(a.View, 1440, 900)
	probes := []struct {
		route  string
		title  string
		action string
	}{
		{"/write/" + id, "统一顶栏", "正文"},
		{"/read/" + id, "统一顶栏", "翻译"},
		{"/library", "书架", "导入存档"},
		{"/world/" + id, "世界", "保存"},
		{"/universe", "宇宙", "返回"},
	}
	var titleX, titleY float32
	for i, probe := range probes {
		a.router.Replace(probe.route)
		settlePage(tt)
		var title ui.AccessInfo
		found := false
		for _, info := range tt.AccessAll() {
			if info.Name == probe.title && info.Bounds.W > 0 && info.Bounds.X > SidebarWidthWide+1 {
				if !found || info.Bounds.Y < title.Bounds.Y {
					title = info
					found = true
				}
			}
		}
		if !found {
			t.Fatalf("%s has no header title %q", probe.route, probe.title)
		}
		actions := accessWithRoleAndName(tt, ui.RoleButton, probe.action)
		if len(actions) == 0 {
			t.Fatalf("%s has no header action %q", probe.route, probe.action)
		}
		if actions[0].Bounds.H != ControlHeight {
			t.Fatalf("%s action height = %.1f, want %.1f", probe.route, actions[0].Bounds.H, ControlHeight)
		}
		centerY := title.Bounds.Y + title.Bounds.H/2
		if title.Bounds.H > 24 {
			t.Fatalf("%s title height = %.1f, want compact heading", probe.route, title.Bounds.H)
		}
		if i == 0 {
			titleX, titleY = title.Bounds.X, centerY
			continue
		}
		if absFloat(title.Bounds.X-titleX) > 1 || absFloat(centerY-titleY) > 1 {
			t.Fatalf("%s title at (%.1f, %.1f), want (%.1f, %.1f)", probe.route, title.Bounds.X, centerY, titleX, titleY)
		}
	}
}

func absFloat(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
