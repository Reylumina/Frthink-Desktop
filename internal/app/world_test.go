package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestWorldCharacterDetailScrollsInViewport(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 720)
	newBook(t, tt)
	tt.Frame()

	card := models.NewCharacterCard("林雾")
	card.Identity = "港城码头调度员"
	card.Personality = "沉着、克制"
	a.session.Payload.World.Characters = []models.CharacterCard{card}
	a.world.setWorldSection("人物卡")
	a.world.setWorldCharacter(0)
	a.router.Replace("/world/" + a.session.Project.ID)
	settlePage(tt)

	// Scroll inside the right-hand character detail pane (x=800, y=450).
	tt.Scroll(ui.Point{X: 800, Y: 450}, 0, 320)
	tt.Frame()

	if !tt.HasText("启用这张人物卡") {
		t.Fatalf("after scrolling down, bottom checkbox should be visible in viewport: %q", tt.Texts())
	}
}

// World shares Writer's Space6 workbench-header edge while its fields stay in
// the centered content band.
func TestWorldHeaderSharesWriterLeftEdge(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("对齐的书")
	id := a.session.Project.ID
	tt := ui.NewTester(a.View, 1440, 1400)
	a.router.Replace("/write/" + id)
	settlePage(tt)
	writerX, ok := leftEdgeOf(tt, "对齐的书")
	if !ok {
		t.Fatalf("no writer header title: %v", tt.Texts())
	}
	a.router.Replace("/world/" + a.session.Project.ID)
	a.world.setWorldSection("概览")
	a.world.worldOverviewExpanded = true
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
	tt := ui.NewTester(a.View, 1440, 1400)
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
		actions := byRole(tt, ui.RoleButton, probe.action)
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

// A refresh runs in the background while the author can still edit world
// cards. Approving it must add only the lines the model produced, not replace
// the fields the author changed in the meantime.
func TestMergeWorldRefreshSnapshotPreservesLiveCardEdits(t *testing.T) {
	card := models.NewCharacterCard("林渊")
	card.Identity = "少年"
	card.Aliases = []string{"阿渊"}
	world := models.WorldBook{
		Characters:  []models.CharacterCard{card},
		PlotOutline: "旧主线",
		StyleNotes:  "旧文风",
	}
	baseline := models.SnapshotWorldRefreshBaseline(world)

	// Working copy the background refresh mutates.
	refreshed := world
	refreshed.Characters = append([]models.CharacterCard(nil), world.Characters...)
	models.MergeWorldRefresh(&refreshed, models.WorldRefreshPayload{Characters: []models.WorldRefreshCharacter{{
		Name:     "林渊",
		Aliases:  []string{"玄衣"},
		Identity: "剑客",
	}}})

	// Live world changed while the request was in flight.
	live := world
	live.Characters = append([]models.CharacterCard(nil), world.Characters...)
	live.Characters[0].Identity = "少年\n作者新设定"
	live.Characters[0].Aliases = append([]string(nil), world.Characters[0].Aliases...)
	live.PlotOutline = "旧主线\n作者新线索"

	models.MergeWorldRefreshSnapshot(&live, refreshed, baseline)

	liveCard := live.Characters[0]
	if !strings.Contains(liveCard.Identity, "作者新设定") || !strings.Contains(liveCard.Identity, "剑客") {
		t.Fatalf("identity lost an edit or the refresh line: %q", liveCard.Identity)
	}
	if !strings.Contains(strings.Join(liveCard.Aliases, ","), "玄衣") || !strings.Contains(strings.Join(liveCard.Aliases, ","), "阿渊") {
		t.Fatalf("aliases = %#v", liveCard.Aliases)
	}
	if !strings.Contains(live.PlotOutline, "作者新线索") {
		t.Fatalf("plot outline lost the author's line: %q", live.PlotOutline)
	}
	if strings.Count(liveCard.Identity, "少年") != 1 {
		t.Fatalf("baseline text was duplicated: %q", liveCard.Identity)
	}
}

// Deleting a card while a refresh is in flight must not let the approval
// resurrect it, and cards the refresh creates are still appended.
func TestMergeWorldRefreshSnapshotRespectsDeletesAndAddsNewCards(t *testing.T) {
	card := models.NewCharacterCard("林渊")
	world := models.WorldBook{Characters: []models.CharacterCard{card}}
	baseline := models.SnapshotWorldRefreshBaseline(world)
	refreshed := world
	refreshed.Characters = append([]models.CharacterCard(nil), world.Characters...)
	models.MergeWorldRefresh(&refreshed, models.WorldRefreshPayload{Characters: []models.WorldRefreshCharacter{
		{Name: "林渊", Identity: "剑客"},
		{Name: "苏晚", Identity: "医师"},
	}})

	live := models.WorldBook{}
	models.MergeWorldRefreshSnapshot(&live, refreshed, baseline)

	if len(live.Characters) != 1 || live.Characters[0].Name != "苏晚" {
		t.Fatalf("characters = %#v, want only the new card", live.Characters)
	}
}
