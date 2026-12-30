package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestUniverseMutationsUpdateMountedPageWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.router.Replace("/universe")

	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 900)
	t.Cleanup(tt.Close)
	settlePage(tt)

	if builds != 1 {
		t.Fatalf("initial universe view built %d times, want 1", builds)
	}
	if !tt.HasText("还没有宇宙资料") {
		t.Fatalf("empty universe page texts = %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
	revBefore := a.rev.Peek()

	assertLocal := func(name string) {
		t.Helper()
		tt.Frame()
		if got := a.rev.Peek(); got != revBefore {
			t.Fatalf("%s bumped page rev %d -> %d", name, revBefore, got)
		}
		if builds != 1 {
			t.Fatalf("%s rebuilt the universe view %d times", name, builds)
		}
		assertReactiveClean(t, tt)
	}

	if err := tt.Click("新建宇宙资料"); err != nil {
		t.Fatalf("create first universe entry: %v", err)
	}
	assertLocal("creating the first universe entry")
	if len(a.settings.UniverseEntries) != 1 {
		t.Fatalf("universe entries = %d, want 1", len(a.settings.UniverseEntries))
	}
	id := a.settings.UniverseEntries[0].ID
	if selected := a.universe.selectedSignal().Peek(); selected != id {
		t.Fatalf("universeSelected = %q, want %q", selected, id)
	}
	if !tt.HasText("新建资料") || !tt.HasText("未命名资料") {
		t.Fatalf("mounted universe layout did not appear: %q", tt.Texts())
	}

	field, ok := tt.AccessByRole(ui.RoleTextField, "标题")
	if !ok || field.Value != "" {
		t.Fatalf("new universe title field = %+v, %v; texts = %q", field, ok, tt.Texts())
	}
	tt.ClickAt(field.Bounds.Center())
	tt.Frame()
	tt.Type("雨夜约定")
	entry := a.universe.entry(id)
	if entry == nil || entry.Title != "雨夜约定" {
		t.Fatalf("universe entry title = %+v", entry)
	}
	entry.Body = "第三人称限知。"
	a.universe.saveEntry(entry)
	assertLocal("saving the universe entry")
	field, ok = tt.AccessByRole(ui.RoleTextField, "标题")
	if !ok || field.Value != "雨夜约定" {
		t.Fatalf("saved universe title field = %+v, %v; texts = %q", field, ok, tt.Texts())
	}
	if !tt.HasText("雨夜约定") {
		t.Fatalf("saved universe entry did not refresh: %q", tt.Texts())
	}

	if err := tt.Click("全局启用「雨夜约定」"); err != nil {
		t.Fatalf("enable universe entry: %v", err)
	}
	assertLocal("enabling the universe entry")
	if on, _ := a.universe.enabled(*a.universe.entry(id)); !on {
		t.Fatal("universe entry did not turn on")
	}
	if sw, ok := tt.AccessByRole(ui.RoleSwitch, "全局启用「雨夜约定」"); !ok || !sw.Checked {
		t.Fatalf("universe switch did not update: %+v, %v", sw, ok)
	}
	if !tt.HasText("第三人称限知。") {
		t.Fatalf("enabled universe entry detail missing: %q", tt.Texts())
	}
	if err := tt.Click("全局启用「雨夜约定」"); err != nil {
		t.Fatalf("disable universe entry: %v", err)
	}
	assertLocal("disabling the universe entry")
	if on, _ := a.universe.enabled(*a.universe.entry(id)); on {
		t.Fatal("universe entry did not turn off")
	}
	if !tt.HasText("已停用") {
		t.Fatalf("disabled universe entry detail missing: %q", tt.Texts())
	}

	a.universe.deleteEntry(id)
	assertLocal("deleting the universe entry")
	if len(a.settings.UniverseEntries) != 0 {
		t.Fatalf("universe entries after delete = %d, want 0", len(a.settings.UniverseEntries))
	}
	if !tt.HasText("还没有宇宙资料") || tt.HasText("雨夜约定") {
		t.Fatalf("deleting the last entry did not restore the empty state: %q", tt.Texts())
	}
}

func TestSharedSourceMutationsUpdateMountedPageWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("共享资料响应")
	a.settings.UniverseEntries = []models.UniverseEntry{{
		ID:        "universe-shared",
		Title:     "资料索引",
		Kind:      models.UniversePreset,
		Enabled:   true,
		UpdatedAt: models.Now(),
	}}
	a.universe.setSelected("universe-shared")
	a.universe.invalidate()
	s := a.session
	s.Payload.SharedSourceIDs = []string{"shared-a"}
	a.sharedSources.docs = []models.LocalSourceDocument{{
		ID:                   "shared-a",
		Name:                 "旧资料",
		Content:              "旧内容",
		SendWholeSource:      true,
		PromptStartCodePoint: -1,
		PromptEndCodePoint:   -1,
		ImportedAt:           1,
	}}

	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 900)
	t.Cleanup(tt.Close)
	a.router.Replace("/universe")
	settlePage(tt)

	if builds != 1 {
		t.Fatalf("initial universe view built %d times, want 1", builds)
	}
	if !tt.HasText("旧资料") || !tt.HasText("资料索引") {
		t.Fatalf("initial shared source list = %q", tt.Texts())
	}
	sw, ok := tt.AccessByRole(ui.RoleSwitch, "本书引用「旧资料」")
	if !ok || !sw.Checked {
		t.Fatalf("initial shared source switch = %+v, %v; texts = %q", sw, ok, tt.Texts())
	}
	assertReactiveClean(t, tt)
	revBefore := a.rev.Peek()

	assertLocal := func(name string) {
		t.Helper()
		tt.Frame()
		if got := a.rev.Peek(); got != revBefore {
			t.Fatalf("%s bumped page rev %d -> %d", name, revBefore, got)
		}
		if builds != 1 {
			t.Fatalf("%s rebuilt the universe view %d times", name, builds)
		}
		assertReactiveClean(t, tt)
	}

	if err := tt.Click("本书引用「旧资料」"); err != nil {
		t.Fatalf("unlink shared source: %v", err)
	}
	assertLocal("unlinking a shared source")
	if slices.Contains(s.Payload.SharedSourceIDs, "shared-a") {
		t.Fatal("shared source link did not turn off")
	}
	if sw, ok := tt.AccessByRole(ui.RoleSwitch, "本书引用「旧资料」"); !ok || sw.Checked {
		t.Fatalf("shared source switch did not update: %+v, %v", sw, ok)
	}
	if !tt.HasText("本书未引用") {
		t.Fatalf("unlinked shared source detail missing: %q", tt.Texts())
	}
	if err := tt.Click("本书引用「旧资料」"); err != nil {
		t.Fatalf("relink shared source: %v", err)
	}
	assertLocal("relinking a shared source")
	if !slices.Contains(s.Payload.SharedSourceIDs, "shared-a") {
		t.Fatal("shared source link did not turn back on")
	}

	if err := tt.Click("旧资料"); err != nil {
		t.Fatalf("open shared source dialog: %v", err)
	}
	assertLocal("opening the shared source dialog")
	if !a.sharedSources.open.Peek() || a.sharedSources.draft.Name != "旧资料" {
		t.Fatalf("shared source draft = %+v open=%v", a.sharedSources.draft, a.sharedSources.open.Peek())
	}
	name, ok := tt.AccessByRole(ui.RoleTextField, "名称")
	if !ok || name.Value != "旧资料" {
		t.Fatalf("shared source name field = %+v, %v; texts = %q", name, ok, tt.Texts())
	}
	tt.ClickAt(name.Bounds.Center())
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("改名资料")
	if a.sharedSources.draft.Name != "改名资料" {
		t.Fatalf("shared source draft name = %q, want 改名资料", a.sharedSources.draft.Name)
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("save shared source rename: %v", err)
	}
	assertLocal("renaming a shared source")
	if a.sharedSources.open.Peek() {
		t.Fatal("shared source dialog stayed open after save")
	}
	if !tt.HasText("改名资料") || tt.HasText("旧资料") {
		t.Fatalf("renamed shared source did not refresh: %q", tt.Texts())
	}

	if err := tt.Click("新建资料"); err != nil {
		t.Fatalf("open create menu: %v", err)
	}
	tt.Frame()
	if err := tt.Click("新建共享资料"); err != nil {
		t.Fatalf("open new shared source dialog: %v", err)
	}
	assertLocal("opening the new shared source dialog")
	if !a.sharedSources.open.Peek() || !a.sharedSources.isNew {
		t.Fatalf("new shared source draft = %+v open=%v", a.sharedSources.draft, a.sharedSources.open.Peek())
	}
	name, ok = tt.AccessByRole(ui.RoleTextField, "名称")
	if !ok || name.Value != "" {
		t.Fatalf("new shared source name field = %+v, %v; texts = %q", name, ok, tt.Texts())
	}
	tt.ClickAt(name.Bounds.Center())
	tt.Frame()
	tt.Type("新增资料")
	content, ok := tt.AccessByRole(ui.RoleTextField, "内容")
	if !ok || !content.Multiline {
		t.Fatalf("new shared source content field = %+v, %v; texts = %q", content, ok, tt.Texts())
	}
	tt.ClickAt(content.Bounds.Center())
	tt.Frame()
	tt.Type("新内容")
	if a.sharedSources.draft.Name != "新增资料" || a.sharedSources.draft.Content != "新内容" {
		t.Fatalf("new shared source draft = %+v", a.sharedSources.draft)
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatalf("save new shared source: %v", err)
	}
	assertLocal("adding a shared source")
	if a.sharedSources.open.Peek() || len(a.sharedSources.docs) != 2 {
		t.Fatalf("shared sources after add = %+v open=%v", a.sharedSources.docs, a.sharedSources.open.Peek())
	}
	if !tt.HasText("新增资料") || !tt.HasText("改名资料") {
		t.Fatalf("added shared source did not show: %q", tt.Texts())
	}

	a.sharedSources.delete("shared-a")
	assertLocal("deleting a shared source")
	if len(a.sharedSources.docs) != 1 || a.sharedSources.docs[0].Name != "新增资料" {
		t.Fatalf("shared sources after delete = %+v", a.sharedSources.docs)
	}
	if tt.HasText("改名资料") || !tt.HasText("新增资料") {
		t.Fatalf("deleted shared source remained mounted: %q", tt.Texts())
	}
	if slices.Contains(s.Payload.SharedSourceIDs, "shared-a") {
		t.Fatal("deleted shared source kept its book link")
	}
}
