package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/backup"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/core/taskrun"
	"frthink/internal/design"
	"frthink/internal/engine/workspace"
	"frthink/internal/version"
)

func TestShelfAndWriterBuild(t *testing.T) {
	a := newTestApp(t)
	tt := newAppTester(t, a, 1280, 820)
	if !tt.HasText(version.AppName) || !tt.HasText("书架") {
		t.Fatalf("shelf texts = %q", tt.Texts())
	}
	newBook(t, tt)
	tt.Frame()
	if !tt.HasText("从这里开始写") {
		t.Fatalf("writer texts = %q", tt.Texts())
	}
	if !tt.HasText("发送") {
		t.Fatalf("composer missing; texts = %q", tt.Texts())
	}
	if a.session == nil {
		t.Fatal("session was not created")
	}
}

func TestToastAppears(t *testing.T) {
	a := newTestApp(t)
	tt := newAppTester(t, a, 1280, 820)
	tt.Frame()
	a.Toast("已保存")
	tt.Frame()
	if !tt.HasText("已保存") {
		t.Fatalf("toast texts = %q", tt.Texts())
	}
}

func TestBodyWindowSaveAndReopen(t *testing.T) {
	a, _ := newBookTester(t, 1280, 820)
	s := a.session
	text := strings.Repeat("甲", store.BodyPageSize*2) + "旧尾部"
	s.Body.Set(text)
	s.SaveNow(a)
	project := s.Project
	a.CloseProject()
	a.shelf.loadProject(project)
	s = a.session
	if s.BodyWindow == nil {
		t.Fatal("large book did not open as a window")
	}
	if s.WordCount != len([]rune(text)) {
		t.Fatalf("word count = %d", s.WordCount)
	}
	if len(s.Body.String()) >= len(text) {
		t.Fatalf("editor loaded the whole book: %d", len(s.Body.String()))
	}
	full, err := s.FullManuscript(a)
	if err != nil || full != text {
		t.Fatalf("full len=%d err=%v", len(full), err)
	}
	if s.BodyWindow.StartPage > 0 {
		before := len([]rune(s.Body.String()))
		s.LoadEarlierPage(a)
		if s.BodyWindow.StartPage != 0 || len([]rune(s.Body.String())) <= before {
			t.Fatalf("earlier page was not loaded: start=%d", s.BodyWindow.StartPage)
		}
		if full, err := s.FullManuscript(a); err != nil || full != text {
			t.Fatalf("full after loading earlier page len=%d err=%v", len(full), err)
		}
	}
	if err := backup.EnsurePayloadBody(a.ws.Store(), &s.Payload, project.ID); err != nil || s.Payload.Manuscript != text {
		t.Fatalf("export body len=%d err=%v", len(s.Payload.Manuscript), err)
	}
	s.Payload.Manuscript = ""
	s.Body.Set(s.Body.String() + "新结尾")
	s.SaveNow(a)
	a.CloseProject()
	a.shelf.loadProject(project)
	full, err = a.session.FullManuscript(a)
	if err != nil || full != text+"新结尾" {
		t.Fatalf("after reopen len=%d err=%v tail=%q", len(full), err, full[len(full)-20:])
	}
}

func TestBodyWindowBlocksSaveWhenPagesCorrupt(t *testing.T) {
	a, _ := newBookTester(t, 1280, 820)
	s := a.session
	s.Body.Set(strings.Repeat("甲", store.BodyPageSize*3))
	s.SaveNow(a)
	project := s.Project
	a.CloseProject()
	if err := os.Remove(filepath.Join(a.ws.Store().ProjectDir(project.ID), "body.meta.json")); err != nil {
		t.Fatal(err)
	}
	a.shelf.loadProject(project)
	if a.session.BodyError == "" {
		t.Fatal("missing meta was not reported")
	}
	a.session.SaveNow(a)
	page, exists, err := a.ws.Store().LoadBodyPage(project.ID, 0)
	if err != nil || !exists || page == "" {
		t.Fatalf("page was lost exists=%v err=%v", exists, err)
	}
}

func TestThinkingLevelSitsInComposer(t *testing.T) {
	a, tt := newBookTester(t, 1280, 820)
	if !tt.HasText("思考") || !tt.HasText("模型与思考") {
		t.Fatalf("composer texts = %q", tt.Texts())
	}
	if err := tt.Click("模型与思考"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("推理参数") || !tt.HasText("off") || !tt.HasText("温度") {
		t.Fatalf("model panel texts = %q", tt.Texts())
	}

	provider := a.settings.ActiveProvider()
	if provider == nil {
		t.Fatal("no active provider")
	}
	levels := provider.SupportedThinkingLevels()
	slider, ok := tt.AccessByRole(ui.RoleSlider, "思考")
	if !ok {
		t.Fatal("thinking slider is missing")
	}
	if int(slider.Max)+1 != len(levels) || int(slider.Min) != 0 {
		t.Fatalf("slider range = %v to %v, levels = %v", slider.Min, slider.Max, levels)
	}

	// Home resets to off; every Right step moves one level up.
	tt.ClickAt(ui.Point{X: slider.Bounds.X + slider.Bounds.W/2, Y: slider.Bounds.Y + slider.Bounds.H/2})
	tt.Frame()
	tt.Key(0, ui.KeyHome)
	tt.Frame()
	highIndex := 0
	for i, level := range levels {
		if level == models.ThinkingHigh {
			highIndex = i
		}
	}
	for i := 0; i < highIndex; i++ {
		tt.Key(0, ui.KeyRight)
		tt.Frame()
	}
	if got := provider.EffectiveThinkingLevel(); got != models.ThinkingHigh {
		t.Fatalf("thinking level = %q, want high", got)
	}
	if !tt.HasText("high") {
		t.Fatalf("level name missing from the row: %q", tt.Texts())
	}

	// Anthropic exposes the full ladder through max.
	a.settings.Providers = append(a.settings.Providers, models.NewProviderSetting(models.ProviderAnthropic))
	a.settings.ActiveProviderID = a.settings.Providers[len(a.settings.Providers)-1].ID
	a.Invalidate()
	tt.Frame()
	anth := a.settings.ActiveProvider()
	slider, ok = tt.AccessByRole(ui.RoleSlider, "思考")
	if !ok {
		t.Fatal("thinking slider is missing for Anthropic")
	}
	if int(slider.Max)+1 != len(anth.SupportedThinkingLevels()) {
		t.Fatalf("Anthropic slider stops = %v, levels = %v", slider.Max, anth.SupportedThinkingLevels())
	}
	tt.ClickAt(ui.Point{X: slider.Bounds.X + slider.Bounds.W/2, Y: slider.Bounds.Y + slider.Bounds.H/2})
	tt.Frame()
	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	if got := anth.EffectiveThinkingLevel(); got != models.ThinkingMax {
		t.Fatalf("Anthropic thinking level = %q, want max", got)
	}
}

func TestModelPanelListsOnlyTheActiveProvider(t *testing.T) {
	a := newTestApp(t)
	a.settings.Providers = []models.ProviderSetting{
		models.NewProviderSetting(models.ProviderDeepSeek),
		models.NewProviderSetting(models.ProviderOpenRouter),
	}
	active := &a.settings.Providers[0]
	other := &a.settings.Providers[1]
	active.Model = "deepseek-flash"
	other.Model = "openrouter-flagship"
	a.settings.ActiveProviderID = active.ID
	a.providerCtrl.apiKeys = map[string]string{active.ID: "k", other.ID: "k"}
	a.providerCtrl.chatModelOptions = map[string][]string{
		active.ID: {"deepseek-chat"},
		other.ID:  {"openrouter-only"},
	}

	tt := newAppTester(t, a, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	if err := tt.Click("模型与思考"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("deepseek-chat") {
		t.Fatalf("active service models are missing: %q", tt.Texts())
	}
	if tt.HasText("openrouter-only") || tt.HasText("OpenRouter") {
		t.Fatalf("another service leaked into the composer: %q", tt.Texts())
	}
}

func TestStreamingHasOneSwitch(t *testing.T) {
	a := newTestApp(t)
	tt := newAppTester(t, a, 1280, 820)
	a.ShowSettings()
	settlePage(tt)
	provider := a.settings.ActiveProvider()
	if provider == nil {
		t.Fatal("no active provider")
	}
	// The provider page must not carry a second streaming control.
	if switches := byRole(tt, ui.RoleSwitch, "流式输出"); len(switches) != 0 {
		t.Fatalf("provider page still has a stream switch: %+v", switches)
	}
	provider.Stream = true
	a.settings.StreamByDefault = false
	a.router.Replace(settingsRoute(settingsTabWriting))
	settlePage(tt)
	switches := byRole(tt, ui.RoleSwitch, "默认流式输出")
	if len(switches) != 1 || switches[0].Checked {
		t.Fatalf("stream switch = %+v", switches)
	}
	if err := tt.Click("默认流式输出"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !provider.Stream || !a.settings.StreamByDefault {
		t.Fatalf("stream = provider %v / global %v", provider.Stream, a.settings.StreamByDefault)
	}
	a.router.Replace(settingsRoute(settingsTabAppearance))
	settlePage(tt)
	if tt.HasText("默认流式输出") {
		t.Fatalf("appearance still repeats the stream switch: %q", tt.Texts())
	}
}

func TestBodyTypographyDefaults(t *testing.T) {
	settings := models.NewSettings()
	if settings.BodyFontSize != models.DefaultBodyFontSize ||
		settings.ReaderLineHeight != models.DefaultReaderLineHeight ||
		settings.ParagraphGap != models.DefaultParagraphGap {
		t.Fatalf("typography = %.0f / %.1f / %.0f", settings.BodyFontSize, settings.ReaderLineHeight, settings.ParagraphGap)
	}
}

func TestBodyRangeIndex(t *testing.T) {
	payload := models.NewProjectPayload()
	if got := bodyRangeIndex(payload); got != 1 {
		t.Fatalf("default index = %d, want nearest 4K", got)
	}
	payload.BodyPromptSendWhole = true
	if got := bodyRangeIndex(payload); got != 0 {
		t.Fatalf("whole index = %d", got)
	}
}

func TestBranchesPageListsRootAndBranch(t *testing.T) {
	a, tt := newBookTester(t, 1280, 820)
	original := a.session.Project
	a.shelf.CreateBranch(original)
	branch := a.shelf.Branches(original)[0]
	if branch.ID == original.ID {
		branch = a.shelf.Branches(original)[1]
	}
	a.router.Push("/branches/" + original.ID)
	tt.Frame()
	if !tt.HasText("新建分支") || !tt.HasText("分支") {
		t.Fatalf("branch page = %q", tt.Texts())
	}
	// Both drafts are listed with a marker on the one being viewed.
	if !tt.HasText(original.Title) {
		t.Fatalf("the main draft is missing: %q", tt.Texts())
	}
	if !tt.HasText(branch.Title) {
		t.Fatalf("the branch is missing: %q", tt.Texts())
	}
	if !tt.HasText("当前") {
		t.Fatalf("no current marker: %q", tt.Texts())
	}
	if len(byRole(tt, ui.RoleButton, branch.Title)) == 0 {
		t.Fatalf("the branch row is not one focusable control: %q", tt.Texts())
	}

	// The whole row opens a draft; its 打开 text is an affordance, not a second control.
	if err := tt.Click(branch.Title); err != nil {
		t.Fatal(err)
	}
	if a.session == nil || a.session.Project.ID != branch.ID {
		t.Fatalf("open did not switch drafts: %+v", a.session)
	}
}

func TestBookInfoUpdatesProjectAndSession(t *testing.T) {
	a, _ := newBookTester(t, 1280, 820)
	project := a.session.Project
	a.bookInfo.begin(project)
	a.bookInfo.titleDraft = "新书名"
	a.bookInfo.synopsisDraft = "新的简介"
	a.bookInfo.save()
	if a.bookInfo.isOpen() {
		t.Fatal("dialog stayed open")
	}
	if a.session.Project.Title != "新书名" || a.session.Project.Synopsis != "新的简介" {
		t.Fatalf("session = %+v", a.session.Project)
	}
	var found bool
	for _, item := range a.shelf.projects {
		if item.ID == project.ID {
			found = item.Title == "新书名" && item.Synopsis == "新的简介"
		}
	}
	if !found {
		t.Fatalf("project not updated: %+v", a.shelf.projects)
	}
}

func TestSidebarShowsPausedSave(t *testing.T) {
	a, tt := newBookTester(t, 1280, 820)
	a.session.BodyError = "正文页损坏"
	a.invalidateSidebar()
	tt.Frame()
	if !tt.HasText("保存已暂停") {
		t.Fatalf("sidebar footer = %q", tt.Texts())
	}
}

func TestShelfTrashActionRoutesFromWriter(t *testing.T) {
	a, tt := newBookTester(t, 1280, 820)
	if !openBookSwitcher(t, tt) {
		t.Fatal("the wide writer lost its book switcher")
	}
	if err := tt.Click("回收站"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.router.Path() != "/library" || !a.shelf.showTrashSig.Peek() {
		t.Fatalf("path = %q trash = %v", a.router.Path(), a.shelf.showTrashSig.Peek())
	}
}

func TestBranchAndTrashLifecycle(t *testing.T) {
	a, _ := newBookTester(t, 1280, 820)
	a.session.Body.Set("原书正文")
	a.session.SaveNow(a)
	original := a.session.Project
	a.shelf.CreateBranch(original)
	if len(a.shelf.visibleProjects(false)) != 2 {
		t.Fatalf("active = %d", len(a.shelf.visibleProjects(false)))
	}
	var branch models.Project
	for _, project := range a.shelf.projects {
		if project.ID != original.ID {
			branch = project
		}
	}
	if branch.Title != original.Title+"（分支 1）" {
		t.Fatalf("branch title = %q", branch.Title)
	}
	if len(a.shelf.Branches(original)) != 2 {
		t.Fatalf("branches = %d", len(a.shelf.Branches(original)))
	}
	if label := branchLabel(branch, a.shelf.branchCounts); label != "（2 条分支）" {
		t.Fatalf("branch label = %q counts = %+v", label, a.shelf.branchCounts)
	}
	branchPayload, err := a.ws.Store().LoadPayload(branch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if branchPayload.Manuscript != "" {
		t.Fatalf("branch manuscript = %q", branchPayload.Manuscript)
	}
	a.shelf.TrashProject(original)
	if len(a.shelf.visibleProjects(false)) != 1 || len(a.shelf.visibleProjects(true)) != 1 {
		t.Fatalf("active=%d trash=%d", len(a.shelf.visibleProjects(false)), len(a.shelf.visibleProjects(true)))
	}
	a.shelf.RestoreProject(original)
	if len(a.shelf.visibleProjects(false)) != 2 || len(a.shelf.visibleProjects(true)) != 0 {
		t.Fatalf("restore active=%d trash=%d", len(a.shelf.visibleProjects(false)), len(a.shelf.visibleProjects(true)))
	}
	a.shelf.DeleteProjectForever(branch)
	if len(a.shelf.visibleProjects(false)) != 1 {
		t.Fatalf("delete active=%d", len(a.shelf.visibleProjects(false)))
	}
}

func TestChatVariantsAndDelete(t *testing.T) {
	a, _ := newBookTester(t, 1280, 820)
	user := models.NewChatMessage(models.RoleUser, "写一段")
	assistant := models.NewChatMessage(models.RoleAssistant, "第一版")
	assistant.AddVariant("第二版")
	assistant.SelectedVariant = 0
	a.session.Payload.Messages = []models.ChatMessage{user, assistant}
	a.session.SelectVariant(a, assistant.ID, 1)
	if got := a.session.Payload.Messages[1].Content(); got != "第二版" {
		t.Fatalf("selected variant = %q", got)
	}
	a.session.DeleteMessage(a, user.ID)
	if len(a.session.Payload.Messages) != 1 {
		t.Fatalf("messages = %d", len(a.session.Payload.Messages))
	}
	if !slices.Contains(a.session.Payload.DeletedChatMessageIDs, user.ID) {
		t.Fatal("deleted message was not recorded")
	}
}

func TestPromptReviewBuilds(t *testing.T) {
	a, tt := newBookTester(t, 1280, 820)
	a.session.Payload.RequestSnapshots = []models.RequestSnapshot{{
		ID: "snap-1", CreatedAt: models.Now(), ModelID: "test-model",
		SourceIDs:            []string{"body:authoritative"},
		Messages:             []models.LLMMessage{{Role: "user", Content: "写一段开头"}},
		EstimatedInputTokens: 20, InputBudgetTokens: 30000,
	}}
	a.router.Push("/prompts/" + a.session.Project.ID)
	tt.Frame()
	if !tt.HasText("提示词回看") || !tt.HasText("test-model") || !tt.HasText("写一段开头") {
		t.Fatalf("prompt texts = %q", tt.Texts())
	}
}

func TestNarrowLayoutBuilds(t *testing.T) {
	a := newTestApp(t)
	tt := newAppTester(t, a, 640, 430)
	tt.Frame()
	if !tt.HasText("书架") {
		t.Fatalf("shelf texts = %q", tt.Texts())
	}
	newBook(t, tt)
	tt.Frame()
	if !tt.HasText("从这里开始写") || !tt.HasText("发送") {
		t.Fatalf("narrow writer texts = %q", tt.Texts())
	}
	a.ShowSettings()
	tt.Frame()
	if !tt.HasText("服务地址") || !tt.HasText("保存设置") || !tt.HasText("存档与备份") {
		t.Fatalf("narrow settings texts = %q", tt.Texts())
	}
	a.router.Replace(settingsRoute(settingsTabArchive))
	tt.Frame()
	if !tt.HasText("批量导出书项目") {
		t.Fatalf("narrow archive texts = %q", tt.Texts())
	}
}

// The product is drawn on 暖陶纸感, so a settings document that names no family
// must resolve to it rather than to a neutral desk: a fresh install and an older
// archive both land there.
func TestAnUnnamedThemeResolvesToTheEditorialDesk(t *testing.T) {
	a := newTestApp(t)
	a.settings.ThemeName = ""
	a.settings.Theme = models.ThemeSystem
	a.applyDefaultTheme()

	if a.settings.ThemeName != string(design.ThemeEditorial) {
		t.Fatalf("theme name = %q", a.settings.ThemeName)
	}
	if fresh := models.NewSettings(); fresh.Theme != models.ThemeSystem {
		t.Fatalf("a new settings document opens in %q", fresh.Theme)
	}
}

func TestShelfControllerMutateProjectsSyncsStoreAndCounts(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	a := New(workspace.New(st))
	defer a.Close()

	p1 := models.Project{ID: "p1", Title: "Book One", BranchRootID: "p1"}
	p2 := models.Project{ID: "p2", Title: "Book One Branch", BranchRootID: "p1"}
	a.shelf.setProjects([]models.Project{p1, p2})

	if got := len(a.shelf.projectsStore.Peek()); got != 2 {
		t.Fatalf("expected 2 projects in store, got %d", got)
	}
	if got := a.shelf.branchCounts["p1"]; got != 2 {
		t.Fatalf("expected branch count 2 for p1, got %d", got)
	}

	a.shelf.mutateProjects(func(list *[]models.Project) bool {
		now := models.Now()
		(*list)[1].TrashedAt = &now
		return true
	})

	if !a.shelf.projectsStore.Peek()[1].IsTrashed() {
		t.Fatal("expected trashed state synced to projectsStore")
	}
	if got := a.shelf.branchCounts["p1"]; got != 1 {
		t.Fatalf("expected branch count 1 after trashing branch, got %d", got)
	}
}

func TestTaskRegistryWakesTasksRev(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	a := New(workspace.New(st))
	defer a.Close()

	before := a.tasksRev.Peek()
	a.tasks.Start(taskrun.KindTranslation, 1, "全文翻译")
	if a.tasksRev.Peek() <= before {
		t.Fatalf("expected tasksRev to advance on Start: before=%d after=%d", before, a.tasksRev.Peek())
	}

	mid := a.tasksRev.Peek()
	a.tasks.Progress(taskrun.KindTranslation, 1, 2, 5, "translate", "正在翻译")
	if a.tasksRev.Peek() <= mid {
		t.Fatalf("expected tasksRev to advance on Progress: mid=%d after=%d", mid, a.tasksRev.Peek())
	}

	a.tasks.Complete(taskrun.KindTranslation, 1, "翻译完成")
	snap := a.tasks.Snapshot()
	if len(snap) != 1 || snap[0].Status != taskrun.StatusCompleted {
		t.Fatalf("expected completed task snapshot, got %+v", snap)
	}
}
