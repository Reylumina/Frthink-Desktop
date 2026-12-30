package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/engine/runtime"
	"frthink/internal/engine/workspace"
)

func TestComposerShortcutStripInsertsDraft(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	app := New(workspace.New(st))
	app.chatShortcuts.Set([]models.ChatShortcut{
		{ID: "s1", Name: "润色", Text: "请润色以下内容", Enabled: true},
		{ID: "s2", Name: "停用项", Text: "不应出现", Enabled: false},
	})

	tt := ui.NewTester(app.View, 1280, 820)
	tt.Frame()
	if err := tt.Click("新建书项目"); err != nil {
		t.Fatalf("create book: %v", err)
	}
	tt.Frame()
	if app.session == nil {
		t.Fatal("expected session after creating book")
	}

	app.router.Push("/write/" + app.session.Project.ID)
	tt.Frame()

	if err := tt.Click("润色"); err != nil {
		t.Fatalf("click enabled shortcut: %v", err)
	}
	tt.Frame()
	if draft := app.session.draftText(); draft != "请润色以下内容" {
		t.Fatalf("expected Draft to contain shortcut text, got %q", draft)
	}
	if err := tt.Click("停用项"); err == nil {
		t.Fatal("disabled shortcut should not be rendered")
	}
}

func TestWorldSourceSendWholeSourceToggle(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	app := New(workspace.New(st))
	tt := ui.NewTester(app.View, 1280, 820)
	tt.Frame()
	if err := tt.Click("新建书项目"); err != nil {
		t.Fatalf("create book: %v", err)
	}
	tt.Frame()
	if app.session == nil {
		t.Fatal("expected session after creating book")
	}

	doc := models.LocalSourceDocument{
		ID:              "doc1",
		Name:            "参考资料.txt",
		Content:         "正文内容第一段。",
		SendWholeSource: true,
	}
	app.session.Payload.LocalSourceDocuments = []models.LocalSourceDocument{doc}

	app.router.Push("/world/" + app.session.Project.ID)
	tt.Frame()

	if err := tt.Click("整篇"); err != nil {
		t.Fatalf("click 整篇 checkbox: %v", err)
	}
	tt.Frame()

	got := app.session.Payload.LocalSourceDocuments[0].SendWholeSource
	if got {
		t.Fatal("expected SendWholeSource to toggle to false after clicking 整篇")
	}
}

func TestExcludeAssistantHistory(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	app := New(workspace.New(st))
	app.NewProject("测试书")
	s := app.session
	history := []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "用户指令一"),
		models.NewChatMessage(models.RoleAssistant, "历史助手回复"),
		models.NewChatMessage(models.RoleUser, "用户指令二"),
	}
	app.settings.ExcludeAssistantChatHistory = true
	msgs := s.requestMessagesWithBudget(app, history, runtime.Budget{})
	for _, m := range msgs {
		if m.Role == string(models.RoleAssistant) && m.Content == "历史助手回复" {
			t.Fatal("expected assistant history to be excluded when ExcludeAssistantChatHistory is true")
		}
	}
}

func TestWriterMaterialsRowDoesNotWrapLabels(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	app := New(workspace.New(st))
	app.NewProject("测试书")
	app.session.Payload.World.StyleTemplate = "## 一、行文逻辑与口癖；### 1. 叙事节奏与句式长度"
	app.writer.writerMaterialsOpen.Set(true)

	tt := ui.NewTester(app.View, 1280, 820)
	tt.Frame()
	info, ok := tt.AccessNamed("仿写模板")
	if !ok {
		t.Fatalf("expected 仿写模板 label in materials panel: %q", tt.Texts())
	}
	if info.Bounds.H > 26 {
		t.Fatalf("expected 仿写模板 label to stay single-line, got height %.1f", info.Bounds.H)
	}
}

func TestReplyMessageDefaultCollapsedAndToggleable(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	app := New(workspace.New(st))
	app.NewProject("测试书")
	longReply := "第一段正文，用来测试折叠后的完整正文不会直接全部渲染出来，必须超过四十八个字符的预览截断长度。" +
		"继续补充一段足够长的文本确保超出四十八字截断上限。" +
		"第二段隐藏正文_UNIQUE_BODY_MARKER。"
	app.session.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "继续写"),
		models.NewChatMessage(models.RoleAssistant, longReply),
	}
	app.router.Replace("/write/" + app.session.Project.ID)

	tt := ui.NewTester(app.View, 1280, 820)
	tt.Frame()
	countMarker := func() int {
		n := 0
		for _, txt := range tt.Texts() {
			if strings.Contains(txt, "UNIQUE_BODY_MARKER") {
				n++
			}
		}
		return n
	}

	if !tt.HasText("展开回复") || countMarker() != 1 {
		t.Fatalf("expected assistant reply body to be collapsed by default: %q", tt.Texts())
	}
	if err := tt.Click("展开回复"); err != nil {
		t.Fatalf("click 展开回复: %v", err)
	}
	tt.Frame()
	if !tt.HasText("收起回复") || countMarker() < 2 {
		t.Fatalf("expected assistant reply body to appear after expanding: %q", tt.Texts())
	}
	if err := tt.Click("收起回复"); err != nil {
		t.Fatalf("click 收起回复: %v", err)
	}
	tt.Frame()
	if !tt.HasText("展开回复") || countMarker() != 1 {
		t.Fatalf("expected assistant reply body to collapse again: %q", tt.Texts())
	}
}

func TestReplyCollapsedSnippetMatchesBodyFontSize(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	app := New(workspace.New(st))
	app.settings.BodyFontSize = 20
	app.settings.UIFont = models.ReaderFontWenkai
	app.NewProject("字体测试书")
	app.session.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "继续写"),
		models.NewChatMessage(models.RoleAssistant, "夜色漫过窗台，灯火在纸页上轻轻晃动。"),
	}
	app.router.Replace("/write/" + app.session.Project.ID)

	tt := ui.NewTester(app.View, 1280, 820)
	settlePage(tt)

	measureLine := func() float32 {
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleText && strings.Contains(info.Name, "夜色漫过窗台") {
				return info.Bounds.H
			}
		}
		return 0
	}

	collapsedH := measureLine()
	if collapsedH <= 0 {
		t.Fatalf("collapsed reply snippet not found: %q", tt.Texts())
	}
	if err := tt.Click("展开回复"); err != nil {
		t.Fatalf("click 展开回复: %v", err)
	}
	settlePage(tt)
	expandedH := measureLine()
	if expandedH <= 0 {
		t.Fatalf("expanded reply body not found: %q", tt.Texts())
	}
	if err := tt.Click("收起回复"); err != nil {
		t.Fatalf("click 收起回复: %v", err)
	}
	settlePage(tt)
	recollapsedH := measureLine()
	if diff := recollapsedH - expandedH; diff > 2 || diff < -2 {
		t.Fatalf("collapsed line height %.1f differs from expanded %.1f (initial %.1f)", recollapsedH, expandedH, collapsedH)
	}
	var userH float32
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleText && info.Name == "继续写" {
			userH = info.Bounds.H
			break
		}
	}
	if userH <= 0 {
		t.Fatalf("user bubble text not found: %q", tt.Texts())
	}
	if userH-expandedH > 0.5 || expandedH-userH > 0.5 {
		t.Fatalf("user bubble line height %.1f should match assistant reply %.1f", userH, expandedH)
	}
}
