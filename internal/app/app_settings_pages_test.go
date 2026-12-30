package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestSettingsOpensSkillsAsASecondaryPage(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/settings")
	tt.Frame()
	if err := tt.Click("提示词与资料"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.router.Path() != "/settings" || a.settingsCtrl.currentSettingsTab() != settingsTabWriting {
		t.Fatalf("writing section = %q tab %d", a.router.Path(), a.settingsCtrl.currentSettingsTab())
	}
	if !tt.HasText("提示词集成") || tt.HasText("全局预设与技能") {
		t.Fatalf("writing overview texts = %q", tt.Texts())
	}
	if err := tt.Click("提示词集成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.router.Path() != "/materials/prompts" || !tt.HasText("语料收集库") {
		t.Fatalf("prompt integration path = %q texts = %q", a.router.Path(), tt.Texts())
	}
	if err := tt.Click("可开关技能"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.router.Path() != "/materials/skills" {
		t.Fatalf("skills page path = %q", a.router.Path())
	}
	if !tt.HasText("全局预设") {
		t.Fatalf("skills page texts = %q", tt.Texts())
	}
	a.router.Replace("/settings")
	tt.Frame()
	if a.router.Path() != "/settings" {
		t.Fatalf("model section path = %q", a.router.Path())
	}
}

func TestUniverseAndSkillsPages(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	a.settings.UniverseEntries = []models.UniverseEntry{{
		ID: "universe-test", Title: "某城约定", Kind: models.UniversePreset,
		Body: "第三人称限知。", Enabled: true, UpdatedAt: models.Now(),
	}}
	a.universe.setSelected("universe-test")
	a.universe.invalidate()
	a.router.Replace("/universe")
	tt.Frame()
	if !tt.HasText("宇宙") || !tt.HasText("新建资料") || !tt.HasText("全局预设") {
		t.Fatalf("universe texts = %q", tt.Texts())
	}
	before := len(a.settings.UniverseEntries)
	if err := tt.Click("新建资料"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("新建宇宙资料"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.settings.UniverseEntries) != before+1 || a.universe.selectedSignal().Peek() == "" {
		t.Fatalf("entries=%d selected=%q", len(a.settings.UniverseEntries), a.universe.selectedSignal().Peek())
	}
	entry := a.universe.entry(a.universe.selectedSignal().Peek())
	if entry == nil {
		t.Fatal("new universe entry missing")
	}
	entry.Title = "雨夜约定"
	a.universe.saveEntry(entry)
	a.universe.toggleEntry(*entry, true)
	if !slices.Contains(a.session.Payload.EnabledUniverseEntryIDs, a.universe.selectedSignal().Peek()) {
		t.Fatal("universe entry was not enabled for the open project")
	}

	a.skills.setSelected("")
	a.router.Replace("/materials/skills")
	tt.Frame()
	if !tt.HasText("全局预设与技能") || !tt.HasText("全局预设") || !tt.HasText("去 AI 味规则") {
		t.Fatalf("skills texts = %q", tt.Texts())
	}
	skillsBefore := len(a.settings.Skills)
	if err := tt.Click("新建技能"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.settings.Skills) != skillsBefore+1 {
		t.Fatalf("skills=%d want %d", len(a.settings.Skills), skillsBefore+1)
	}
}

func TestUniverseCreateMenuFitsANarrowCard(t *testing.T) {
	a := newTestApp(t)
	a.settings.UniverseEntries = []models.UniverseEntry{{
		ID: "universe-narrow", Title: "禁止", Kind: models.UniversePreset,
		Body: "禁止出现转折性段落。", Enabled: true, UpdatedAt: models.Now(),
	}}
	a.universe.setSelected("universe-narrow")
	tt := ui.NewTester(a.View, 700, 900)
	a.router.Replace("/universe")
	tt.Frame()

	rect, ok := tt.Find("新建资料")
	if !ok {
		t.Fatalf("create trigger missing: %q", tt.Texts())
	}
	if rect.X+rect.W > 700 {
		t.Fatalf("create trigger overflows the window: %+v", rect)
	}
	if err := tt.Click("新建资料"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("新建宇宙资料") || !tt.HasText("新建共享资料") || !tt.HasText("导入共享资料") {
		t.Fatalf("create menu = %q", tt.Texts())
	}
}

func TestGlobalLibraryPagesWithoutBook(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/universe")
	tt.Frame()
	if !tt.HasText("还没有宇宙资料") || !tt.HasText("新建宇宙资料") {
		t.Fatalf("universe empty texts = %q", tt.Texts())
	}
	a.router.Replace("/materials/skills")
	tt.Frame()
	if !tt.HasText("全局预设与技能") || !tt.HasText("全局预设") {
		t.Fatalf("skills texts = %q", tt.Texts())
	}
}

func TestSettingsPageBuilds(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	a.ShowSettings()
	tt.Frame()
	if !tt.HasText("设置") || !tt.HasText("AI服务商") {
		t.Fatalf("settings texts = %q", tt.Texts())
	}
	if !tt.HasText("DeepSeek") {
		t.Fatalf("provider list missing; texts = %q", tt.Texts())
	}
	if tt.HasText("思考档位") {
		t.Fatalf("thinking level still sits in settings; texts = %q", tt.Texts())
	}
}

// The settings list has six categories in order: connection, prompts, archive,
// storage, appearance and about. Each category has its own page, so the archive and
// version controls do not sit in the footer of every page.
func TestSettingsCategoryOrder(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	a.ShowSettings()
	tt.Frame()
	for _, label := range []string{"连接与模型", "提示词与资料", "存档与备份", "存储与用量", "外观与交互", "关于"} {
		if !tt.HasText(label) {
			t.Fatalf("settings rail is missing %q: %q", label, tt.Texts())
		}
	}
	pages := []struct {
		path string
		want string
	}{
		{settingsRoute(settingsTabArchive), "批量导出书项目"},
		{settingsRoute(settingsTabStorage), "累计消耗"},
		{settingsRoute(settingsTabAbout), "Power by Fr33"},
	}
	for _, page := range pages {
		a.router.Replace(page.path)
		settlePage(tt)
		if !tt.HasText(page.want) {
			t.Fatalf("%s texts = %q", page.path, tt.Texts())
		}
	}
}

func TestSettingsOwnsCorpusAndDiagnostics(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.router.Push("/world/" + a.session.Project.ID)
	settlePage(tt)
	if tt.HasText("语料收集库") {
		t.Fatalf("world still owns the corpus tab: %q", tt.Texts())
	}
	a.router.Replace(settingsRoute(settingsTabWriting))
	settlePage(tt)
	if !tt.HasText("语料收集库") || !tt.HasText("写作行为") {
		t.Fatalf("settings writing tab texts = %q", tt.Texts())
	}
	if tt.HasText("内部工具") || tt.HasText("看一遍文风") {
		t.Fatalf("settings still owns book diagnostics: %q", tt.Texts())
	}
}

func TestCorpusSectionBuilds(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.router.Push("/materials/corpus")
	settlePage(tt)
	if !tt.HasText("语料收集库") || !tt.HasText("新建语料库") {
		t.Fatalf("corpus texts = %q", tt.Texts())
	}
	a.corpus.newName = "测试语料"
	if err := tt.Click("新建语料库"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.settings.CorpusLibraries) != 1 || a.settings.CorpusLibraries[0].Name != "测试语料" {
		t.Fatalf("libraries = %+v", a.settings.CorpusLibraries)
	}
}
