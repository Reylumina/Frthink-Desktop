package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/roleplayview"
	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
)

func openRoleplayTestBook(t *testing.T) (*App, *ui.Tester, string) {
	t.Helper()
	a := newTestApp(t)
	a.NewProject("测试演绎书")
	project := a.session.Project
	tt := ui.NewTester(a.View, 1280, 820)
	tt.Frame()
	if err := tt.Click("演绎"); err != nil {
		t.Fatalf("click sidebar 演绎: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if want := routeRoleplay(project.ID); a.router.Path() != want {
		t.Fatalf("route = %q, want %q", a.router.Path(), want)
	}
	return a, tt, project.ID
}

func TestRoleplaySidebarNavigation(t *testing.T) {
	a, tt, id := openRoleplayTestBook(t)
	if !tt.HasText("自由演绎") {
		t.Fatalf("expected roleplay header 自由演绎, texts=%q", tt.Texts())
	}
	if !isRoleplayRoute(a.router.Path()) || projectIDFromPath(a.router.Path()) != id {
		t.Fatalf("unexpected route %q for project %q", a.router.Path(), id)
	}
	for _, label := range []string{"演出", "手机", "地图与移动", "演绎配置"} {
		if !tt.HasText(label) {
			t.Fatalf("missing roleplay tab %q, texts=%q", label, tt.Texts())
		}
	}
	if !a.navActive(routeRoleplay(id)) {
		t.Fatalf("expected 演绎 nav item to be active on %q", a.router.Path())
	}
}

func TestRoleplayEmptyMapGuardAndWorldConfigPersistence(t *testing.T) {
	a, tt, id := openRoleplayTestBook(t)

	// Clear locations to trigger the empty-map guard banner.
	a.roleplay.archive.World.Locations = nil
	if sess := a.roleplay.activeSessionPtr(); sess != nil {
		sess.World.Locations = nil
	}
	a.roleplay.saveArchive()
	tt.Frame()

	if !tt.HasText("暂无可用场景，请先在演绎配置中建立地点或从正文归纳") {
		t.Fatalf("expected empty-map guard banner, texts=%q", tt.Texts())
	}

	// Add a location and save via OnWorldConfigChanged callback path.
	if sess := a.roleplay.activeSessionPtr(); sess != nil {
		sess.World.Locations = []roleplay.Location{{ID: "loc:hall", Name: "议事厅"}}
		sess.World.StartLocationID = "loc:hall"
		sess.World.PlayerLocationID = "loc:hall"
	}
	a.roleplay.handleWorldConfigChanged()
	tt.Frame()

	if tt.HasText("暂无可用场景，请先在演绎配置中建立地点或从正文归纳") {
		t.Fatalf("expected empty-map guard banner to disappear after adding location")
	}

	reloaded, ok, err := a.ws.LoadRoleplayArchive(id)
	if err != nil {
		t.Fatalf("LoadRoleplayArchive: %v", err)
	}
	if !ok {
		t.Fatalf("expected persisted roleplay archive for project %q", id)
	}
	if len(reloaded.World.Locations) != 1 || reloaded.World.Locations[0].ID != "loc:hall" {
		t.Fatalf("unexpected persisted locations: %+v", reloaded.World.Locations)
	}
}

func TestRoleplayNewSaveAndBranchSwitch(t *testing.T) {
	a, tt, id := openRoleplayTestBook(t)
	s := a.session
	if s == nil {
		t.Fatal("expected active session")
	}
	firstID := a.roleplay.archive.ActiveID
	a.roleplay.newSave("支线一")
	tt.Frame()

	if len(a.roleplay.archive.Sessions) != 2 {
		t.Fatalf("sessions = %d, want 2", len(a.roleplay.archive.Sessions))
	}
	secondID := a.roleplay.archive.ActiveID
	if secondID == firstID {
		t.Fatalf("expected ActiveID to switch to new branch")
	}

	a.roleplay.selectSession(firstID)
	if a.roleplay.archive.ActiveID != firstID {
		t.Fatalf("ActiveID = %q, want %q", a.roleplay.archive.ActiveID, firstID)
	}

	reloaded, ok, err := a.ws.LoadRoleplayArchive(id)
	if err != nil || !ok {
		t.Fatalf("LoadRoleplayArchive ok=%v err=%v", ok, err)
	}
	if len(reloaded.Sessions) != 2 || reloaded.ActiveID != firstID {
		t.Fatalf("unexpected persisted archive sessions=%d active=%q", len(reloaded.Sessions), reloaded.ActiveID)
	}

	// Verify switching is blocked when a task is active.
	_, run, cancel := a.roleplay.task.Start(t.Context())
	defer func() {
		cancel()
		a.roleplay.task.Finish(run)
	}()
	a.roleplay.selectSession(secondID)
	if a.roleplay.archive.ActiveID != firstID {
		t.Fatalf("expected session switch to be blocked while task is busy")
	}
	if got := a.roleplay.errorText.Peek(); got != "当前书稿有进行中的演绎任务，请先停止后再切换" {
		t.Fatalf("unexpected busy switch error: %q", got)
	}
}

func TestRoleplayPostMomentAndDeterministicActions(t *testing.T) {
	a, tt, id := openRoleplayTestBook(t)
	s := a.session
	if s == nil {
		t.Fatal("expected active session")
	}

	// Seed two locations with a 1-slot route.
	sess := a.roleplay.ensureSessionForAction(s)
	sess.World.Locations = []roleplay.Location{
		{ID: "loc:home", Name: "公寓"},
		{ID: "loc:cafe", Name: "咖啡馆"},
	}
	sess.World.Routes = []roleplay.Route{
		{FromID: "loc:home", ToID: "loc:cafe", CostSlots: 1, Label: "步行"},
	}
	sess.World.StartLocationID = "loc:home"
	sess.World.PlayerLocationID = "loc:home"
	sess.World.Clock = roleplay.WorldClock{Year: 1, Month: 4, Day: 1, Slot: roleplay.SlotMorning}
	a.roleplay.saveArchive()

	// Move deterministically (advances 1 slot: MORNING -> AFTERNOON).
	a.roleplay.moveTo(s, "loc:cafe")
	if got := a.roleplay.activeSessionPtr().World.PlayerLocationID; got != "loc:cafe" {
		t.Fatalf("player location = %q, want loc:cafe", got)
	}
	if got := a.roleplay.activeSessionPtr().World.Clock.Slot; got != roleplay.SlotAfternoon {
		t.Fatalf("clock slot after move = %q, want AFTERNOON", got)
	}

	// Advance time deterministically (AFTERNOON -> EVENING).
	a.roleplay.advanceTime(s, 1)
	if got := a.roleplay.activeSessionPtr().World.Clock.Slot; got != roleplay.SlotEvening {
		t.Fatalf("clock slot after advance = %q, want EVENING", got)
	}

	// Post a moment and verify persistence.
	a.roleplay.tab.Set(roleplayview.TabPhone)
	a.roleplay.phoneTab.Set(roleplayview.PhoneMoments)
	a.roleplay.postMoment(s, "傍晚的咖啡馆真安静。")
	tt.Frame()

	if !tt.HasText("傍晚的咖啡馆真安静。") {
		t.Fatalf("expected posted moment text in phone moments tab, texts=%q", tt.Texts())
	}

	reloaded, ok, err := a.ws.LoadRoleplayArchive(id)
	if err != nil || !ok {
		t.Fatalf("LoadRoleplayArchive ok=%v err=%v", ok, err)
	}
	rs := reloaded.Sessions[0]
	if rs.World.PlayerLocationID != "loc:cafe" || rs.World.Clock.Slot != roleplay.SlotEvening {
		t.Fatalf("persisted world mismatch: loc=%q slot=%q", rs.World.PlayerLocationID, rs.World.Clock.Slot)
	}
	if len(rs.World.Moments) != 1 || rs.World.Moments[0].Text != "傍晚的咖啡馆真安静。" {
		t.Fatalf("persisted moments mismatch: %+v", rs.World.Moments)
	}
}

func TestRoleplayBlockingEventConfirmAndScheduleDispatch(t *testing.T) {
	a, tt, _ := openRoleplayTestBook(t)
	s := a.session
	if s == nil {
		t.Fatal("expected active session")
	}

	s.Payload.World.Characters = []models.CharacterCard{
		{
			ID:   "c1",
			Name: "林渊",
			Schedule: []models.CharacterScheduleSlot{
				{Slot: "下午", LocationID: "loc:cafe", Activity: "喝咖啡"},
			},
		},
	}

	sess := a.roleplay.ensureSessionForAction(s)
	sess.World.Locations = []roleplay.Location{
		{ID: "loc:home", Name: "公寓"},
		{ID: "loc:cafe", Name: "咖啡馆"},
	}
	sess.World.Routes = []roleplay.Route{
		{FromID: "loc:home", ToID: "loc:cafe", CostSlots: 1, Label: "步行"},
	}
	sess.World.StartLocationID = "loc:home"
	sess.World.PlayerLocationID = "loc:home"
	sess.World.Clock = roleplay.WorldClock{Year: 1, Month: 4, Day: 1, Slot: roleplay.SlotMorning}
	sess.World.PresetEvents = []roleplay.SceneEvent{
		{ID: "ev:door", Label: "门外异响", LocationID: "loc:home"},
	}
	a.roleplay.saveArchive()

	// Advancing time with an unresolved blocking event opens the confirm dialog.
	a.roleplay.advanceTime(s, 1)
	tt.Frame()
	if !a.confirm.open.Peek() {
		t.Fatal("expected confirm dialog for blocking event")
	}
	if got := a.roleplay.activeSessionPtr().World.Clock.Slot; got != roleplay.SlotMorning {
		t.Fatalf("clock advanced before confirm: got %q", got)
	}
	if err := tt.Click("确定"); err != nil {
		t.Fatalf("click confirm: %v", err)
	}
	tt.Frame()
	ws := a.roleplay.activeSessionPtr().World
	if ws.Clock.Slot != roleplay.SlotAfternoon {
		t.Fatalf("clock slot after confirm = %q, want AFTERNOON", ws.Clock.Slot)
	}
	if st := ws.CharacterStates["c1"]; st.LocationID != "loc:cafe" || st.DailyActivity != "喝咖啡" {
		t.Fatalf("expected schedule dispatch for c1, got %+v", st)
	}

	// Resolving the blocking event allows moveTo without confirmation.
	a.roleplay.resolveBlockingEvent("ev:door")
	a.roleplay.moveTo(s, "loc:cafe")
	if a.confirm.open.Peek() {
		t.Fatal("expected no confirm dialog after resolving blocking event")
	}
	if got := a.roleplay.activeSessionPtr().World.PlayerLocationID; got != "loc:cafe" {
		t.Fatalf("player location = %q, want loc:cafe", got)
	}
}
