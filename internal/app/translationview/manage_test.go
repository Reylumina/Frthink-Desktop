package translationview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestManageTabUnconfigured(t *testing.T) {
	props := baseProps()
	activeTab := ui.NewSignal(TabSegment)
	props.ActiveTab = activeTab
	props.Plan = []models.PlannedTranslation{{Index: 0, Text: "Hello", Hash: "h1"}}
	props.Done = 1
	props.Total = 1
	props.SourceCharCount = 5
	var exported, imported, openedSettings bool
	props.OnExportText = func() { exported = true }
	props.OnImportTranslation = func() { imported = true }
	props.OnOpenPCCoreSettings = func() { openedSettings = true }

	tt := ui.NewTester(func() { Render(props) }, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	if err := tt.Click("译文管理"); err != nil {
		t.Fatalf("click manage tab: %v", err)
	}
	tt.Frame()

	for _, want := range []string{
		"译文概览",
		"已译段数",
		"总段数",
		"原文字数",
		"已缓存气泡译文：0 条",
		"使用 AI 译文",
		"使用手动导入译文",
		"导出纯文本译文",
		"手动导入译文",
		"托管翻译任务",
		"前往 PC Core 设置",
	} {
		if !tt.HasText(want) {
			t.Fatalf("manage view missing %q: %q", want, tt.Texts())
		}
	}

	for _, btn := range []string{"导出纯文本译文", "手动导入译文", "前往 PC Core 设置"} {
		if err := tt.Click(btn); err != nil {
			t.Fatalf("click %s: %v", btn, err)
		}
	}
	if !exported || !imported || !openedSettings {
		t.Fatalf("callbacks exported=%v imported=%v openedSettings=%v", exported, imported, openedSettings)
	}
	assertReactiveClean(t, tt)
}

func TestManageTabRemoteTasks(t *testing.T) {
	props := baseProps()
	props.ActiveTab = ui.NewSignal(TabManage)
	props.Plan = []models.PlannedTranslation{{Index: 0, Text: "Hello", Hash: "h1"}}
	props.RemoteConfigured = true
	props.RemoteTasks = []ManageTaskItem{
		{ID: "aaaa1111bbbb2222", Status: "running", Completed: 1, Total: 3},
		{ID: "cccc3333dddd4444", Status: "paused", Completed: 2, Total: 3},
	}
	var submitted, refreshed bool
	var pausedID, resumedID, deletedID string
	props.OnSubmitRemoteTask = func() { submitted = true }
	props.OnRefreshRemoteTasks = func() { refreshed = true }
	props.OnPauseRemoteTask = func(id string) { pausedID = id }
	props.OnResumeRemoteTask = func(id string) { resumedID = id }
	props.OnDeleteRemoteTask = func(id string) { deletedID = id }

	tt := ui.NewTester(func() { Render(props) }, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"提交托管翻译", "刷新任务", "1/3", "2/3", "暂停", "继续", "删除"} {
		if !tt.HasText(want) {
			t.Fatalf("manage tasks missing %q: %q", want, tt.Texts())
		}
	}
	for _, btn := range []string{"提交托管翻译", "刷新任务", "暂停", "继续", "删除"} {
		if err := tt.Click(btn); err != nil {
			t.Fatalf("click %s: %v", btn, err)
		}
	}
	if !submitted || !refreshed || pausedID != "aaaa1111bbbb2222" || resumedID != "cccc3333dddd4444" || deletedID != "aaaa1111bbbb2222" {
		t.Fatalf("submitted=%v refreshed=%v paused=%q resumed=%q deleted=%q", submitted, refreshed, pausedID, resumedID, deletedID)
	}
	assertReactiveClean(t, tt)
}

func TestManageTabManualSwitchAndBubbleCount(t *testing.T) {
	props := baseProps()
	props.ActiveTab = ui.NewSignal(TabManage)
	props.AICount = 2
	props.ManualCount = 1
	props.BubbleCount = 3
	props.ManualMode = false
	var switchedTo *bool
	props.OnSetManualMode = func(manual bool) {
		switchedTo = new(manual)
	}

	tt := ui.NewTester(func() { Render(props) }, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("已缓存气泡译文：3 条") {
		t.Fatalf("missing bubble count: %q", tt.Texts())
	}
	if err := tt.Click("使用手动导入译文"); err != nil {
		t.Fatalf("click manual switch: %v", err)
	}
	if switchedTo == nil || !*switchedTo {
		t.Fatalf("expected OnSetManualMode(true), got %v", switchedTo)
	}
	assertReactiveClean(t, tt)
}

func TestManageTabListsAndDeletesBubbleTranslations(t *testing.T) {
	props := baseProps()
	props.ActiveTab = ui.NewSignal(TabManage)
	props.BubbleCount = 2
	props.BubbleTranslations = []BubbleTranslationItem{
		{ID: "bubble-1", Label: "第一句气泡", Text: "第一条译文"},
		{ID: "bubble-2", Label: "第二句气泡", Text: "第二条译文"},
	}
	var deleted []string
	props.OnDeleteBubbleTranslation = func(id string) { deleted = append(deleted, id) }

	tt := ui.NewTester(func() { Render(props) }, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"气泡译文", "2 条", "第一句气泡", "第一条译文", "第二句气泡", "第二条译文"} {
		if !tt.HasText(want) {
			t.Fatalf("bubble translation card missing %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("click delete: %v", err)
	}
	if len(deleted) != 1 || deleted[0] != "bubble-1" {
		t.Fatalf("deleted = %v, want [bubble-1]", deleted)
	}
	assertReactiveClean(t, tt)
}
