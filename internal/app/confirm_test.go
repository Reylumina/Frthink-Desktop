package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestInWindowConfirmDelete(t *testing.T) {
	a := newTestApp(t)
	accepted := false
	a.confirm.ask("确认删除", "删除「示例书稿」？", true, func() { accepted = true })
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	if !tt.HasText("确认删除") || !tt.HasText("删除「示例书稿」？") {
		t.Fatalf("dialog = %q", tt.Texts())
	}
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !accepted {
		t.Fatal("the accepted action did not run")
	}
	if a.confirm.open.Peek() {
		t.Fatal("dialog stayed open after deleting")
	}
}

// Updating an already-open confirmation swaps its title, message and action
// reactively without invalidating the dialog layer or the page behind it.
func TestAskConfirmUpdatesOpenDialogReactively(t *testing.T) {
	a := newTestApp(t)
	first := false
	second := false
	a.confirm.ask("第一次确认", "第一条提示", false, func() { first = true })
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()
	if !tt.HasExactText("第一次确认") || !tt.HasExactText("第一条提示") || !tt.HasExactText("确定") {
		t.Fatalf("initial dialog = %q", tt.Texts())
	}
	assertReactiveClean(t, tt)

	rev := a.rev.Peek()
	from := len(tt.Remakes())
	a.confirm.ask("第二次确认", "第二条提示", true, func() { second = true })
	tt.Frame()
	if !a.confirm.open.Peek() {
		t.Fatal("updating the open confirmation closed it")
	}
	if !tt.HasExactText("第二次确认") || !tt.HasExactText("第二条提示") || !tt.HasExactText("删除") {
		t.Fatalf("updated dialog = %q", tt.Texts())
	}
	if tt.HasExactText("第一次确认") || tt.HasExactText("第一条提示") || tt.HasExactText("确定") {
		t.Fatalf("stale dialog content stayed: %q", tt.Texts())
	}
	if a.rev.Peek() != rev {
		t.Fatalf("updating the confirmation bumped rev from %d to %d", rev, a.rev.Peek())
	}
	if remakes := remakesSince(tt, from); len(remakes) != 0 {
		t.Fatalf("updating the confirmation remade %v", remakeLocations(remakes))
	}
	assertReactiveClean(t, tt)

	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if first || !second {
		t.Fatalf("accept actions: first=%v second=%v", first, second)
	}
	if a.confirm.open.Peek() {
		t.Fatal("dialog stayed open after accepting")
	}
	assertReactiveClean(t, tt)
}

func TestConfirmDeleteCharacterByIDSurvivesMutatedSlice(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("人物删除测试")
	s := a.session
	charA := models.NewCharacterCard("沈默")
	charB := models.NewCharacterCard("林晚")
	s.Payload.World.Characters = []models.CharacterCard{charA, charB}
	a.world.setWorldSection("人物卡")
	a.world.setWorldCharacter(0)

	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/world/" + s.Project.ID)
	settlePage(tt)

	if err := tt.Click("删除人物"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// Mutate slice while confirm dialog is open: prepend a new character so
	// charA shifts from index 0 to index 1.
	charC := models.NewCharacterCard("顾言")
	s.Payload.World.Characters = append([]models.CharacterCard{charC}, s.Payload.World.Characters...)

	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if len(s.Payload.World.Characters) != 2 {
		t.Fatalf("characters len = %d, want 2: %+v", len(s.Payload.World.Characters), s.Payload.World.Characters)
	}
	if s.Payload.World.Characters[0].ID != charC.ID || s.Payload.World.Characters[1].ID != charB.ID {
		t.Fatalf("wrong character deleted: got %q, %q", s.Payload.World.Characters[0].Name, s.Payload.World.Characters[1].Name)
	}
}
