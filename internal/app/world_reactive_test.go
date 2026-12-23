package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestWorldCharacterEditsUpdateMountedPage(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("世界响应")
	s := a.session
	newer := models.NewCharacterCard("阿甲")
	newer.Identity = "身份甲"
	newer.UpdatedAt = models.Date{Time: time.Now()}
	older := models.NewCharacterCard("新人")
	older.Identity = "身份乙"
	older.UpdatedAt = models.Date{Time: time.Now().Add(-time.Hour)}
	s.Payload.World.Characters = []models.CharacterCard{newer, older}
	a.setWorldSection("人物卡")
	a.setWorldCharacter(0)
	a.router.Replace("/world/" + s.Project.ID)

	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 820)
	t.Cleanup(tt.Close)
	settlePage(tt)
	if builds != 1 {
		t.Fatalf("initial world view built %d times, want 1", builds)
	}
	assertReactiveClean(t, tt)
	pageRev := a.rev.Peek()

	rowOrder := func() []string {
		known := make(map[string]bool, len(a.session.Payload.World.Characters))
		for i := range a.session.Payload.World.Characters {
			known[a.session.Payload.World.Characters[i].Name] = true
		}
		var names []string
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleButton && known[info.Name] {
				names = append(names, info.Name)
			}
		}
		return names
	}
	if got := rowOrder(); !slices.Equal(got, []string{"新人", "阿甲"}) {
		t.Fatalf("initial index order = %v, want [新人 阿甲]", got)
	}
	assertSamePage := func(name string) {
		t.Helper()
		if got := a.rev.Peek(); got != pageRev {
			t.Fatalf("%s bumped page rev %d -> %d", name, pageRev, got)
		}
		if builds != 1 {
			t.Fatalf("%s rebuilt the view %d times", name, builds)
		}
		assertReactiveClean(t, tt)
	}

	// Sorting toggles the list order and the action label in place.
	if err := tt.Click("按姓名"); err != nil {
		t.Fatalf("toggle character sort: %v", err)
	}
	tt.Frame()
	if !a.worldCharSortByNew {
		t.Fatal("sort toggle did not switch to recent order")
	}
	if got := rowOrder(); !slices.Equal(got, []string{"阿甲", "新人"}) {
		t.Fatalf("sorted index order = %v, want [阿甲 新人]", got)
	}
	if !tt.HasExactText("最近更新") || tt.HasExactText("按姓名") {
		t.Fatalf("sort action label did not update: %q", tt.Texts())
	}
	assertSamePage("toggling character sort")

	if err := tt.Click("新人"); err != nil {
		t.Fatalf("select character: %v", err)
	}
	tt.Frame()
	if selected := a.worldCharacterSignal().Peek(); selected != 1 {
		t.Fatalf("selected character = %d, want 1", selected)
	}

	// Aliases update both the selected detail and the index summary.
	card := &s.Payload.World.Characters[a.worldCharacterSignal().Peek()]
	card.Aliases = append(card.Aliases, "阿言")
	a.invalidateWorld()
	tt.Frame()
	if !tt.HasText("别名：阿言") || !tt.HasText("身份乙；阿言") {
		t.Fatalf("alias did not reach the mounted page: %q", tt.Texts())
	}
	assertSamePage("adding an alias")

	card.Aliases = slices.Delete(card.Aliases, 0, 1)
	a.invalidateWorld()
	tt.Frame()
	if tt.HasText("别名：阿言") || tt.HasText("身份乙；阿言") {
		t.Fatalf("removed alias stayed on the mounted page: %q", tt.Texts())
	}
	assertSamePage("removing an alias")

	// Creating a character appends an index row and selects its detail pane.
	a.createWorldCharacter(s, "顾言")
	s.scheduleSave(a)
	a.invalidateWorld()
	tt.Frame()
	if selected := a.worldCharacterSignal().Peek(); len(s.Payload.World.Characters) != 3 || selected != 2 {
		t.Fatalf("characters = %d, selected = %d; want 3 and 2", len(s.Payload.World.Characters), selected)
	}
	if got := rowOrder(); !slices.Contains(got, "顾言") {
		t.Fatalf("created character row is missing: %v", got)
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "姓名")
	if !ok || field.Value != "顾言" {
		t.Fatalf("created character detail = %+v, %v; texts = %q", field, ok, tt.Texts())
	}
	assertSamePage("creating a character")

	// Deleting the selected character switches the detail to the remaining one.
	if err := tt.Click("删除人物"); err != nil {
		t.Fatalf("open delete confirmation: %v", err)
	}
	tt.Frame()
	accept := a.confirmAccept
	if accept == nil {
		t.Fatal("delete character did not open confirmation")
	}
	// Accept the callback directly: the confirmation shell adds its own page
	// invalidation that is outside the world page's localized signals.
	writeSignal(a, a.confirmOpen, false)
	a.confirmAccept = nil
	accept()
	tt.Frame()
	if len(s.Payload.World.Characters) != 2 {
		t.Fatalf("characters after delete = %d, want 2", len(s.Payload.World.Characters))
	}
	if got := rowOrder(); slices.Contains(got, "顾言") {
		t.Fatalf("deleted character row stayed visible: %v", got)
	}
	field, ok = tt.AccessByRole(ui.RoleTextField, "姓名")
	if !ok || field.Value != "阿甲" {
		t.Fatalf("detail after delete = %+v, %v; texts = %q", field, ok, tt.Texts())
	}
	assertSamePage("deleting a character")

	// Typing a name updates the index row without remaking the focused field.
	tt.ClickAt(field.Bounds.Center())
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("阿甲改")
	tt.Frame()
	if !tt.Focused("姓名") {
		t.Fatal("character name input lost focus while typing")
	}
	if got := s.Payload.World.Characters[0].Name; got != "阿甲改" {
		t.Fatalf("character name after typing = %q, want 阿甲改", got)
	}
	if got := rowOrder(); !slices.Contains(got, "阿甲改") {
		t.Fatalf("renamed character row did not update: %v", got)
	}
	assertSamePage("typing a character name")
}
