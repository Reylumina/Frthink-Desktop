package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
)

func TestPaletteSubmit(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	// Focus the manuscript editor first so Cmd+K tests autofocusing SearchField from another widget.
	if info, ok := tt.AccessNamed("正文"); ok {
		tt.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
		tt.Frame()
	}

	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !a.paletteOpen.Peek() {
		t.Fatal("Cmd+K did not open command palette")
	}

	tt.Type("设置")
	tt.Frame()
	if query := a.paletteQuerySignal().Peek(); query != "设置" {
		t.Fatalf("paletteQuery = %q, want %q", query, "设置")
	}

	tt.Key(0, ui.KeyEnter)
	settlePage(tt)
	if a.paletteOpen.Peek() {
		t.Fatal("Enter left command palette open")
	}
	if got := a.router.Path(); got != "/settings" {
		t.Fatalf("path = %q, want /settings", got)
	}
}

func TestReaderDarkPageSwapsToDarkChromeTheme(t *testing.T) {
	light := design.PaletteFor(design.ThemeEditorial, false)
	dark := readerDarkTheme(&ui.Theme{Text: light.Ink, Background: light.Shell})
	if !dark.Dark {
		t.Fatal("reader dark theme is not dark")
	}
	if dark.Background != design.ReaderDarkPaper {
		t.Fatalf("background = %v, want the reader dark paper", dark.Background)
	}
	if p := design.For(dark); p.InkMuted == light.InkMuted {
		t.Fatalf("chrome palette did not switch to a dark family: %v", p.InkMuted)
	}
}

func TestSettingsRoutesActivateTheSettingsNavItem(t *testing.T) {
	a := newTestApp(t)
	for _, path := range []string{
		"/settings", "/appearance", "/materials", "/materials/skills", "/materials/corpus",
		"/materials/rules", "/materials/worldbuild", "/materials/prompts", "/archive",
		"/storage", "/about", "/skills",
	} {
		a.router.Replace(path)
		if !a.navActive("/settings") {
			t.Errorf("navActive(/settings) is false on %s", path)
		}
	}
}

func TestWorldEventsAndEntries(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	a.setWorldSection("事件卡")
	a.router.Replace("/world/" + a.session.Project.ID)
	settlePage(tt)

	if !tt.HasText("尚未选择事件卡") {
		t.Fatalf("expected empty event state, got %q", tt.Texts())
	}
	focusCreateInput(t, tt, "新建事件")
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
	focusCreateInput(t, tt, "新建条目")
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

func TestNarrowSkillsAndRules(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 760, 820)
	newBook(t, tt)
	tt.Frame()

	a.router.Push("/skills")
	settlePage(tt)
	for _, want := range []string{"全局预设与技能", "全局预设", "去 AI 味规则"} {
		if !tt.HasText(want) {
			t.Fatalf("/skills at 760x820 missing %q: %q", want, tt.Texts())
		}
	}

	a.router.Push("/materials/rules")
	settlePage(tt)
	for _, want := range []string{"长期规则摘要", "当前摘要", "编辑摘要"} {
		if !tt.HasText(want) {
			t.Fatalf("/materials/rules at 760x820 missing %q: %q", want, tt.Texts())
		}
	}
}

func TestManuscriptCrumb(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	a.router.Push("/manuscript/" + a.session.Project.ID)
	settlePage(tt)

	if got := a.windowCrumb(); got != "正文" {
		t.Fatalf("windowCrumb() = %q, want %q", got, "正文")
	}
}

func TestWorldDialogsAndBuildPage(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	a.setWorldSection("人物卡")
	a.router.Replace("/world/" + a.session.Project.ID)
	settlePage(tt)

	if err := tt.Click("分组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.worldGroupOpen.Peek() || !tt.HasText("人物分组") {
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
	if !a.charLibraryOpen.Peek() || !tt.HasText("人物卡库为空") {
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

func TestReaderMorePanelCompact(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	a.router.Push("/read/" + a.session.Project.ID)
	settlePage(tt)

	if err := tt.Click("更多阅读操作"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.session.readerShowMoreSignal().Peek() || !tt.HasText("在此处加书签") || !tt.HasText("导出正文") {
		t.Fatalf("readerMorePanel did not open: %q", tt.Texts())
	}
	if err := tt.Click("在此处加书签"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.session.readerShowMoreSignal().Peek() {
		t.Fatal("readerMorePanel stayed open after clicking action")
	}
}

func TestManuscriptTrimIndent(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()

	a.session.Editor.Set("第一章\n\n\u3000\u3000第一段。\n\n  第二段。")
	a.router.Push("/manuscript/" + a.session.Project.ID)
	settlePage(tt)

	if !tt.HasText("去首行缩进") {
		t.Fatalf("expected 去首行缩进 button when text has leading indent: %q", tt.Texts())
	}
	if err := tt.Click("去首行缩进"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.session.Editor.String(); got != "第一章\n\n第一段。\n\n第二段。" {
		t.Fatalf("trimmed manuscript = %q", got)
	}
}

func focusCreateInput(t *testing.T, tt *ui.Tester, action string) {
	t.Helper()
	info, ok := tt.AccessNamed(action)
	if !ok {
		t.Fatalf("missing create button %q: %q", action, tt.Texts())
	}
	tt.ClickAt(ui.Point{X: info.Bounds.X - 40, Y: info.Bounds.Y + info.Bounds.H/2})
	tt.Frame()
}
