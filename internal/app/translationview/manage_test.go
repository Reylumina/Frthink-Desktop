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
	var pausedID, resumedID string
	props.OnSubmitRemoteTask = func() { submitted = true }
	props.OnRefreshRemoteTasks = func() { refreshed = true }
	props.OnPauseRemoteTask = func(id string) { pausedID = id }
	props.OnResumeRemoteTask = func(id string) { resumedID = id }

	tt := ui.NewTester(func() { Render(props) }, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"提交托管翻译", "刷新任务", "1/3", "2/3", "暂停", "继续"} {
		if !tt.HasText(want) {
			t.Fatalf("manage tasks missing %q: %q", want, tt.Texts())
		}
	}
	for _, btn := range []string{"提交托管翻译", "刷新任务", "暂停", "继续"} {
		if err := tt.Click(btn); err != nil {
			t.Fatalf("click %s: %v", btn, err)
		}
	}
	if !submitted || !refreshed || pausedID != "aaaa1111bbbb2222" || resumedID != "cccc3333dddd4444" {
		t.Fatalf("submitted=%v refreshed=%v paused=%q resumed=%q", submitted, refreshed, pausedID, resumedID)
	}
	assertReactiveClean(t, tt)
}
