package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
)

func assertReactiveClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if got := tt.Untracked(); len(got) > 0 {
		t.Fatalf("untracked signal reads: %v", got)
	}
	if got := tt.StaticEffects(); len(got) > 0 {
		t.Fatalf("static effects: %v", got)
	}
}

func remakesSince(tt *ui.Tester, from int) []ui.Remake {
	return append([]ui.Remake(nil), tt.Remakes()[from:]...)
}

func remakeLocations(remakes []ui.Remake) []string {
	out := make([]string, len(remakes))
	for i, r := range remakes {
		out[i] = r.At
	}
	return out
}

func TestViewScreensAreReactivelyClean(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("反应式书稿")
	s := a.session
	s.Editor.Set("第一章 夜航\n\n雨落在铁皮屋顶上。")
	s.Sync(a)
	a.SaveAll()
	a.router.Replace("/library")

	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("反应式书稿") || !tt.HasText("书架") {
		t.Fatalf("library texts = %q", tt.Texts())
	}
	assertReactiveClean(t, tt)

	steps := []struct {
		label   string
		path    string
		hasText string
	}{
		{"创作", "/write/" + s.Project.ID, "发送"},
		{"阅读", "/read/" + s.Project.ID, "返回创作"},
		{"设置", "/settings", "连接与模型"},
	}
	for _, step := range steps {
		if err := tt.Click(step.label); err != nil {
			t.Fatalf("click %s: %v", step.label, err)
		}
		settlePage(tt)
		if got := a.router.Path(); got != step.path {
			t.Fatalf("after %s path = %q, want %q", step.label, got, step.path)
		}
		if !tt.HasText(step.hasText) {
			t.Fatalf("%s page is missing %q: %q", step.path, step.hasText, tt.Texts())
		}
		if builds != 1 {
			t.Fatalf("navigating to %s rebuilt the view %d times", step.label, builds)
		}
		assertReactiveClean(t, tt)
	}

	if err := tt.Click("外观与交互"); err != nil {
		t.Fatalf("open appearance tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText("明暗外观") {
		t.Fatalf("appearance tab is missing: %q", tt.Texts())
	}
	if builds != 1 {
		t.Fatalf("switching settings tab rebuilt the view %d times", builds)
	}
	assertReactiveClean(t, tt)
}

func TestToastAndDialogsDoNotRebuildShell(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("隔离测试")
	a.session.Editor.Set("第一章\n\n正文。")
	a.session.Sync(a)
	a.SaveAll()
	a.router.Replace("/settings")

	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	// Learn the remake call sites of the shell and page regions so transient
	// updates can be checked against them without depending on source line
	// numbers.
	protected := map[string]bool{}
	recordProtected := func(name string, trigger func()) {
		t.Helper()
		from := len(tt.Remakes())
		trigger()
		tt.Frame()
		remakes := remakesSince(tt, from)
		if len(remakes) == 0 {
			t.Fatalf("%s invalidation did not remake any region", name)
		}
		for _, r := range remakes {
			protected[r.At] = true
		}
	}
	recordProtected("window bar", a.invalidateWindowBar)
	recordProtected("sidebar", a.invalidateSidebar)
	recordProtected("main content", a.Invalidate)
	assertReactiveClean(t, tt)

	// A toast wakes only its own stack.
	from := len(tt.Remakes())
	a.Toast("隔离提示")
	tt.Frame()
	show := remakesSince(tt, from)
	if len(show) != 1 {
		t.Fatalf("showing a toast remade %d regions (%v), want 1", len(show), remakeLocations(show))
	}
	toastAt := show[0].At
	if protected[toastAt] {
		t.Fatalf("toast shares the remade region %s with shell or page", toastAt)
	}
	if show[0].Made == 0 {
		t.Fatal("showing a toast made no elements")
	}
	if !tt.HasText("隔离提示") {
		t.Fatalf("toast text is missing: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)

	from = len(tt.Remakes())
	if err := tt.Click("关闭提示"); err != nil {
		t.Fatalf("dismiss toast: %v", err)
	}
	tt.Frame()
	hide := remakesSince(tt, from)
	if len(hide) != 1 || hide[0].At != toastAt {
		t.Fatalf("dismissing a toast remade %v, want only %s", remakeLocations(hide), toastAt)
	}
	if hide[0].Retired == 0 {
		t.Fatal("dismissing a toast retired no elements")
	}
	if tt.HasText("隔离提示") {
		t.Fatalf("toast stayed visible: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)

	checkIsolated := func(name string, remakes []ui.Remake) {
		t.Helper()
		for _, r := range remakes {
			if protected[r.At] {
				t.Fatalf("%s rebuilt the shell or page region %s", name, r.At)
			}
			if r.At == toastAt {
				t.Fatalf("%s rebuilt the toast region %s", name, r.At)
			}
		}
	}

	// Command palette: the layer opens and closes without touching the page,
	// sidebar, window bar or toast stack.
	from = len(tt.Remakes())
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !a.paletteOpen.Peek() || !tt.HasText("打开宇宙") {
		t.Fatalf("command palette did not open: %q", tt.Texts())
	}
	opened := remakesSince(tt, from)
	if len(opened) == 0 {
		t.Fatal("opening the command palette made no elements")
	}
	checkIsolated("opening the command palette", opened)
	assertReactiveClean(t, tt)

	from = len(tt.Remakes())
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.paletteOpen.Peek() {
		t.Fatal("command palette stayed open after Escape")
	}
	checkIsolated("closing the command palette", remakesSince(tt, from))
	assertReactiveClean(t, tt)

	// A modal confirmation opened from background work also stays in its own
	// layer.
	from = len(tt.Remakes())
	a.askConfirm("隔离确认", "不会重建页面。", false, nil)
	tt.Frame()
	if !a.confirmOpen.Peek() || !tt.HasText("隔离确认") {
		t.Fatalf("confirmation did not open: %q", tt.Texts())
	}
	checkIsolated("opening the confirmation", remakesSince(tt, from))
	assertReactiveClean(t, tt)

	from = len(tt.Remakes())
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.confirmOpen.Peek() {
		t.Fatal("confirmation stayed open after Escape")
	}
	checkIsolated("closing the confirmation", remakesSince(tt, from))
	assertReactiveClean(t, tt)

	// The in-window file picker owns its own dynamic view.
	from = len(tt.Remakes())
	a.openInWindowFileDialog("隔离文件", "save", t.TempDir(), "note.txt", []string{"txt"}, nil)
	tt.Frame()
	if !a.fileDialogOpen.Peek() || !tt.HasText("隔离文件") {
		t.Fatalf("file picker did not open: %q", tt.Texts())
	}
	checkIsolated("opening the file picker", remakesSince(tt, from))
	assertReactiveClean(t, tt)

	from = len(tt.Remakes())
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.fileDialogOpen.Peek() {
		t.Fatal("file picker stayed open after Escape")
	}
	checkIsolated("closing the file picker", remakesSince(tt, from))
	assertReactiveClean(t, tt)

	if builds != 1 {
		t.Fatalf("transient updates rebuilt the view %d times", builds)
	}
}

func TestThemeSwitchRestylesInPlace(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("主题切换")
	a.SaveAll()
	a.router.Replace("/settings")

	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()
	settlePage(tt)

	if err := tt.Click("外观与交互"); err != nil {
		t.Fatalf("open appearance tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText("明暗外观") || !tt.HasText("切换外观") {
		t.Fatalf("appearance controls are missing: %q", tt.Texts())
	}
	if a.settings.Theme != models.ThemeSystem {
		t.Fatalf("initial theme = %q, want system", a.settings.Theme)
	}
	before := len(tt.Remakes())

	if err := tt.Click("切换外观"); err != nil {
		t.Fatalf("switch to light: %v", err)
	}
	tt.Frame()
	if a.settings.Theme != models.ThemeLight {
		t.Fatalf("theme after first click = %q, want light", a.settings.Theme)
	}
	if !tt.HasExactText("浅色") {
		t.Fatalf("light mode label is missing: %q", tt.Texts())
	}
	if got := len(tt.Remakes()) - before; got != 0 {
		t.Fatalf("switching to light remade %d regions (%v)", got, remakeLocations(remakesSince(tt, before)))
	}
	lightImage := tt.Image()

	if err := tt.Click("切换外观"); err != nil {
		t.Fatalf("switch to dark: %v", err)
	}
	tt.Frame()
	if a.settings.Theme != models.ThemeDark {
		t.Fatalf("theme after second click = %q, want dark", a.settings.Theme)
	}
	if !tt.HasExactText("深色") {
		t.Fatalf("dark mode label is missing: %q", tt.Texts())
	}
	if got := len(tt.Remakes()) - before; got != 0 {
		t.Fatalf("switching to dark remade %d regions (%v)", got, remakeLocations(remakesSince(tt, before)))
	}
	darkImage := tt.Image()
	if diff := differingPixels(lightImage, darkImage); diff < 100_000 {
		t.Fatalf("switching light to dark changed only %d pixels", diff)
	}

	if err := tt.Click("切换外观"); err != nil {
		t.Fatalf("switch back to system: %v", err)
	}
	tt.Frame()
	if a.settings.Theme != models.ThemeSystem {
		t.Fatalf("theme after third click = %q, want system", a.settings.Theme)
	}
	if !tt.HasExactText("跟随系统") {
		t.Fatalf("system mode label is missing: %q", tt.Texts())
	}
	if got := len(tt.Remakes()) - before; got != 0 {
		t.Fatalf("switching back to system remade %d regions (%v)", got, remakeLocations(remakesSince(tt, before)))
	}
	if builds != 1 {
		t.Fatalf("theme switch rebuilt the view %d times", builds)
	}
	assertReactiveClean(t, tt)

	// A palette family switch only restyles through signals and refreshes the
	// small dynamic rail detail, never the view itself.
	from := len(tt.Remakes())
	if err := tt.Click("柔雾晨绿"); err != nil {
		t.Fatalf("switch theme family: %v", err)
	}
	tt.Frame()
	if got := a.ThemeName(); got != design.ThemeBotanical {
		t.Fatalf("theme family = %q, want botanical", got)
	}
	if builds != 1 {
		t.Fatalf("switching theme family rebuilt the view %d times", builds)
	}
	for _, r := range remakesSince(tt, from) {
		if !strings.Contains(r.At, "settings.go:") {
			t.Fatalf("switching theme family remade an unrelated region at %s", r.At)
		}
	}
	assertReactiveClean(t, tt)
}

func TestStreamingReplyUpdatesWithoutMainContentRemake(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	newBook(t, tt)
	settlePage(tt)

	mainContent := map[string]bool{}
	from := len(tt.Remakes())
	a.Invalidate()
	tt.Frame()
	for _, r := range remakesSince(tt, from) {
		mainContent[r.At] = true
	}
	if len(mainContent) == 0 {
		t.Fatal("invalidation did not remake main content")
	}
	settlePage(tt)
	assertReactiveClean(t, tt)

	s := a.session
	reply := models.NewChatMessage(models.RoleAssistant, "")
	s.Payload.Messages = []models.ChatMessage{reply}
	s.Streaming = true
	s.StreamingMessageID = reply.ID
	s.appendContent(reply.ID, "第一句。")
	a.Invalidate()
	tt.Frame()
	settlePage(tt)
	if !tt.HasText("第一句。") {
		t.Fatalf("initial streaming reply is missing: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)

	from = len(tt.Remakes())
	s.appendContent(reply.ID, "第二句。")
	s.bumpStreamRev(a)
	tt.Frame()
	for _, r := range remakesSince(tt, from) {
		if mainContent[r.At] {
			t.Fatalf("streaming revision remade main content at %s", r.At)
		}
	}
	if !tt.HasText("第一句。第二句。") {
		t.Fatalf("streaming reply did not update: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}
