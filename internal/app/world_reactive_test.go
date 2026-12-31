package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
	"frthink/internal/core/workflow"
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
	a.world.setWorldSection("人物卡")
	a.world.setWorldCharacter(0)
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
	if !a.world.worldCharSortByNew {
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
	if selected := a.world.worldCharacterSignal().Peek(); selected != 1 {
		t.Fatalf("selected character = %d, want 1", selected)
	}

	// Aliases update both the selected detail and the index summary.
	card := &s.Payload.World.Characters[a.world.worldCharacterSignal().Peek()]
	card.Aliases = append(card.Aliases, "阿言")
	a.world.invalidateWorld()
	tt.Frame()
	if !tt.HasText("别名（逗号分隔）") || !tt.HasExactText("阿言") || !tt.HasText("身份乙；阿言") {
		t.Fatalf("alias did not reach the mounted page: %q", tt.Texts())
	}
	assertSamePage("adding an alias")

	card.Aliases = slices.Delete(card.Aliases, 0, 1)
	a.world.invalidateWorld()
	tt.Frame()
	if tt.HasExactText("阿言") || tt.HasText("身份乙；阿言") {
		t.Fatalf("removed alias stayed on the mounted page: %q", tt.Texts())
	}
	assertSamePage("removing an alias")

	// Creating a character appends an index row and selects its detail pane.
	a.world.createWorldCharacter(s, "顾言")
	s.scheduleSave(a)
	a.world.invalidateWorld()
	tt.Frame()
	if selected := a.world.worldCharacterSignal().Peek(); len(s.Payload.World.Characters) != 3 || selected != 2 {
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
	accept := a.confirm.accept
	if accept == nil {
		t.Fatal("delete character did not open confirmation")
	}
	// Accept the callback directly: the confirmation shell adds its own page
	// invalidation that is outside the world page's localized signals.
	writeSignal(a, a.confirm.open, false)
	a.confirm.accept = nil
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

func TestWorldEventsAndEntries(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	a.world.setWorldSection("事件卡")
	a.router.Replace("/world/" + a.session.Project.ID)
	settlePage(tt)

	if !tt.HasText("尚未选择事件卡") {
		t.Fatalf("expected empty event state, got %q", tt.Texts())
	}
	focusCreate(t, tt, "新建事件")
	tt.Type("码头交火")
	tt.Frame()
	if err := tt.Click("新建事件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if len(a.session.Payload.World.Events) != 1 {
		t.Fatalf("events count = %d, want 1", len(a.session.Payload.World.Events))
	}
	if got := a.session.Payload.World.Events[0].Title; got != "码头交火" {
		t.Fatalf("event title = %q, want %q", got, "码头交火")
	}
	if !tt.HasText("码头交火") || !tt.HasText("前因后果") {
		t.Fatalf("event detail missing after create: %q", tt.Texts())
	}

	if err := tt.Click("世界书"); err != nil {
		t.Fatal(err)
	}
	settlePage(tt)

	if !tt.HasText("尚未选择世界书条目") {
		t.Fatalf("expected empty worldbook state, got %q", tt.Texts())
	}
	focusCreate(t, tt, "新建条目")
	tt.Type("潮汐规律")
	tt.Frame()
	if err := tt.Click("新建条目"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if len(a.session.Payload.World.WorldbookEntries) != 1 {
		t.Fatalf("worldbook entries count = %d, want 1", len(a.session.Payload.World.WorldbookEntries))
	}
	entry := &a.session.Payload.World.WorldbookEntries[0]
	if entry.Title != "潮汐规律" {
		t.Fatalf("entry title = %q, want %q", entry.Title, "潮汐规律")
	}
	if got := entry.ResolvedActivationMode(); got != models.WorldbookConstant {
		t.Fatalf("default activation mode = %q, want %q", got, models.WorldbookConstant)
	}
	if !tt.HasText("常量") {
		t.Fatalf("expected 常量 mode label, got %q", tt.Texts())
	}

	if err := tt.Click("常量"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("关键词"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if got := entry.ResolvedActivationMode(); got != models.WorldbookKeyword {
		t.Fatalf("switched activation mode = %q, want %q", got, models.WorldbookKeyword)
	}
	if !tt.HasText("关键词（逗号分隔）") {
		t.Fatalf("expected keyword input after switching to 关键词: %q", tt.Texts())
	}

	if err := tt.Click("关键词"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("常量"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if got := entry.ResolvedActivationMode(); got != models.WorldbookConstant {
		t.Fatalf("reverted activation mode = %q, want %q", got, models.WorldbookConstant)
	}
	if tt.HasText("关键词（逗号分隔）") {
		t.Fatalf("keyword input still shown after switching back to 常量: %q", tt.Texts())
	}
}

func TestWorldDialogsAndBuildPage(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	a.world.setWorldSection("人物卡")
	a.router.Replace("/world/" + a.session.Project.ID)
	settlePage(tt)

	if err := tt.Click("分组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.world.worldGroupOpen.Peek() || !tt.HasText("人物分组") {
		t.Fatalf("worldGroupDialog did not open: %q", tt.Texts())
	}
	if err := tt.Click("新建分组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.session.Payload.World.CharacterGroups) != 1 {
		t.Fatalf("groups = %d, want 1", len(a.session.Payload.World.CharacterGroups))
	}
	if err := tt.Click("完成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if err := tt.Click("人物卡库"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.world.charLibraryOpen.Peek() || !tt.HasText("人物卡库为空") {
		t.Fatalf("charLibraryDialog did not open: %q", tt.Texts())
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	a.router.Push("/materials/worldbuild")
	settlePage(tt)
	if !tt.HasText("世界建立要求") || !tt.HasText("恢复出厂值") {
		t.Fatalf("settingsWorldBuildPage missing expected texts: %q", tt.Texts())
	}
}

func TestWorldRefreshNoAdditions(t *testing.T) {
	payload, err := workflow.ParseWorldRefresh(
		`{"style_notes":"` + prompts.NoAdditionsMarker + `","plot_events":"新线索"}`,
	)
	if err != nil {
		t.Fatal(err)
	}
	world := models.WorldBook{StyleNotes: "旧文风", PlotOutline: "旧主线"}
	models.MergeWorldRefresh(&world, payload)
	if world.StyleNotes != "旧文风" {
		t.Fatalf("style notes changed by plot response: %q", world.StyleNotes)
	}
	if world.PlotOutline != "旧主线\n新线索" {
		t.Fatalf("plot outline = %q", world.PlotOutline)
	}

	payload, err = workflow.ParseWorldRefresh(
		`{"style_notes":"短句","plot_events":"` + prompts.NoAdditionsMarker + `"}`,
	)
	if err != nil {
		t.Fatal(err)
	}
	models.MergeWorldRefresh(&world, payload)
	if world.StyleNotes != "旧文风\n短句" {
		t.Fatalf("style notes = %q", world.StyleNotes)
	}
	if world.PlotOutline != "旧主线\n新线索" {
		t.Fatalf("plot outline changed by style marker: %q", world.PlotOutline)
	}

	// Legacy callers may still set NoAdditions; it must not suppress a
	// sibling field that carries real text.
	models.MergeWorldRefresh(&world, models.WorldRefreshPayload{NoAdditions: true, PlotEvents: "后置线索"})
	if !strings.Contains(world.PlotOutline, "后置线索") {
		t.Fatalf("legacy NoAdditions suppressed plot events: %q", world.PlotOutline)
	}

	whole, err := workflow.ParseWorldRefresh(prompts.NoAdditionsMarker)
	if err != nil || !whole.NoAdditions {
		t.Fatalf("whole-response marker = %+v, err=%v", whole, err)
	}
}

func TestWorldRefreshRanges(t *testing.T) {
	text := strings.Repeat("雨😀a\n", 800)
	runes := []rune(text)
	chunks := workflow.PlanChunks(text, 0, 1500, 200)
	if len(chunks) == 0 {
		t.Fatal("no chunks planned")
	}
	for i, chunk := range chunks {
		if chunk.Start < 0 || chunk.End > len(runes) || chunk.Start >= chunk.End {
			t.Fatalf("chunk %d has invalid range [%d,%d)", i, chunk.Start, chunk.End)
		}
		want := string(runes[chunk.Start:chunk.End])
		if got := chunk.TextFrom(text); got != want {
			t.Fatalf("chunk [%d,%d) = %q, want %q", chunk.Start, chunk.End, got, want)
		}
		if i > 0 && chunk.Start >= chunks[i-1].End {
			t.Fatalf("chunk %d does not overlap its predecessor: %+v", i, chunks)
		}
	}
	resumed := workflow.PlanChunks(text, 300, 1500, 200)
	if len(resumed) == 0 || resumed[0].Start != 300 || resumed[len(resumed)-1].End != len(runes) {
		t.Fatalf("resumed chunks = %+v", resumed)
	}
}
