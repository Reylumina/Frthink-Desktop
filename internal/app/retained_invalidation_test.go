package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/textutil"
)

func TestRetainedNewSkillUpdatesMountedEditor(t *testing.T) {
	a := newTestApp(t)
	a.settings.Skills = []models.Skill{{
		ID:      "existing-skill",
		Name:    "现有技能",
		Content: "现有内容",
		Enabled: true,
	}}
	a.skills.setSelected("existing-skill")

	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/materials/skills")
	settlePage(tt)
	field, ok := tt.AccessByRole(ui.RoleTextField, "技能名")
	if !ok || field.Value != "现有技能" {
		t.Fatalf("initial skill editor = %+v, %v; texts = %q", field, ok, tt.Texts())
	}

	before := len(a.settings.Skills)
	if err := tt.Click("新建技能"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if len(a.settings.Skills) != before+1 {
		t.Fatalf("skills = %d, want %d", len(a.settings.Skills), before+1)
	}
	createdID := a.settings.Skills[before].ID
	if selected := a.skills.selectedSignal().Peek(); selected != createdID {
		t.Fatalf("skillsSelected = %q, want %q", selected, createdID)
	}
	if !tt.HasText("未命名技能") {
		t.Fatalf("new skill row missing from mounted UI: %q", tt.Texts())
	}
	field, ok = tt.AccessByRole(ui.RoleTextField, "技能名")
	if !ok || field.Value != "" {
		t.Fatalf("mounted editor kept the previous skill: %+v, %v", field, ok)
	}
}

func TestRetainedDeleteSkillUpdatesMountedPage(t *testing.T) {
	a := newTestApp(t)
	a.settings.Skills = []models.Skill{
		{ID: "keep-skill", Name: "保留技能", Content: "保留内容", Enabled: true},
		{ID: "drop-skill", Name: "待删除的写作规范", Content: "待删除内容", Enabled: true},
	}
	a.skills.setSelected("drop-skill")

	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/materials/skills")
	settlePage(tt)
	if !tt.HasText("待删除的写作规范") {
		t.Fatalf("skill was not rendered before deletion: %q", tt.Texts())
	}

	a.skills.deleteSkill("drop-skill")
	tt.Frame()

	if tt.HasText("待删除的写作规范") {
		t.Fatalf("deleted skill remained mounted: %q", tt.Texts())
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "技能名")
	if !ok || field.Value != "保留技能" {
		t.Fatalf("editor did not switch to the remaining skill: %+v, %v", field, ok)
	}
}

func TestRetainedSaveUniverseEntryUpdatesMountedPage(t *testing.T) {
	a := newTestApp(t)
	a.settings.UniverseEntries = []models.UniverseEntry{{
		ID:        "universe-edit",
		Title:     "旧标题",
		Body:      "世界设定内容",
		Kind:      models.UniversePreset,
		Enabled:   true,
		UpdatedAt: models.Now(),
	}}
	a.universe.setSelected("universe-edit")

	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/universe")
	settlePage(tt)
	field, ok := tt.AccessByRole(ui.RoleTextField, "标题")
	if !ok || field.Value != "旧标题" {
		t.Fatalf("initial universe title = %+v, %v; texts = %q", field, ok, tt.Texts())
	}

	entry := a.universe.entry("universe-edit")
	entry.Title = "雨夜约定"
	a.universe.saveEntry(entry)
	tt.Frame()

	if !tt.HasText("雨夜约定") || tt.HasText("旧标题") {
		t.Fatalf("mounted universe entry kept stale title: %q", tt.Texts())
	}
	field, ok = tt.AccessByRole(ui.RoleTextField, "标题")
	if !ok || field.Value != "雨夜约定" {
		t.Fatalf("mounted title field = %+v, %v", field, ok)
	}
}

func TestRetainedDeleteUniverseEntryUpdatesMountedPage(t *testing.T) {
	a := newTestApp(t)
	a.settings.UniverseEntries = []models.UniverseEntry{
		{
			ID:        "universe-keep",
			Title:     "保留的宇宙资料",
			Body:      "保留内容",
			Kind:      models.UniverseWorldbook,
			Enabled:   true,
			UpdatedAt: models.Now(),
		},
		{
			ID:        "universe-drop",
			Title:     "待删除的宇宙资料",
			Body:      "待删除内容",
			Kind:      models.UniverseWorldbook,
			Enabled:   true,
			UpdatedAt: models.Now(),
		},
	}
	a.universe.setSelected("universe-drop")

	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/universe")
	settlePage(tt)
	if !tt.HasText("待删除的宇宙资料") {
		t.Fatalf("universe entry was not rendered before deletion: %q", tt.Texts())
	}

	a.universe.deleteEntry("universe-drop")
	tt.Frame()

	if tt.HasText("待删除的宇宙资料") {
		t.Fatalf("deleted universe entry remained mounted: %q", tt.Texts())
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "标题")
	if !ok || field.Value != "保留的宇宙资料" {
		t.Fatalf("editor did not switch to the remaining entry: %+v, %v", field, ok)
	}
}

func TestRetainedClearConversationUpdatesMountedPage(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("清空聊天记录回归")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "即将清空的提问"),
		models.NewChatMessage(models.RoleAssistant, "即将清空的回答"),
	}

	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/write/" + s.Project.ID)
	settlePage(tt)
	if !tt.HasText("即将清空的提问") || !tt.HasText("即将清空的回答") {
		t.Fatalf("messages were not rendered before clearing: %q", tt.Texts())
	}

	s.ClearConversation(a)
	tt.Frame()

	if tt.HasText("即将清空的提问") || tt.HasText("即将清空的回答") {
		t.Fatalf("cleared messages remained mounted: %q", tt.Texts())
	}
	if !tt.HasText("从这里开始写") {
		t.Fatalf("empty conversation state did not appear: %q", tt.Texts())
	}
}

func openRetainedRewritePanel(t *testing.T, a *App, tt *ui.Tester, text string, anchor, head int) *Session {
	t.Helper()
	s := a.session
	if s == nil {
		t.Fatal("session is nil")
	}
	s.Body.Set(text)
	s.Body.SetSelection(anchor, head)
	a.Invalidate()
	tt.Frame()
	if err := tt.Click("改写"); err != nil {
		t.Fatalf("rewrite action did not click: %v; texts = %q", err, tt.Texts())
	}
	if !tt.HasText("改写选中正文") {
		t.Fatalf("rewrite panel did not mount: %q", tt.Texts())
	}
	return s
}

func TestRetainedRewritePromptChipUpdatesMountedPanel(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	openRetainedRewritePanel(t, a, tt, "hello world", 0, 5)

	const prompt = "把抽象概括改成可感知的动作、声音和细节，不要堆形容词。"
	field, ok := tt.AccessByRole(ui.RoleTextField, "例如：更克制、更具体")
	if !ok || field.Value != "" {
		t.Fatalf("initial instruction field = %+v, %v; texts = %q", field, ok, tt.Texts())
	}
	if err := tt.Click("更有画面感"); err != nil {
		t.Fatal(err)
	}
	field, ok = tt.AccessByRole(ui.RoleTextField, "例如：更克制、更具体")
	if !ok || field.Value != prompt {
		t.Fatalf("mounted instruction field after chip = %+v, %v; want %q", field, ok, prompt)
	}
}

func TestRetainedRewriteEmptyResultShowsMountedError(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := openRetainedRewritePanel(t, a, tt, "hello world", 0, 5)

	a.rewrite.result = ""
	a.rewrite.apply(s)
	tt.Frame()

	if !tt.HasText("改写结果为空") {
		t.Fatalf("rewrite error did not show in mounted panel: %q", tt.Texts())
	}
}

func TestRetainedRewriteApplyClosesMountedPanel(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := openRetainedRewritePanel(t, a, tt, "hello world", 0, 5)

	a.rewrite.result = "hi"
	a.rewrite.apply(s)
	tt.Frame()

	if got := s.Body.String(); got != "hi world" {
		t.Fatalf("manuscript = %q, want %q", got, "hi world")
	}
	if tt.HasText("改写选中正文") {
		t.Fatalf("rewrite panel stayed mounted after apply: %q", tt.Texts())
	}
}

func TestRetainedTranslationSegmentButtonUpdatesMountedPage(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	s.translator.Source.Set("初始原文只有一段，这一句已经足够长，可以单独成为一个翻译分段用于回归测试。")
	s.translator.RebuildTranslationPlan()
	a.router.Replace("/translate/" + s.Project.ID)
	settlePage(tt)
	if !tt.HasText("第 1 段") || tt.HasText("第 2 段") {
		t.Fatalf("initial translation page = %q", tt.Texts())
	}

	first := "第一段原文同样足够长，用来确认点击分段之后，列表会立即换成新的翻译计划并显示新分段。"
	second := "第二段原文也超过四十个汉字，这样短句合并逻辑就不会把它和相邻段落合成同一个翻译单元。"
	third := "第三段原文继续保持足够长度，确保界面重新计算后的分段数量能够从一段变成三段。"
	s.translator.Source.Set(first + "\n\n" + second + "\n\n" + third)
	if err := tt.Click("分段"); err != nil {
		t.Fatal(err)
	}

	if len(s.translator.TranslationPlan) != 3 {
		t.Fatalf("translation plan length = %d, want 3", len(s.translator.TranslationPlan))
	}
	if !tt.HasText("第 3 段") || !tt.HasText(third) || !tt.HasText("0/3 段") {
		t.Fatalf("mounted translation page did not refresh: %q", tt.Texts())
	}
}

func mountChatBook(t *testing.T, tt **ui.Tester, messages []models.ChatMessage) (*App, *Session) {
	t.Helper()
	a := newTestApp(t)
	a.NewProject("聊天动作刷新")
	s := a.session
	s.Payload.Messages = messages
	a.router.Replace("/write/" + s.Project.ID)
	tester := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tester.Close)
	tester.Frame()
	*tt = tester
	return a, s
}

func TestRetainedDeleteMessageUpdatesMountedPage(t *testing.T) {
	var tt *ui.Tester
	user := models.NewChatMessage(models.RoleUser, "即将删除的提问")
	assistant := models.NewChatMessage(models.RoleAssistant, "保留在页面上的回复")
	a, s := mountChatBook(t, &tt, []models.ChatMessage{user, assistant})
	if !tt.HasText("即将删除的提问") || !tt.HasText("保留在页面上的回复") {
		t.Fatalf("messages were not rendered before deletion: %q", tt.Texts())
	}

	s.DeleteMessage(a, user.ID)
	tt.Frame()

	if tt.HasText("即将删除的提问") {
		t.Fatalf("deleted message remained mounted: %q", tt.Texts())
	}
	if !tt.HasText("保留在页面上的回复") {
		t.Fatalf("remaining message vanished after deletion: %q", tt.Texts())
	}
}

func TestRetainedSelectVariantUpdatesMountedPage(t *testing.T) {
	var tt *ui.Tester
	assistant := models.NewChatMessage(models.RoleAssistant, "甲版本回复")
	assistant.AddVariant("乙版本回复")
	assistant.SelectedVariant = 0
	a, s := mountChatBook(t, &tt, []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "写两个版本"),
		assistant,
	})
	if !tt.HasText("甲版本回复") || !tt.HasExactText("1/2") {
		t.Fatalf("initial variant was not rendered: %q", tt.Texts())
	}

	s.SelectVariant(a, assistant.ID, 1)
	tt.Frame()

	if !tt.HasText("乙版本回复") || tt.HasText("甲版本回复") {
		t.Fatalf("selected variant did not refresh: %q", tt.Texts())
	}
	if !tt.HasExactText("2/2") {
		t.Fatalf("variant stepper stayed stale: %q", tt.Texts())
	}
}

func TestRetainedDeleteSelectedVariantUpdatesMountedPage(t *testing.T) {
	var tt *ui.Tester
	assistant := models.NewChatMessage(models.RoleAssistant, "甲版本回复")
	assistant.AddVariant("乙版本回复")
	assistant.SelectedVariant = 1
	a, s := mountChatBook(t, &tt, []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "写两个版本"),
		assistant,
	})
	if !tt.HasText("乙版本回复") || !tt.HasExactText("2/2") {
		t.Fatalf("initial variant was not rendered: %q", tt.Texts())
	}

	s.DeleteSelectedVariant(a, assistant.ID)
	tt.Frame()

	if !tt.HasText("甲版本回复") || tt.HasText("乙版本回复") {
		t.Fatalf("remaining variant did not refresh: %q", tt.Texts())
	}
	if tt.HasExactText("1/2") || tt.HasExactText("2/2") {
		t.Fatalf("variant stepper remained after one variant was left: %q", tt.Texts())
	}

	s.DeleteSelectedVariant(a, assistant.ID)
	tt.Frame()
	if tt.HasText("甲版本回复") {
		t.Fatalf("deleting the last variant kept the bubble: %q", tt.Texts())
	}
}

func TestRetainedKeepOnlySelectedVariantUpdatesMountedPage(t *testing.T) {
	var tt *ui.Tester
	assistant := models.NewChatMessage(models.RoleAssistant, "甲版本回复")
	assistant.AddVariant("乙版本回复")
	assistant.SelectedVariant = 1
	_, s := mountChatBook(t, &tt, []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "写两个版本"),
		assistant,
	})
	if !tt.HasText("乙版本回复") || !tt.HasExactText("2/2") {
		t.Fatalf("initial variant was not rendered: %q", tt.Texts())
	}

	hoverText(t, tt, "乙版本回复")
	tt.Frame()
	clickRowMenu(t, tt, "回复操作", 1)
	tt.Frame()
	if !tt.HasText("清理历史版本") {
		t.Fatalf("reply menu has no cleanup action: %q", tt.Texts())
	}
	if err := tt.Click("清理历史版本"); err != nil {
		t.Fatalf("click cleanup action: %v", err)
	}
	tt.Frame()

	if tt.HasText("2/2") || tt.HasText("1/2") {
		t.Fatalf("variant stepper stayed after cleanup: %q", tt.Texts())
	}
	if !tt.HasText("乙版本回复") || tt.HasText("甲版本回复") {
		t.Fatalf("cleanup kept the wrong variant: %q", tt.Texts())
	}
	if len(s.Payload.Messages[1].Variants) != 1 {
		t.Fatalf("message variants = %d, want 1", len(s.Payload.Messages[1].Variants))
	}
}

func TestRetainedApplyManuscriptUpdatesMountedHeader(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("导入正文刷新")
	s := a.session
	a.router.Replace("/write/" + s.Project.ID)

	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()
	if !tt.HasText("0 字") {
		t.Fatalf("initial header did not show the empty manuscript: %q", tt.Texts())
	}

	imported := "第一章 雨夜\n雨落在铁皮屋顶上，声音很轻。"
	a.writer.applyManuscript(s, imported)
	tt.Frame()

	if !tt.HasText("第一章 雨夜") {
		t.Fatalf("chapter title did not refresh in the header: %q", tt.Texts())
	}
	wantCount := textutil.FormatCount(len([]rune("第一章 雨夜\n雨落在铁皮屋顶上，声音很轻。"))) + " 字"
	if !tt.HasText(wantCount) {
		t.Fatalf("word count %q did not refresh in the header: %q", wantCount, tt.Texts())
	}
	if got, want := s.Body.Len(), len([]rune("第一章 雨夜\n雨落在铁皮屋顶上，声音很轻。")); got != want {
		t.Fatalf("body count = %d, want %d", got, want)
	}
	if got := s.Payload.ContinuationAnchor; got != nil {
		t.Fatalf("continuation anchor = %v, want nil after import", *got)
	}
}
