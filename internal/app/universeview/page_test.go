package universeview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/textutil"
)

func assertReactiveClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if reads := tt.Untracked(); len(reads) > 0 {
		t.Fatalf("untracked signal reads: %v", reads)
	}
	if effects := tt.StaticEffects(); len(effects) > 0 {
		t.Fatalf("static effects: %v", effects)
	}
}

func TestMasterDetailSelectionAndActions(t *testing.T) {
	entries := []models.UniverseEntry{
		{ID: "a", Title: "甲", Body: "甲内容", Kind: models.UniversePreset, Enabled: true, UpdatedAt: models.Now()},
		{ID: "b", Title: "乙", Body: "乙内容", Kind: models.UniverseWorldbook, Enabled: true, UpdatedAt: models.Now()},
	}
	selected := ui.NewSignal("a")
	entryByID := func(id string) *models.UniverseEntry {
		for i := range entries {
			if entries[i].ID == id {
				return &entries[i]
			}
		}
		return nil
	}
	enabled := map[string]bool{"a": true, "b": false}
	var saved *models.UniverseEntry
	var toggled models.UniverseEntry
	toggleOn := false
	confirmPrompt := ""
	var confirmAccept func()
	deleted := ""
	tt := ui.NewTester(func() {
		Render(Props{
			UIFont:       design.FontFamily,
			ContentWidth: 1120,
			Selected:     selected,
			Entries:      func() []models.UniverseEntry { return entries },
			Entry:        entryByID,
			Enabled:      func(entry models.UniverseEntry) bool { return enabled[entry.ID] },
			OnSelect:     selected.Set,
			OnChanged:    func() {},
			OnSave:       func(entry *models.UniverseEntry) { saved = entry },
			OnToggle: func(entry models.UniverseEntry, on bool) {
				toggled, toggleOn = entry, on
			},
			OnDelete: func(id string) { deleted = id },
			OnConfirmDelete: func(prompt string, accept func()) {
				confirmPrompt, confirmAccept = prompt, accept
			},
		})
	}, 1280, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"宇宙", "宇宙资料", "2 条", "全局预设", "共享世界书", "甲", "乙", "已停用", "类型", "标题", "内容", "保存", "删除"} {
		if !tt.HasText(want) {
			t.Fatalf("universe page is missing %q: %q", want, tt.Texts())
		}
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "标题")
	if !ok || field.Value != "甲" {
		t.Fatalf("initial title field = %+v, %v; texts = %q", field, ok, tt.Texts())
	}

	if err := tt.Click("乙"); err != nil {
		t.Fatalf("select entry: %v", err)
	}
	tt.Frame()
	if selected.Peek() != "b" {
		t.Fatalf("selected = %q, want b", selected.Peek())
	}
	field, ok = tt.AccessByRole(ui.RoleTextField, "标题")
	if !ok || field.Value != "乙" {
		t.Fatalf("title field after selection = %+v, %v", field, ok)
	}

	if err := tt.Click("保存"); err != nil {
		t.Fatalf("save entry: %v", err)
	}
	if saved == nil || saved.ID != "b" {
		t.Fatalf("saved entry = %+v", saved)
	}

	if err := tt.Click("全局启用「乙」"); err != nil {
		t.Fatalf("toggle entry: %v", err)
	}
	if toggled.ID != "b" || !toggleOn {
		t.Fatalf("toggle = %+v on=%v, want b on=true", toggled, toggleOn)
	}

	if err := tt.Click("删除"); err != nil {
		t.Fatalf("delete entry: %v", err)
	}
	if confirmPrompt != "删除「乙」？" || confirmAccept == nil {
		t.Fatalf("confirm prompt = %q, accept=%v", confirmPrompt, confirmAccept != nil)
	}
	confirmAccept()
	if deleted != "b" {
		t.Fatalf("deleted id = %q, want b", deleted)
	}
	assertReactiveClean(t, tt)
}

func TestCreateMenuAndSharedSources(t *testing.T) {
	entries := []models.UniverseEntry{
		{ID: "a", Title: "甲", Body: "内容", Kind: models.UniversePreset, Enabled: true, UpdatedAt: models.Now()},
	}
	selected := ui.NewSignal("a")
	createOpen := ui.NewSignal(false)
	sharedRev := ui.NewSignal[uint64](0)
	shared := []SharedSource{
		{ID: "s1", Name: "旧资料", Detail: "旧内容", Linked: true, ShowSwitch: true},
	}
	counts := map[string]int{}
	var toggledID string
	toggleOn := false
	openedID := ""
	builds := 0
	tt := ui.NewTester(func() {
		builds++
		Render(Props{
			UIFont:           design.FontFamily,
			ContentWidth:     1120,
			Selected:         selected,
			CreateOpen:       createOpen,
			Entries:          func() []models.UniverseEntry { return entries },
			Entry:            func(id string) *models.UniverseEntry { return &entries[0] },
			Enabled:          func(models.UniverseEntry) bool { return true },
			SharedSourcesRev: sharedRev,
			SharedSources:    func() []SharedSource { return shared },
			OnNewEntry:       func() { counts["new"]++ },
			OnNewShared:      func() { counts["shared"]++ },
			OnImportShared:   func() { counts["import"]++ },
			OnToggleShared: func(id string, on bool) {
				toggledID, toggleOn = id, on
			},
			OnOpenShared: func(id string) { openedID = id },
		})
	}, 1280, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("新建资料"); err != nil {
		t.Fatalf("open create menu: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"新建宇宙资料", "新建共享资料", "导入共享资料"} {
		if !tt.HasText(want) {
			t.Fatalf("create menu is missing %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("新建宇宙资料"); err != nil {
		t.Fatalf("new universe entry: %v", err)
	}
	tt.Frame()
	if counts["new"] != 1 || createOpen.Peek() {
		t.Fatalf("new entry count=%d createOpen=%v", counts["new"], createOpen.Peek())
	}

	if err := tt.Click("新建资料"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("新建共享资料"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if counts["shared"] != 1 || createOpen.Peek() {
		t.Fatalf("new shared count=%d createOpen=%v", counts["shared"], createOpen.Peek())
	}

	if err := tt.Click("新建资料"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("导入共享资料"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if counts["import"] != 1 {
		t.Fatalf("import shared count = %d, want 1", counts["import"])
	}

	for _, want := range []string{"共享资料", "旧资料", "旧内容"} {
		if !tt.HasText(want) {
			t.Fatalf("shared source list is missing %q: %q", want, tt.Texts())
		}
	}
	sw, ok := tt.AccessByRole(ui.RoleSwitch, "本书引用「旧资料」")
	if !ok || !sw.Checked {
		t.Fatalf("shared source switch = %+v, %v", sw, ok)
	}
	if err := tt.Click("本书引用「旧资料」"); err != nil {
		t.Fatalf("toggle shared source: %v", err)
	}
	if toggledID != "s1" || toggleOn {
		t.Fatalf("toggle shared = %q on=%v, want s1 on=false", toggledID, toggleOn)
	}
	if err := tt.Click("旧资料"); err != nil {
		t.Fatalf("open shared source: %v", err)
	}
	if openedID != "s1" {
		t.Fatalf("opened shared source = %q, want s1", openedID)
	}

	shared = nil
	sharedRev.Set(1)
	tt.Frame()
	if tt.HasText("旧资料") {
		t.Fatalf("shared source list did not react to its revision: %q", tt.Texts())
	}
	if builds != 1 {
		t.Fatalf("local shared updates rebuilt the page %d times", builds)
	}
	assertReactiveClean(t, tt)
}

func TestEmptyStateAndUnselectedEditor(t *testing.T) {
	created := 0
	tt := ui.NewTester(func() {
		Render(Props{
			UIFont:       design.FontFamily,
			ContentWidth: 1120,
			OnNewEntry:   func() { created++ },
		})
	}, 1280, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"还没有宇宙资料", "全局预设、共享世界书和 Skill 都放在这里，跨书共用。", "新建宇宙资料"} {
		if !tt.HasText(want) {
			t.Fatalf("empty universe state is missing %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("新建宇宙资料"); err != nil {
		t.Fatalf("empty state create action: %v", err)
	}
	if created != 1 {
		t.Fatalf("create calls = %d, want 1", created)
	}
	assertReactiveClean(t, tt)

	entry := models.UniverseEntry{ID: "a", Title: "甲", Kind: models.UniversePreset, UpdatedAt: models.Now()}
	selected := ui.NewSignal("")
	tt2 := ui.NewTester(func() {
		Render(Props{
			UIFont:       design.FontFamily,
			ContentWidth: 1120,
			Selected:     selected,
			Entries:      func() []models.UniverseEntry { return []models.UniverseEntry{entry} },
			Entry: func(id string) *models.UniverseEntry {
				if id == entry.ID {
					return &entry
				}
				return nil
			},
		})
	}, 1280, 900)
	t.Cleanup(tt2.Close)
	tt2.Frame()
	for _, want := range []string{"还没有选中资料", "在左侧新建一条，或选中已有的一条。"} {
		if !tt2.HasText(want) {
			t.Fatalf("unselected editor is missing %q: %q", want, tt2.Texts())
		}
	}
	assertReactiveClean(t, tt2)
}

func TestPreviewTruncatesSingleAndMultiLine(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		limit int
		want  string
	}{
		{"empty", "", 4, ""},
		{"single fits", "雨夜", 4, "雨夜"},
		{"single clips", "雨夜石阶", 2, "雨夜…"},
		{"single zero", "雨夜", 0, "…"},
		{"lines joined", " 第一行 \n\n 第二行 ", 12, "第一行；第二行"},
		{"lines clip exact", "第一行\n第二行", 3, "第一行…"},
		{"lines clip separator", "第一行\n第二行", 4, "第一行；…"},
		{"lines clip part", "第一行\n第二行", 6, "第一行；第二…"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := textutil.Preview(tc.text, tc.limit); got != tc.want {
				t.Fatalf("preview(%q, %d) = %q, want %q", tc.text, tc.limit, got, tc.want)
			}
		})
	}
}

func TestShortcutBarLinksToSkillsAndCorpus(t *testing.T) {
	var openedSkills, openedCorpus bool
	tt := ui.NewTester(func() {
		Render(Props{
			UIFont:       design.FontFamily,
			ContentWidth: 1120,
			OnOpenSkills: func() { openedSkills = true },
			OnOpenCorpus: func() { openedCorpus = true },
		})
	}, 1280, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("全局预设与 Skill / 文风库"); err != nil {
		t.Fatalf("click skills shortcut: %v", err)
	}
	if err := tt.Click("语料收集库"); err != nil {
		t.Fatalf("click corpus shortcut: %v", err)
	}
	if !openedSkills || !openedCorpus {
		t.Fatalf("shortcuts skills=%v corpus=%v", openedSkills, openedCorpus)
	}
}
