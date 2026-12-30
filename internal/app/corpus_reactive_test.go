package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestCorpusMutationsUpdateWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.settings.CorpusLibraries = []models.CorpusLibrary{}
	a.chatShortcuts.Set(nil)
	a.skillProfiles.Set(nil)
	a.agents.Set(models.DefaultAgentProfiles())
	a.router.Replace("/materials/corpus")

	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 1800)
	t.Cleanup(tt.Close)
	settlePage(tt)

	if builds != 1 {
		t.Fatalf("initial corpus view built %d times, want 1", builds)
	}
	if !tt.HasText("语料收集库") || !tt.HasText("新建语料库") {
		t.Fatalf("initial corpus page is missing controls: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)

	pageRev := func() uint64 {
		a.stopSave()
		return a.rev.Peek()
	}
	rev := pageRev()
	assertLocal := func(name string) {
		t.Helper()
		if got := pageRev(); got != rev {
			t.Fatalf("%s bumped page rev %d -> %d", name, rev, got)
		}
		if builds != 1 {
			t.Fatalf("%s rebuilt the view %d times, want 1", name, builds)
		}
		assertReactiveClean(t, tt)
	}
	findField := func(value string) (ui.AccessInfo, bool) {
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleTextField && info.Value == value && info.Bounds.W > 0 && info.Bounds.H > 0 {
				return info, true
			}
		}
		return ui.AccessInfo{}, false
	}

	corpusRev := a.corpus.revSignal().Peek()
	a.corpus.newName = "雨夜语料"
	if err := tt.Click("新建语料库"); err != nil {
		t.Fatalf("create corpus library: %v", err)
	}
	tt.Frame()
	if len(a.settings.CorpusLibraries) != 1 {
		t.Fatalf("corpus libraries after create = %d, want 1", len(a.settings.CorpusLibraries))
	}
	library := &a.settings.CorpusLibraries[0]
	if library.Name != "雨夜语料" || !library.Enabled {
		t.Fatalf("created corpus library = %+v", *library)
	}
	if got := a.corpus.revSignal().Peek(); got <= corpusRev {
		t.Fatalf("creating a corpus library did not wake the corpus signal: %d -> %d", corpusRev, got)
	}
	if !tt.HasText("雨夜语料") || !tt.HasText("AI 语料提取") {
		t.Fatalf("created corpus library did not render: %q", tt.Texts())
	}
	assertLocal("creating a corpus library")

	if err := tt.Click("启用"); err != nil {
		t.Fatalf("toggle corpus library enabled: %v", err)
	}
	tt.Frame()
	library = &a.settings.CorpusLibraries[0]
	if library.Enabled {
		t.Fatal("corpus library stayed enabled after toggling")
	}
	enabled, ok := tt.AccessByRole(ui.RoleCheckBox, "启用")
	if !ok || enabled.Checked {
		t.Fatalf("corpus library enabled checkbox did not update: %+v, %v", enabled, ok)
	}
	assertLocal("toggling a corpus library")

	a.corpus.newTitle = "雨线"
	a.corpus.newCategory = "环境"
	a.corpus.newText = "雨线把路灯拉成细碎的针。"
	if err := tt.Click("添加"); err != nil {
		t.Fatalf("add corpus entry: %v", err)
	}
	tt.Frame()
	library = &a.settings.CorpusLibraries[0]
	if len(library.Entries) != 1 {
		t.Fatalf("corpus entries after add = %d, want 1", len(library.Entries))
	}
	entry := library.Entries[0]
	if entry.Title != "雨线" || entry.Category != "环境" || entry.Text != "雨线把路灯拉成细碎的针。" {
		t.Fatalf("added corpus entry = %+v", entry)
	}
	if selected := a.corpus.selectedSignal().Peek(); selected != entry.ID {
		t.Fatalf("corpus selection after add = %q, want %q", selected, entry.ID)
	}
	if _, ok := findField("雨线"); !ok {
		t.Fatalf("added corpus entry title did not render: %q", tt.Texts())
	}
	if _, ok := findField("雨线把路灯拉成细碎的针。"); !ok {
		t.Fatalf("added corpus entry text did not render: %q", tt.Texts())
	}
	assertLocal("adding a corpus entry")

	if err := tt.Click("删除"); err != nil {
		t.Fatalf("delete corpus entry: %v", err)
	}
	tt.Frame()
	library = &a.settings.CorpusLibraries[0]
	if len(library.Entries) != 0 {
		t.Fatalf("corpus entries after delete = %d, want 0", len(library.Entries))
	}
	if selected := a.corpus.selectedSignal().Peek(); selected != "" {
		t.Fatalf("corpus selection after delete = %q, want empty", selected)
	}
	if len(library.DeletedTextKeys) != 1 || library.DeletedTextKeys[0] != models.CorpusTextKey("雨线把路灯拉成细碎的针。") {
		t.Fatalf("deleted corpus text keys = %q", library.DeletedTextKeys)
	}
	if _, ok := findField("雨线把路灯拉成细碎的针。"); ok {
		t.Fatalf("deleted corpus entry stayed rendered: %q", tt.Texts())
	}
	assertLocal("deleting a corpus entry")

	extractCtx, cancel := context.WithCancel(t.Context())
	defer cancel()
	run := a.corpus.task.Begin(cancel)
	a.corpus.invalidate()
	tt.Frame()
	if !a.corpus.task.Active() || !a.corpus.task.Current(run) {
		t.Fatal("simulated corpus extraction did not start")
	}
	if !tt.HasText("提取中…") || !tt.HasText("停止提取") {
		t.Fatalf("running corpus extraction did not render: %q", tt.Texts())
	}
	if extract, ok := tt.AccessByRole(ui.RoleButton, "提取中…"); !ok || !extract.Disabled {
		t.Fatalf("running corpus extract button did not disable: %+v, %v", extract, ok)
	}
	assertLocal("starting corpus extraction")

	if err := tt.Click("停止提取"); err != nil {
		t.Fatalf("stop corpus extraction: %v", err)
	}
	tt.Frame()
	if a.corpus.task.Active() || a.corpus.task.Current(run) {
		t.Fatal("corpus extraction stayed active after stopping")
	}
	select {
	case <-extractCtx.Done():
	default:
		t.Fatal("stopping corpus extraction did not cancel the run context")
	}
	if tt.HasText("提取中…") || tt.HasText("停止提取") || !tt.HasText("AI 提取片段") {
		t.Fatalf("stopped corpus extraction did not restore controls: %q", tt.Texts())
	}
	assertLocal("stopping corpus extraction")

	a.router.Push(settingsRoute(settingsTabWriting))
	settlePage(tt)
	if !tt.HasText("聊天快捷指令") {
		t.Fatalf("chat shortcuts card is missing: %q", tt.Texts())
	}
	assertLocal("opening writing overview")

	a.settingsCtrl.newShortcutName = "冲突升级"
	a.settingsCtrl.newShortcutText = "让冲突立刻升级"
	if err := tt.Click("添加"); err != nil {
		t.Fatalf("add chat shortcut: %v", err)
	}
	tt.Frame()
	if len(a.chatShortcuts.Peek()) != 1 {
		t.Fatalf("chat shortcuts after add = %d, want 1", len(a.chatShortcuts.Peek()))
	}
	shortcut := a.chatShortcuts.Peek()[0]
	if shortcut.Name != "冲突升级" || shortcut.Text != "让冲突立刻升级" || !shortcut.Enabled {
		t.Fatalf("added chat shortcut = %+v", shortcut)
	}
	if !tt.HasText("冲突升级") || !tt.HasText("让冲突立刻升级") {
		t.Fatalf("added chat shortcut did not render: %q", tt.Texts())
	}
	shortcutBox, ok := tt.AccessByRole(ui.RoleCheckBox, "冲突升级")
	if !ok || !shortcutBox.Checked {
		t.Fatalf("added chat shortcut checkbox = %+v, %v", shortcutBox, ok)
	}
	assertLocal("adding a chat shortcut")

	if err := tt.Click("删除"); err != nil {
		t.Fatalf("delete chat shortcut: %v", err)
	}
	tt.Frame()
	if len(a.chatShortcuts.Peek()) != 0 {
		t.Fatalf("chat shortcuts after delete = %d, want 0", len(a.chatShortcuts.Peek()))
	}
	if tt.HasText("冲突升级") || tt.HasText("让冲突立刻升级") {
		t.Fatalf("deleted chat shortcut stayed rendered: %q", tt.Texts())
	}
	assertLocal("deleting a chat shortcut")

	if builds != 1 {
		t.Fatalf("corpus mutations rebuilt the view %d times, want 1", builds)
	}
}
