package app

import (
	"fmt"
	"image"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/llm"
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

func visibleSliders(tt *ui.Tester) []ui.AccessInfo {
	sliders := make([]ui.AccessInfo, 0, 4)
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleSlider && info.Bounds.W > 0 && info.Bounds.H > 0 {
			sliders = append(sliders, info)
		}
	}
	return sliders
}

func dragSliderToEnd(tt *ui.Tester, info ui.AccessInfo) {
	y := info.Bounds.Y + info.Bounds.H/2
	tt.Drag(
		ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: y},
		ui.Point{X: info.Bounds.X + info.Bounds.W - 1, Y: y},
	)
	tt.Frame()
}

func imageRegionDiff(a, b *image.RGBA, bounds ui.Rect, width, height float32) int {
	if a.Bounds() != b.Bounds() {
		return -1
	}
	sx := float32(a.Bounds().Dx()) / width
	sy := float32(a.Bounds().Dy()) / height
	x0 := int((bounds.X - 4) * sx)
	y0 := int((bounds.Y - 4) * sy)
	x1 := int((bounds.X + bounds.W + 4) * sx)
	y1 := int((bounds.Y + bounds.H + 4) * sy)
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > a.Bounds().Dx() {
		x1 = a.Bounds().Dx()
	}
	if y1 > a.Bounds().Dy() {
		y1 = a.Bounds().Dy()
	}
	count := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				count++
			}
		}
	}
	return count
}

func remakeLocations(remakes []ui.Remake) []string {
	out := make([]string, len(remakes))
	for i, r := range remakes {
		out[i] = r.At
	}
	return out
}

func mainContentRemakeSites(t *testing.T, tt *ui.Tester, invalidate func()) map[string]bool {
	t.Helper()
	from := len(tt.Remakes())
	invalidate()
	tt.Frame()
	sites := map[string]bool{}
	for _, r := range remakesSince(tt, from) {
		// Nested boundaries are recreated by the main-content rebuild; only
		// top-level boundaries are the regions main content itself remade.
		if r.Inside != "" {
			continue
		}
		sites[r.At] = true
	}
	if len(sites) == 0 {
		t.Fatal("invalidation remade no main-content regions")
	}
	return sites
}

func assertNoMainContentRemakes(t *testing.T, tt *ui.Tester, from int, sites map[string]bool, what string) {
	t.Helper()
	for _, r := range remakesSince(tt, from) {
		if sites[r.At] {
			t.Fatalf("%s remade main content at %s", what, r.At)
		}
	}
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

func TestTypingWorldCharacterNameKeepsEditorMounted(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	newBook(t, tt)
	tt.Frame()

	a.session.Payload.World.Characters = []models.CharacterCard{models.NewCharacterCard("旧名")}
	a.worldSection = "人物卡"
	a.worldCharacter = 0
	a.router.Replace("/world/" + a.session.Project.ID)
	settlePage(tt)
	if !tt.HasText("旧名") {
		t.Fatalf("initial character name missing: %q", tt.Texts())
	}
	mainContent := mainContentRemakeSites(t, tt, a.Invalidate)
	assertReactiveClean(t, tt)

	from := len(tt.Remakes())
	if err := tt.Focus("姓名"); err != nil {
		t.Fatalf("focus character name: %v; texts = %q", err, tt.Texts())
	}
	tt.Type("远")
	tt.Frame()

	if got := a.session.Payload.World.Characters[0].Name; got != "旧名远" {
		t.Fatalf("character name = %q, want %q", got, "旧名远")
	}
	if !tt.Focused("姓名") {
		t.Fatal("character name input lost focus while typing")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "旧名远"); !ok {
		t.Fatalf("character index row did not update: %q", tt.Texts())
	}
	if !tt.HasExactText("旧名远") {
		t.Fatalf("character heading did not update: %q", tt.Texts())
	}
	assertNoMainContentRemakes(t, tt, from, mainContent, "typing in character name")
	assertReactiveClean(t, tt)
}

func TestTypingCorpusLibraryNameUpdatesSelectorWithoutMainRemake(t *testing.T) {
	a := newTestApp(t)
	a.settings.CorpusLibraries = []models.CorpusLibrary{{
		ID:      "lib-ui",
		Name:    "旧库",
		Enabled: true,
		Entries: []models.CorpusEntry{{
			ID: "entry-ui", Title: "旧句", Category: "景物", Text: "雨落在铁皮屋顶上。", Tags: []string{},
		}},
	}}
	a.corpusLibrary = 0
	tt := ui.NewTester(a.View, 1280, 1400)
	t.Cleanup(tt.Close)
	tt.Frame()
	a.router.Push("/materials/corpus")
	settlePage(tt)
	if !tt.HasExactText("旧库") {
		t.Fatalf("initial library name missing: %q", tt.Texts())
	}
	mainContent := mainContentRemakeSites(t, tt, a.Invalidate)
	assertReactiveClean(t, tt)

	from := len(tt.Remakes())
	if err := tt.Focus("名称"); err != nil {
		t.Fatalf("focus library name: %v; texts = %q", err, tt.Texts())
	}
	tt.Type("改")
	tt.Frame()

	if got := a.settings.CorpusLibraries[0].Name; got != "旧库改" {
		t.Fatalf("library name = %q, want %q", got, "旧库改")
	}
	if !tt.Focused("名称") {
		t.Fatal("library name input lost focus while typing")
	}
	if !tt.HasExactText("旧库改") || tt.HasExactText("旧库") {
		t.Fatalf("library selector did not update: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "旧库改"); !ok {
		t.Fatalf("library selector row did not update: %q", tt.Texts())
	}
	assertNoMainContentRemakes(t, tt, from, mainContent, "typing in library name")
	assertReactiveClean(t, tt)
}

func TestTypingCorpusEntryTitleKeepsEditorMounted(t *testing.T) {
	a := newTestApp(t)
	a.settings.CorpusLibraries = []models.CorpusLibrary{{
		ID:      "lib-ui",
		Name:    "描写库",
		Enabled: true,
		Entries: []models.CorpusEntry{{
			ID: "entry-ui", Title: "旧句", Category: "景物", Text: "雨落在铁皮屋顶上。", Tags: []string{},
		}},
	}}
	a.corpusLibrary = 0
	tt := ui.NewTester(a.View, 1280, 1400)
	t.Cleanup(tt.Close)
	tt.Frame()
	a.router.Push("/materials/corpus")
	settlePage(tt)

	findTitleField := func(value string) (ui.AccessInfo, bool) {
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleTextField && info.Value == value && info.Bounds.W > 0 && info.Bounds.H > 0 {
				return info, true
			}
		}
		return ui.AccessInfo{}, false
	}
	field, ok := findTitleField("旧句")
	if !ok {
		t.Fatalf("active corpus entry title field missing: %q", tt.Texts())
	}
	mainContent := mainContentRemakeSites(t, tt, a.Invalidate)
	assertReactiveClean(t, tt)

	from := len(tt.Remakes())
	tt.ClickAt(ui.Point{X: field.Bounds.X + field.Bounds.W - 6, Y: field.Bounds.Y + field.Bounds.H/2})
	tt.Frame()
	tt.Type("改")
	tt.Frame()

	if got := a.settings.CorpusLibraries[0].Entries[0].Title; got != "旧句改" {
		t.Fatalf("corpus entry title = %q, want %q", got, "旧句改")
	}
	field, ok = findTitleField("旧句改")
	if !ok {
		t.Fatalf("corpus entry title field did not show the new value: %q", tt.Texts())
	}
	if !field.Focused {
		t.Fatal("corpus entry title input lost focus while typing")
	}
	assertNoMainContentRemakes(t, tt, from, mainContent, "typing in corpus entry title")
	assertReactiveClean(t, tt)
}

func TestPopoversDoNotRebuildMainContent(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	newBook(t, tt)
	settlePage(tt)

	protected := map[string]bool{}
	recordProtected := func(name string, trigger func()) {
		t.Helper()
		from := len(tt.Remakes())
		trigger()
		tt.Frame()
		remakes := remakesSince(tt, from)
		if len(remakes) == 0 {
			t.Fatalf("%s invalidation remade no regions", name)
		}
		for _, r := range remakes {
			protected[r.At] = true
		}
	}
	recordProtected("window bar", a.invalidateWindowBar)
	recordProtected("sidebar", a.invalidateSidebar)
	recordProtected("main content", a.Invalidate)
	assertReactiveClean(t, tt)

	click := func(label string) func() {
		return func() {
			if err := tt.Click(label); err != nil {
				t.Fatalf("click %q: %v; texts = %q", label, err, tt.Texts())
			}
		}
	}
	escape := func() {
		tt.Key(0, ui.KeyEscape)
	}
	check := func(name, trigger, content string, dismiss func()) {
		t.Helper()
		from := len(tt.Remakes())
		click(trigger)()
		tt.Frame()
		if !tt.HasText(content) {
			t.Fatalf("%s did not show %q: %q", name, content, tt.Texts())
		}
		for _, r := range remakesSince(tt, from) {
			if protected[r.At] {
				t.Fatalf("opening %s remade shell/main content at %s", name, r.At)
			}
		}
		assertReactiveClean(t, tt)

		from = len(tt.Remakes())
		dismiss()
		tt.Frame()
		if tt.HasText(content) {
			t.Fatalf("%s stayed open after closing: %q", name, tt.Texts())
		}
		for _, r := range remakesSince(tt, from) {
			if protected[r.At] {
				t.Fatalf("closing %s remade shell/main content at %s", name, r.At)
			}
		}
		assertReactiveClean(t, tt)
	}

	check("model menu", "模型与思考", "模型与参数", click("收起"))
	check("body range", "范围", "发送范围", escape)
	check("writer materials", "资料", "写作资料", click("资料"))
	check("writer more", "更多", "清空聊天记录", click("更多"))

	s := a.session
	s.Editor.Set("hello world")
	s.EditorState.SetSelections(editor.Selection{Anchor: 0, Head: 5})
	a.Invalidate()
	tt.Frame()
	check("rewrite", "改写", "改写选中正文", click("收起"))

	a.pushPage("/read/" + s.Project.ID)
	settlePage(tt)
	recordProtected("window bar", a.invalidateWindowBar)
	recordProtected("sidebar", a.invalidateSidebar)
	recordProtected("main content", a.Invalidate)
	assertReactiveClean(t, tt)

	check("reader display", "阅读显示", "护眼深色纸张", click("阅读显示"))
	check("reader more", "更多阅读操作", "在此处加书签", escape)
}

func TestProviderActionsUpdateWithoutRemakingSettingsShell(t *testing.T) {
	a := newTestApp(t)
	a.settings.Providers = []models.ProviderSetting{
		models.NewProviderSetting(models.ProviderDeepSeek),
		models.NewProviderSetting(models.ProviderAnthropic),
	}
	a.settings.ActiveProviderID = a.settings.Providers[0].ID
	a.settingsProvider = 0
	a.router.Replace("/settings")

	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	settlePage(tt)

	countText := func(want string) int {
		n := 0
		for _, text := range tt.Texts() {
			if text == want {
				n++
			}
		}
		return n
	}

	// The rail summary, the provider strip tab and the editor card title all
	// name the active provider.
	if !tt.HasText("接口协议") || !tt.HasExactText("当前") || tt.HasText("设为当前") {
		t.Fatalf("initial provider editor is incomplete: %q", tt.Texts())
	}
	if got := countText("DeepSeek"); got != 3 {
		t.Fatalf("initial DeepSeek mentions = %d, want 3: %q", got, tt.Texts())
	}
	assertReactiveClean(t, tt)

	assertSettingsScoped := func(what string, remakes []ui.Remake) {
		t.Helper()
		if len(remakes) == 0 {
			t.Fatalf("%s remade no provider regions", what)
		}
		for _, r := range remakes {
			if !strings.Contains(r.At, "settings.go:") {
				t.Fatalf("%s remade the shell or an unrelated region at %s", what, r.At)
			}
		}
	}

	// Switching the editor to Claude refreshes the strip, editor and rail
	// summary without touching the rest of the settings page.
	from := len(tt.Remakes())
	if err := tt.Click("Claude"); err != nil {
		t.Fatalf("click Claude provider tab: %v; texts = %q", err, tt.Texts())
	}
	tt.Frame()
	if a.settingsProvider != 1 {
		t.Fatalf("settingsProvider = %d, want 1", a.settingsProvider)
	}
	if tt.HasText("接口协议") || !tt.HasText("设为当前") || tt.HasExactText("当前") {
		t.Fatalf("editor did not switch to Claude: %q", tt.Texts())
	}
	if got := countText("DeepSeek"); got != 2 {
		t.Fatalf("DeepSeek mentions after switching tab = %d, want 2 (strip tab and rail detail): %q", got, tt.Texts())
	}
	if got := countText("Claude"); got != 2 {
		t.Fatalf("Claude mentions after switching tab = %d, want 2 (strip tab and editor title): %q", got, tt.Texts())
	}
	assertSettingsScoped("switching provider tab", remakesSince(tt, from))
	assertReactiveClean(t, tt)

	// Activating Claude updates the badge, the editor actions, the rail
	// summary and the footer status in place.
	from = len(tt.Remakes())
	if err := tt.Click("设为当前"); err != nil {
		t.Fatalf("click 设为当前: %v; texts = %q", err, tt.Texts())
	}
	tt.Frame()
	if a.settings.ActiveProviderID != a.settings.Providers[1].ID {
		t.Fatalf("active provider = %q, want %q", a.settings.ActiveProviderID, a.settings.Providers[1].ID)
	}
	if tt.HasText("设为当前") || !tt.HasExactText("当前") {
		t.Fatalf("active badge did not follow activation: %q", tt.Texts())
	}
	if got := countText("DeepSeek"); got != 1 {
		t.Fatalf("DeepSeek mentions after activating = %d, want 1 (strip tab only): %q", got, tt.Texts())
	}
	if got := countText("Claude"); got != 3 {
		t.Fatalf("Claude mentions after activating = %d, want 3 (strip tab, editor title and rail detail): %q", got, tt.Texts())
	}
	if !tt.HasText("当前AI服务商已切换") {
		t.Fatalf("footer status did not update: %q", tt.Texts())
	}
	assertSettingsScoped("activating provider", remakesSince(tt, from))
	assertReactiveClean(t, tt)
}

func TestOverflowMenuDoesNotRebuildShell(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("菜单的书")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "写一句"),
		models.NewChatMessage(models.RoleAssistant, "雨停了，铁皮屋顶开始反光。"),
	}
	a.router.Replace("/write/" + s.Project.ID)

	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()

	protected := map[string]bool{}
	recordProtected := func(name string, trigger func()) {
		t.Helper()
		from := len(tt.Remakes())
		trigger()
		tt.Frame()
		remakes := remakesSince(tt, from)
		if len(remakes) == 0 {
			t.Fatalf("%s invalidation remade no regions", name)
		}
		for _, r := range remakes {
			protected[r.At] = true
		}
	}
	recordProtected("window bar", a.invalidateWindowBar)
	recordProtected("sidebar", a.invalidateSidebar)
	recordProtected("main content", a.Invalidate)
	assertReactiveClean(t, tt)

	hoverText(t, tt, "雨停了，铁皮屋顶开始反光。")
	tt.Frame()
	assertReactiveClean(t, tt)

	replyKey := replyMenuKey(s.Payload.Messages[1].ID)
	from := len(tt.Remakes())
	clickRowMenu(t, tt, "回复操作", 1)
	tt.Frame()
	if !tt.HasText("追加到末尾") {
		t.Fatalf("the reply menu did not open: %v", tt.Texts())
	}
	if got := a.overflowMenuKey.Peek(); got != replyKey {
		t.Fatalf("overflowMenuKey = %q, want %q", got, replyKey)
	}
	for _, r := range remakesSince(tt, from) {
		if protected[r.At] {
			t.Fatalf("opening the overflow menu remade shell/main content at %s", r.At)
		}
	}
	assertReactiveClean(t, tt)

	from = len(tt.Remakes())
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("追加到末尾") {
		t.Fatalf("the reply menu stayed open after Escape: %v", tt.Texts())
	}
	if got := a.overflowMenuKey.Peek(); got != "" {
		t.Fatalf("overflowMenuKey = %q after closing, want empty", got)
	}
	for _, r := range remakesSince(tt, from) {
		if protected[r.At] {
			t.Fatalf("closing the overflow menu remade shell/main content at %s", r.At)
		}
	}
	assertReactiveClean(t, tt)
}

func TestReaderDisplaySlidersUpdateBodyWithoutMainRemake(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("阅读滑块")
	s := a.session
	s.Editor.Set("第一章 夜航\n\n雨落在铁皮屋顶上。\n\n风从窗缝里钻进来。")
	s.Sync(a)
	a.SaveAll()
	a.router.Replace("/read/" + s.Project.ID)

	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 820)
	t.Cleanup(tt.Close)
	settlePage(tt)
	if !tt.HasText("雨落在铁皮屋顶上。") {
		t.Fatalf("reader body did not render: %q", tt.Texts())
	}
	if err := tt.Click("阅读显示"); err != nil {
		t.Fatalf("open reader display popover: %v", err)
	}
	tt.Frame()
	if !tt.HasText("护眼深色纸张") {
		t.Fatalf("reader display popover did not open: %q", tt.Texts())
	}
	sliders := visibleSliders(tt)
	if len(sliders) != 3 {
		t.Fatalf("reader display sliders = %d, want 3: %+v", len(sliders), sliders)
	}
	revBefore := a.rev.Peek()
	buildsBefore := builds
	for _, slider := range sliders {
		bodyRev := s.readerBodySignal().Peek()
		dragSliderToEnd(tt, slider)
		if got := s.readerBodySignal().Peek(); got <= bodyRev {
			t.Fatalf("reader body revision = %d, want > %d", got, bodyRev)
		}
		if !tt.HasText("护眼深色纸张") {
			t.Fatalf("reader display popover closed during slider drag: %q", tt.Texts())
		}
	}
	if a.rev.Peek() != revBefore || builds != buildsBefore {
		t.Fatalf("reader typography drag invalidated the page (rev %d -> %d, builds %d -> %d)",
			revBefore, a.rev.Peek(), buildsBefore, builds)
	}
	if a.settings.ReaderDisplayFontSize != 20 ||
		math.Abs(a.settings.ReaderDisplayLineHeight-2) > 0.001 ||
		a.settings.ReaderDisplayParagraphGap != 24 {
		t.Fatalf("reader display settings = size %.1f, line %.2f, gap %.0f",
			a.settings.ReaderDisplayFontSize, a.settings.ReaderDisplayLineHeight, a.settings.ReaderDisplayParagraphGap)
	}
	for _, want := range []string{"20 pt", "2.0 倍", "24 pt"} {
		if !tt.HasExactText(want) {
			t.Fatalf("reader display readout %q missing: %q", want, tt.Texts())
		}
	}
	assertReactiveClean(t, tt)
}

func TestAppearanceSlidersUpdatePreviewWithoutFullRebuild(t *testing.T) {
	a := newTestApp(t)
	a.router.Replace("/settings")

	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 820)
	t.Cleanup(tt.Close)
	settlePage(tt)
	if err := tt.Click("外观与交互"); err != nil {
		t.Fatalf("open appearance tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText("明暗外观") || !tt.HasText("第一章 · 夜航船") {
		t.Fatalf("appearance page did not render: %q", tt.Texts())
	}
	sliders := visibleSliders(tt)
	if len(sliders) != 3 {
		t.Fatalf("appearance sliders = %d, want 3: %+v", len(sliders), sliders)
	}
	revBefore := a.rev.Peek()
	buildsBefore := builds
	for i, slider := range sliders {
		from := len(tt.Remakes())
		dragSliderToEnd(tt, slider)
		if a.rev.Peek() != revBefore || builds != buildsBefore {
			t.Fatalf("appearance slider %d invalidated the page (rev %d -> %d, builds %d -> %d)",
				i, revBefore, a.rev.Peek(), buildsBefore, builds)
		}
		remadePreview := false
		for _, r := range remakesSince(tt, from) {
			if strings.Contains(r.At, "settings_appearance.go:") {
				remadePreview = true
				break
			}
		}
		if !remadePreview {
			t.Fatalf("appearance slider %d did not refresh the preview: %v", i, remakeLocations(remakesSince(tt, from)))
		}
	}
	if a.settings.BodyFontSize != 20 ||
		math.Abs(a.settings.ReaderLineHeight-2) > 0.001 ||
		a.settings.ParagraphGap != 24 {
		t.Fatalf("appearance settings = size %.1f, line %.2f, gap %.0f",
			a.settings.BodyFontSize, a.settings.ReaderLineHeight, a.settings.ParagraphGap)
	}
	for _, want := range []string{"20 pt", "2.0 倍", "24 pt"} {
		if !tt.HasExactText(want) {
			t.Fatalf("appearance readout %q missing: %q", want, tt.Texts())
		}
	}
	assertReactiveClean(t, tt)
}

func TestProviderSlidersUpdateWithoutProviderRebuild(t *testing.T) {
	a := newTestApp(t)
	a.router.Replace("/settings")

	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 1600)
	t.Cleanup(tt.Close)
	settlePage(tt)
	if !tt.HasText("长上下文预算") || !tt.HasText("生成参数") {
		t.Fatalf("provider settings did not render: %q", tt.Texts())
	}
	sliders := visibleSliders(tt)
	if len(sliders) != 4 {
		t.Fatalf("provider sliders = %d, want 4: %+v", len(sliders), sliders)
	}
	revBefore := a.rev.Peek()
	providerRevBefore := a.providerRev.Peek()
	buildsBefore := builds
	for i, slider := range sliders {
		dragSliderToEnd(tt, slider)
		if a.rev.Peek() != revBefore || a.providerRev.Peek() != providerRevBefore || builds != buildsBefore {
			t.Fatalf("provider slider %d rebuilt a region (rev %d -> %d, providerRev %d -> %d, builds %d -> %d)",
				i, revBefore, a.rev.Peek(), providerRevBefore, a.providerRev.Peek(), buildsBefore, builds)
		}
	}
	provider := a.settings.ActiveProvider()
	if provider == nil {
		t.Fatal("no active provider")
	}
	if math.Abs(provider.Temperature-2) > 0.001 {
		t.Fatalf("temperature = %.2f, want 2.00", provider.Temperature)
	}
	if provider.MaxTokens == 32768 {
		t.Fatalf("maximum output slider did not change MaxTokens: %d", provider.MaxTokens)
	}
	if a.settings.InputBudgetTokens != 524288 {
		t.Fatalf("input budget = %d, want 524288", a.settings.InputBudgetTokens)
	}
	if a.settings.ReservedOutputTokens != 65536 {
		t.Fatalf("reserved output = %d, want 65536", a.settings.ReservedOutputTokens)
	}
	for _, want := range []string{
		"2.00",
		fmt.Sprintf("%d", provider.MaxTokens),
		"512K（524288 token）",
		"64K（65536 token）",
		"448K（458752 token）",
	} {
		if !tt.HasExactText(want) {
			t.Fatalf("provider readout %q missing: %q", want, tt.Texts())
		}
	}
	assertReactiveClean(t, tt)
}

func TestBodyRangeSliderUpdatesReadoutWithoutFullRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("正文范围滑块")
	s := a.session
	s.Editor.Set("雨落在铁皮屋顶上。")
	s.Sync(a)
	a.SaveAll()
	a.router.Replace("/write/" + s.Project.ID)

	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 820)
	t.Cleanup(tt.Close)
	settlePage(tt)
	if err := tt.Click("范围"); err != nil {
		t.Fatalf("open body range popover: %v", err)
	}
	tt.Frame()
	if !tt.HasText("发送范围") {
		t.Fatalf("body range popover did not open: %q", tt.Texts())
	}
	sliders := visibleSliders(tt)
	if len(sliders) != 1 {
		t.Fatalf("body range sliders = %d, want 1: %+v", len(sliders), sliders)
	}
	revBefore := a.rev.Peek()
	buildsBefore := builds
	dragSliderToEnd(tt, sliders[0])
	if a.rev.Peek() != revBefore || builds != buildsBefore {
		t.Fatalf("body range drag invalidated the page (rev %d -> %d, builds %d -> %d)",
			revBefore, a.rev.Peek(), buildsBefore, builds)
	}
	if s.Payload.BodyPromptSendWhole || s.Payload.BodyPromptTailCodePoints != 1_000_000 {
		t.Fatalf("body range payload = whole %v, tail %d", s.Payload.BodyPromptSendWhole, s.Payload.BodyPromptTailCodePoints)
	}
	if !tt.HasText("发送范围") {
		t.Fatalf("body range popover closed during drag: %q", tt.Texts())
	}
	if !tt.HasText("末尾 1M 字 / 正文") {
		t.Fatalf("body range readout did not update: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)

	a.setBodyRange(s, 0)
	tt.Frame()
	if !s.Payload.BodyPromptSendWhole {
		t.Fatal("setBodyRange did not restore the whole-manuscript range")
	}
	if a.rev.Peek() == revBefore {
		t.Fatal("setBodyRange did not invalidate the page for non-drag callers")
	}
}

func TestThinkingSliderUpdatesComposerPillWithoutFullRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("思考图标")
	provider := a.settings.ActiveProvider()
	if provider == nil {
		t.Fatal("no active provider")
	}
	off := models.ThinkingOff
	provider.ThinkingLevel = &off
	if len(provider.SupportedThinkingLevels()) < 2 {
		t.Fatalf("active provider has no thinking levels: %v", provider.SupportedThinkingLevels())
	}
	a.router.Replace("/write/" + a.session.Project.ID)

	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 820)
	t.Cleanup(tt.Close)
	tt.Frame()
	pill, ok := tt.AccessByRole(ui.RoleButton, "模型与思考")
	if !ok {
		t.Fatalf("composer model pill missing: %q", tt.Texts())
	}
	if err := tt.Click("模型与思考"); err != nil {
		t.Fatalf("open model panel: %v", err)
	}
	tt.Frame()
	tt.MoveTo(ui.Point{X: 4, Y: 4})
	tt.Frame()
	before := tt.Image()
	slider, ok := tt.AccessByRole(ui.RoleSlider, "思考")
	if !ok {
		t.Fatalf("thinking slider missing: %q", tt.Texts())
	}
	revBefore := a.rev.Peek()
	providerRevBefore := a.providerRev.Peek()
	buildsBefore := builds
	pillRevBefore := a.composerPillRev.Peek()
	dragSliderToEnd(tt, slider)
	if a.rev.Peek() != revBefore || a.providerRev.Peek() != providerRevBefore || builds != buildsBefore {
		t.Fatalf("thinking slider rebuilt a region (rev %d -> %d, providerRev %d -> %d, builds %d -> %d)",
			revBefore, a.rev.Peek(), providerRevBefore, a.providerRev.Peek(), buildsBefore, builds)
	}
	if a.composerPillRev.Peek() <= pillRevBefore {
		t.Fatalf("composer pill revision = %d, want > %d", a.composerPillRev.Peek(), pillRevBefore)
	}
	if got := provider.EffectiveThinkingLevel(); got == models.ThinkingOff {
		t.Fatalf("thinking level stayed off after slider drag")
	}
	tt.MoveTo(ui.Point{X: 4, Y: 4})
	tt.Frame()
	after := tt.Image()
	if diff := imageRegionDiff(before, after, pill.Bounds, 1280, 820); diff <= 0 {
		t.Fatalf("composer pill indicator changed %d pixels, want > 0", diff)
	}
	assertReactiveClean(t, tt)
}

func TestReplyAndThinkingTogglesUpdateLocallyWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("局部折叠")
	s := a.session
	reply := models.NewChatMessage(models.RoleAssistant, strings.Repeat("雨落在铁皮屋顶上。", 10)+"\n\n隐藏正文_UNIQUE_BODY。")
	reply.SetReasoning("先确认这一段的节奏。\n\n只留仙石和风。", 0)
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "继续写"),
		reply,
	}
	a.router.Replace("/write/" + s.Project.ID)

	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, 1280, 820)
	t.Cleanup(tt.Close)
	settlePage(tt)
	if builds != 1 {
		t.Fatalf("initial mount built the view %d times", builds)
	}
	countMarker := func() int {
		n := 0
		for _, text := range tt.Texts() {
			if strings.Contains(text, "UNIQUE_BODY") {
				n++
			}
		}
		return n
	}
	revBefore := a.rev.Peek()

	if countMarker() != 1 || !tt.HasText("展开回复") {
		t.Fatalf("collapsed reply state = %q", tt.Texts())
	}
	if err := tt.Click("展开回复"); err != nil {
		t.Fatalf("click 展开回复: %v", err)
	}
	tt.Frame()
	if !a.chatReplyOpen[reply.ID] || !tt.HasText("收起回复") || countMarker() < 2 {
		t.Fatalf("expanded reply = map %v, texts %q", a.chatReplyOpen, tt.Texts())
	}
	if a.rev.Peek() != revBefore || builds != 1 {
		t.Fatalf("expanding a reply rebuilt the page (rev %d -> %d, builds %d)", revBefore, a.rev.Peek(), builds)
	}
	if err := tt.Click("收起回复"); err != nil {
		t.Fatalf("click 收起回复: %v", err)
	}
	tt.Frame()
	if a.chatReplyOpen[reply.ID] || !tt.HasText("展开回复") || countMarker() != 1 {
		t.Fatalf("recollapsed reply = map %v, texts %q", a.chatReplyOpen, tt.Texts())
	}
	if a.rev.Peek() != revBefore || builds != 1 {
		t.Fatalf("collapsing a reply rebuilt the page (rev %d -> %d, builds %d)", revBefore, a.rev.Peek(), builds)
	}

	if tt.HasText("先确认这一段的节奏。") {
		t.Fatalf("reasoning shows while collapsed: %q", tt.Texts())
	}
	if err := tt.Click("思考过程"); err != nil {
		t.Fatalf("click 思考过程: %v", err)
	}
	tt.Frame()
	if !a.chatThinkingOpen[reply.ID] || !tt.HasText("先确认这一段的节奏。") {
		t.Fatalf("opened thinking = map %v, texts %q", a.chatThinkingOpen, tt.Texts())
	}
	if a.rev.Peek() != revBefore || builds != 1 {
		t.Fatalf("opening thinking rebuilt the page (rev %d -> %d, builds %d)", revBefore, a.rev.Peek(), builds)
	}
	if err := tt.Click("思考过程"); err != nil {
		t.Fatalf("click 思考过程 to close: %v", err)
	}
	tt.Frame()
	if a.chatThinkingOpen[reply.ID] || tt.HasText("先确认这一段的节奏。") {
		t.Fatalf("closed thinking = map %v, texts %q", a.chatThinkingOpen, tt.Texts())
	}
	if a.rev.Peek() != revBefore || builds != 1 {
		t.Fatalf("closing thinking rebuilt the page (rev %d -> %d, builds %d)", revBefore, a.rev.Peek(), builds)
	}
	assertReactiveClean(t, tt)
}

func TestStreamingSplitsContentAndReasoningRevisionsWithIncrementalTokens(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("流式增量")
	a.agentMode = true
	s := a.session
	reply := models.NewChatMessage(models.RoleAssistant, "")
	s.Payload.Messages = []models.ChatMessage{reply}
	s.Streaming = true
	s.StreamingMessageID = reply.ID
	s.AgentTask = models.AgentTaskUI{Visible: true, Status: "running", Phase: "准备上下文"}

	streamBefore := s.streamSignal().Peek()
	reasonBefore := s.reasoningStreamSignal().Peek()

	first := streamDeltaBatch{}
	first.add(streamDeltaContent, "第一段")
	first.apply(s, a, reply.ID)

	if s.streamSignal().Peek() <= streamBefore {
		t.Fatalf("content delta left streamRev at %d", s.streamSignal().Peek())
	}
	if s.reasoningStreamSignal().Peek() != reasonBefore {
		t.Fatalf("content delta bumped reasoningStreamRev %d -> %d", reasonBefore, s.reasoningStreamSignal().Peek())
	}
	if s.AgentTask.Phase != "正文撰写" {
		t.Fatalf("content phase = %q, want 正文撰写", s.AgentTask.Phase)
	}
	if s.generation.VisibleChunks != 1 || s.generation.ReasoningChunks != 0 {
		t.Fatalf("content chunks = %d/%d, want 1/0", s.generation.VisibleChunks, s.generation.ReasoningChunks)
	}
	if s.generation.CompletionTokens <= 0 || s.generation.FirstToken.IsZero() {
		t.Fatalf("generation stats did not note the content delta: %+v", s.generation)
	}

	msg := &s.Payload.Messages[0]
	bodyOnly := bufferedMessageTokens(s, msg, true)
	if bodyOnly.bodyTokens != llm.Estimate("第一段") || bodyOnly.bodyTokens <= 0 {
		t.Fatalf("streaming body tokens = %d, want %d", bodyOnly.bodyTokens, llm.Estimate("第一段"))
	}
	afterContentStream := s.streamSignal().Peek()
	afterContentReason := s.reasoningStreamSignal().Peek()

	second := streamDeltaBatch{}
	second.add(streamDeltaReasoning, "思考")
	second.apply(s, a, reply.ID)

	if s.reasoningStreamSignal().Peek() <= afterContentReason {
		t.Fatalf("reasoning delta left reasoningStreamRev at %d", s.reasoningStreamSignal().Peek())
	}
	if s.streamSignal().Peek() != afterContentStream {
		t.Fatalf("reasoning delta bumped streamRev %d -> %d", afterContentStream, s.streamSignal().Peek())
	}
	if s.AgentTask.Phase != "思考推演" {
		t.Fatalf("reasoning phase = %q, want 思考推演", s.AgentTask.Phase)
	}
	if s.generation.ReasoningChunks != 1 {
		t.Fatalf("reasoning chunks = %d, want 1", s.generation.ReasoningChunks)
	}

	withReasoning := bufferedMessageTokens(s, msg, true)
	if withReasoning.reasoningTokens != llm.Estimate("思考") || withReasoning.tokens <= bodyOnly.tokens {
		t.Fatalf("streaming tokens after reasoning = %+v, before = %+v", withReasoning, bodyOnly)
	}
	afterReasonStream := s.streamSignal().Peek()
	afterReasonReason := s.reasoningStreamSignal().Peek()

	third := streamDeltaBatch{}
	third.add(streamDeltaContent, "正文")
	third.apply(s, a, reply.ID)

	if s.streamSignal().Peek() <= afterReasonStream {
		t.Fatalf("second content delta left streamRev at %d", s.streamSignal().Peek())
	}
	if s.reasoningStreamSignal().Peek() != afterReasonReason {
		t.Fatalf("second content delta bumped reasoningStreamRev %d -> %d", afterReasonReason, s.reasoningStreamSignal().Peek())
	}

	grown := bufferedMessageTokens(s, msg, true)
	wantBody := llm.Estimate("第一段") + llm.Estimate("正文")
	if grown.bodyTokens != wantBody || grown.tokens <= withReasoning.tokens {
		t.Fatalf("incremental body tokens = %d, want %d (total %d, previous %d)", grown.bodyTokens, wantBody, grown.tokens, withReasoning.tokens)
	}
	if grown.bodyTokens == llm.Estimate("第一段正文") {
		t.Fatalf("streaming token path rescanned the accumulated body (got full estimate %d)", grown.bodyTokens)
	}

	s.flushStreamBuffers()
	if got := s.Payload.Messages[0].Content(); got != "第一段正文" {
		t.Fatalf("streamed content = %q", got)
	}
	if got := s.Payload.Messages[0].Reasoning(); got != "思考" {
		t.Fatalf("streamed reasoning = %q", got)
	}

	s.Streaming = false
	s.StreamingMessageID = ""
	s.dropStreamBuffers()
	if s.streamEstMsgID != "" || s.streamEstBodyTokens != 0 || s.streamEstReasonTokens != 0 {
		t.Fatalf("estimate state survived stream end: id=%q body=%d reasoning=%d",
			s.streamEstMsgID, s.streamEstBodyTokens, s.streamEstReasonTokens)
	}
	exact := bufferedMessageTokens(s, &s.Payload.Messages[0], false)
	if exact.bodyTokens != llm.Estimate("第一段正文") || exact.reasoningTokens != llm.Estimate("思考") {
		t.Fatalf("exact tokens after streaming = %+v", exact)
	}
}

func TestSettingsTabsUpdateBodyWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	a.router.Replace("/settings")
	settlePage(tt)

	if !tt.HasText("上下文预算") {
		t.Fatalf("initial settings body missing: %q", tt.Texts())
	}
	revBefore := a.rev.Peek()
	if err := tt.Click("外观与交互"); err != nil {
		t.Fatalf("click appearance tab: %v", err)
	}
	tt.Frame()
	if a.settingsTabState != settingsTabAppearance || a.settingsTabSignal().Peek() != settingsTabAppearance {
		t.Fatalf("appearance tab state = %d / %d", a.settingsTabState, a.settingsTabSignal().Peek())
	}
	if !tt.HasText("明暗外观") || tt.HasText("上下文预算") {
		t.Fatalf("appearance body did not replace the provider body: %q", tt.Texts())
	}
	if a.rev.Peek() != revBefore {
		t.Fatalf("switching settings tabs bumped page rev %d -> %d", revBefore, a.rev.Peek())
	}

	if err := tt.Click("关于"); err != nil {
		t.Fatalf("click about tab: %v", err)
	}
	tt.Frame()
	if a.settingsTabState != settingsTabAbout || !tt.HasText("Power by Fr33") {
		t.Fatalf("about body missing: state=%d texts=%q", a.settingsTabState, tt.Texts())
	}
	if a.rev.Peek() != revBefore {
		t.Fatalf("switching settings tabs bumped page rev %d -> %d", revBefore, a.rev.Peek())
	}
	assertReactiveClean(t, tt)
}

func TestWorldTabsUpdateSectionWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("世界页签切换")
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	a.router.Replace("/world/" + a.session.Project.ID)
	settlePage(tt)

	if !tt.HasText("从正文提取设定") {
		t.Fatalf("overview section missing: %q", tt.Texts())
	}
	revBefore := a.rev.Peek()
	if err := tt.Click("人物卡"); err != nil {
		t.Fatalf("click character tab: %v", err)
	}
	tt.Frame()
	if a.worldSection != "人物卡" || a.worldSectionSignal().Peek() != "人物卡" {
		t.Fatalf("character section = %q / %q", a.worldSection, a.worldSectionSignal().Peek())
	}
	if !tt.HasText("只带上勾选的人物。") {
		t.Fatalf("character section body missing: %q", tt.Texts())
	}
	if a.rev.Peek() != revBefore {
		t.Fatalf("switching world tabs bumped page rev %d -> %d", revBefore, a.rev.Peek())
	}

	if err := tt.Click("世界书"); err != nil {
		t.Fatalf("click worldbook tab: %v", err)
	}
	tt.Frame()
	if a.worldSection != "世界书" || !tt.HasText("常驻条目每轮带上，关键词条目在正文出现时触发。") {
		t.Fatalf("worldbook section missing: state=%q texts=%q", a.worldSection, tt.Texts())
	}
	if a.rev.Peek() != revBefore {
		t.Fatalf("switching world tabs bumped page rev %d -> %d", revBefore, a.rev.Peek())
	}
	assertReactiveClean(t, tt)
}

func TestSkillSelectionUpdatesEditorWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.settings.Skills = []models.Skill{
		{ID: "skill-a", Name: "技能甲", Content: "甲内容", Enabled: true},
		{ID: "skill-b", Name: "技能乙", Content: "乙内容", Enabled: true},
	}
	a.skillsSelected = "skill-a"
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	a.router.Replace("/materials/skills")
	settlePage(tt)

	field, ok := tt.AccessByRole(ui.RoleTextField, "技能名")
	if !ok || field.Value != "技能甲" {
		t.Fatalf("initial skill editor = %+v, %v; texts = %q", field, ok, tt.Texts())
	}
	revBefore := a.rev.Peek()
	if err := tt.Click("技能乙"); err != nil {
		t.Fatalf("click skill row: %v", err)
	}
	tt.Frame()
	if a.skillsSelected != "skill-b" || a.skillsSelectedSignal().Peek() != "skill-b" {
		t.Fatalf("skillsSelected = %q / %q", a.skillsSelected, a.skillsSelectedSignal().Peek())
	}
	field, ok = tt.AccessByRole(ui.RoleTextField, "技能名")
	if !ok || field.Value != "技能乙" {
		t.Fatalf("skill editor did not follow selection: %+v, %v", field, ok)
	}
	if a.rev.Peek() != revBefore {
		t.Fatalf("selecting a skill bumped page rev %d -> %d", revBefore, a.rev.Peek())
	}
	assertReactiveClean(t, tt)
}

func TestUniverseSelectionUpdatesEditorWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.settings.UniverseEntries = []models.UniverseEntry{
		{ID: "universe-a", Title: "资料甲", Body: "甲内容", Kind: models.UniversePreset, Enabled: true, UpdatedAt: models.Now()},
		{ID: "universe-b", Title: "资料乙", Body: "乙内容", Kind: models.UniverseWorldbook, Enabled: true, UpdatedAt: models.Now()},
	}
	a.universeSelected = "universe-a"
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	a.router.Replace("/universe")
	settlePage(tt)

	field, ok := tt.AccessByRole(ui.RoleTextField, "标题")
	if !ok || field.Value != "资料甲" {
		t.Fatalf("initial universe editor = %+v, %v; texts = %q", field, ok, tt.Texts())
	}
	revBefore := a.rev.Peek()
	if err := tt.Click("资料乙"); err != nil {
		t.Fatalf("click universe row: %v", err)
	}
	tt.Frame()
	if a.universeSelected != "universe-b" || a.universeSelectedSignal().Peek() != "universe-b" {
		t.Fatalf("universeSelected = %q / %q", a.universeSelected, a.universeSelectedSignal().Peek())
	}
	field, ok = tt.AccessByRole(ui.RoleTextField, "标题")
	if !ok || field.Value != "资料乙" {
		t.Fatalf("universe editor did not follow selection: %+v, %v", field, ok)
	}
	if a.rev.Peek() != revBefore {
		t.Fatalf("selecting an universe entry bumped page rev %d -> %d", revBefore, a.rev.Peek())
	}
	assertReactiveClean(t, tt)
}

func TestCorpusSelectionUpdatesEditorWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.settings.CorpusLibraries = []models.CorpusLibrary{{
		ID:      "corpus-lib",
		Name:    "描写库",
		Enabled: true,
		Entries: []models.CorpusEntry{
			{ID: "corpus-a", Title: "语料甲", Category: "环境", Text: "甲句", Tags: []string{}},
			{ID: "corpus-b", Title: "语料乙", Category: "动作", Text: "乙句", Tags: []string{}},
		},
	}}
	a.corpusSelected = "corpus-a"
	tt := ui.NewTester(a.View, 1280, 1400)
	t.Cleanup(tt.Close)
	a.router.Push("/materials/corpus")
	settlePage(tt)

	findField := func(value string) (ui.AccessInfo, bool) {
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleTextField && info.Value == value && info.Bounds.W > 0 && info.Bounds.H > 0 {
				return info, true
			}
		}
		return ui.AccessInfo{}, false
	}
	if _, ok := findField("语料甲"); !ok {
		t.Fatalf("initial corpus editor is missing: %q", tt.Texts())
	}
	revBefore := a.rev.Peek()
	if err := tt.Click("语料乙"); err != nil {
		t.Fatalf("click corpus row: %v", err)
	}
	tt.Frame()
	if a.corpusSelected != "corpus-b" || a.corpusSelectedSignal().Peek() != "corpus-b" {
		t.Fatalf("corpusSelected = %q / %q", a.corpusSelected, a.corpusSelectedSignal().Peek())
	}
	if _, ok := findField("语料乙"); !ok {
		t.Fatalf("corpus editor did not follow selection: %q", tt.Texts())
	}
	if a.rev.Peek() != revBefore {
		t.Fatalf("selecting a corpus entry bumped page rev %d -> %d", revBefore, a.rev.Peek())
	}
	assertReactiveClean(t, tt)
}

func assertWorldIndexNotRemade(t *testing.T, tt *ui.Tester, from int) {
	t.Helper()
	for _, r := range remakesSince(tt, from) {
		if strings.Contains(r.At, "world_sections.go:") {
			t.Fatalf("entity selection remade the world index list at %s", r.At)
		}
	}
}

func TestWorldCharacterSelectionUpdatesDetailWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("人物选择")
	a.session.Payload.World.Characters = []models.CharacterCard{
		models.NewCharacterCard("人物甲"),
		models.NewCharacterCard("人物乙"),
	}
	a.worldSection = "人物卡"
	a.worldCharacter = 0
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	a.router.Replace("/world/" + a.session.Project.ID)
	settlePage(tt)

	field, ok := tt.AccessByRole(ui.RoleTextField, "姓名")
	if !ok || field.Value != "人物甲" {
		t.Fatalf("initial character editor = %+v, %v; texts = %q", field, ok, tt.Texts())
	}
	revBefore := a.rev.Peek()
	from := len(tt.Remakes())
	if err := tt.Click("人物乙"); err != nil {
		t.Fatalf("click character row: %v", err)
	}
	tt.Frame()
	if a.worldCharacter != 1 || a.worldCharacterSignal().Peek() != 1 {
		t.Fatalf("worldCharacter = %d / %d", a.worldCharacter, a.worldCharacterSignal().Peek())
	}
	field, ok = tt.AccessByRole(ui.RoleTextField, "姓名")
	if !ok || field.Value != "人物乙" {
		t.Fatalf("character editor did not follow selection: %+v, %v; texts = %q", field, ok, tt.Texts())
	}
	if old, ok := tt.AccessByRole(ui.RoleButton, "人物甲"); !ok || old.Selected {
		t.Fatalf("previous character row stayed selected: %+v, %v", old, ok)
	}
	if cur, ok := tt.AccessByRole(ui.RoleButton, "人物乙"); !ok || !cur.Selected {
		t.Fatalf("selected character row did not highlight: %+v, %v", cur, ok)
	}
	if a.rev.Peek() != revBefore {
		t.Fatalf("selecting a character bumped page rev %d -> %d", revBefore, a.rev.Peek())
	}
	assertWorldIndexNotRemade(t, tt, from)
	assertReactiveClean(t, tt)
}

func TestWorldEventSelectionUpdatesDetailWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("事件选择")
	a.session.Payload.World.Events = []models.EventCard{
		models.NewEventCard("事件甲"),
		models.NewEventCard("事件乙"),
	}
	a.worldSection = "事件卡"
	a.worldEvent = 0
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	a.router.Replace("/world/" + a.session.Project.ID)
	settlePage(tt)

	field, ok := tt.AccessByRole(ui.RoleTextField, "标题")
	if !ok || field.Value != "事件甲" {
		t.Fatalf("initial event editor = %+v, %v; texts = %q", field, ok, tt.Texts())
	}
	revBefore := a.rev.Peek()
	from := len(tt.Remakes())
	if err := tt.Click("事件乙"); err != nil {
		t.Fatalf("click event row: %v", err)
	}
	tt.Frame()
	if a.worldEvent != 1 || a.worldEventSignal().Peek() != 1 {
		t.Fatalf("worldEvent = %d / %d", a.worldEvent, a.worldEventSignal().Peek())
	}
	field, ok = tt.AccessByRole(ui.RoleTextField, "标题")
	if !ok || field.Value != "事件乙" {
		t.Fatalf("event editor did not follow selection: %+v, %v; texts = %q", field, ok, tt.Texts())
	}
	if old, ok := tt.AccessByRole(ui.RoleButton, "事件甲"); !ok || old.Selected {
		t.Fatalf("previous event row stayed selected: %+v, %v", old, ok)
	}
	if cur, ok := tt.AccessByRole(ui.RoleButton, "事件乙"); !ok || !cur.Selected {
		t.Fatalf("selected event row did not highlight: %+v, %v", cur, ok)
	}
	if a.rev.Peek() != revBefore {
		t.Fatalf("selecting an event bumped page rev %d -> %d", revBefore, a.rev.Peek())
	}
	assertWorldIndexNotRemade(t, tt, from)
	assertReactiveClean(t, tt)
}

func TestWorldBookSelectionUpdatesDetailWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("世界书选择")
	a.session.Payload.World.WorldbookEntries = []models.WorldbookEntry{
		{ID: "worldbook-a", Title: "条目甲", Body: "甲内容", Enabled: true, UpdatedAt: models.Now()},
		{ID: "worldbook-b", Title: "条目乙", Body: "乙内容", Enabled: true, UpdatedAt: models.Now()},
	}
	a.worldSection = "世界书"
	a.worldWorldbook = 0
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	a.router.Replace("/world/" + a.session.Project.ID)
	settlePage(tt)

	field, ok := tt.AccessByRole(ui.RoleTextField, "标题")
	if !ok || field.Value != "条目甲" {
		t.Fatalf("initial worldbook editor = %+v, %v; texts = %q", field, ok, tt.Texts())
	}
	revBefore := a.rev.Peek()
	from := len(tt.Remakes())
	if err := tt.Click("条目乙"); err != nil {
		t.Fatalf("click worldbook row: %v", err)
	}
	tt.Frame()
	if a.worldWorldbook != 1 || a.worldWorldbookSignal().Peek() != 1 {
		t.Fatalf("worldWorldbook = %d / %d", a.worldWorldbook, a.worldWorldbookSignal().Peek())
	}
	field, ok = tt.AccessByRole(ui.RoleTextField, "标题")
	if !ok || field.Value != "条目乙" {
		t.Fatalf("worldbook editor did not follow selection: %+v, %v; texts = %q", field, ok, tt.Texts())
	}
	if old, ok := tt.AccessByRole(ui.RoleButton, "条目甲"); !ok || old.Selected {
		t.Fatalf("previous worldbook row stayed selected: %+v, %v", old, ok)
	}
	if cur, ok := tt.AccessByRole(ui.RoleButton, "条目乙"); !ok || !cur.Selected {
		t.Fatalf("selected worldbook row did not highlight: %+v, %v", cur, ok)
	}
	if a.rev.Peek() != revBefore {
		t.Fatalf("selecting a worldbook entry bumped page rev %d -> %d", revBefore, a.rev.Peek())
	}
	assertWorldIndexNotRemade(t, tt, from)
	assertReactiveClean(t, tt)
}

func TestPromptReviewSelectionUpdatesDetailWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("回看切换")
	s := a.session
	first := models.RequestSnapshot{
		ID: "snap-a", CreatedAt: models.Now(), ModelID: "model-a",
		Messages:             []models.LLMMessage{{Role: "user", Content: "第一条提示"}},
		EstimatedInputTokens: 100, InputBudgetTokens: 30000,
	}
	second := models.RequestSnapshot{
		ID: "snap-b", CreatedAt: models.Now(), ModelID: "model-b",
		Messages:             []models.LLMMessage{{Role: "user", Content: "第二条提示"}},
		EstimatedInputTokens: 200, InputBudgetTokens: 30000,
	}
	s.Payload.RequestSnapshots = []models.RequestSnapshot{first, second}
	a.router.Replace("/prompts/" + s.Project.ID)
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	settlePage(tt)

	if !tt.HasText("第一条提示") || tt.HasText("第二条提示") {
		t.Fatalf("initial prompt detail = %q", tt.Texts())
	}
	firstLabel := first.CreatedAt.Format("01-02 15:04") + " " + first.ModelID
	secondLabel := second.CreatedAt.Format("01-02 15:04") + " " + second.ModelID
	revBefore := a.rev.Peek()
	if err := tt.Click(secondLabel); err != nil {
		t.Fatalf("click snapshot row: %v", err)
	}
	tt.Frame()
	if a.selectedPrompt != 1 || a.selectedPromptSignal().Peek() != 1 {
		t.Fatalf("selectedPrompt = %d / %d", a.selectedPrompt, a.selectedPromptSignal().Peek())
	}
	if !tt.HasText("第二条提示") || tt.HasText("第一条提示") {
		t.Fatalf("prompt detail did not follow selection: %q", tt.Texts())
	}
	if old, ok := tt.AccessByRole(ui.RoleButton, firstLabel); !ok || old.Selected {
		t.Fatalf("previous snapshot row stayed selected: %+v, %v", old, ok)
	}
	if cur, ok := tt.AccessByRole(ui.RoleButton, secondLabel); !ok || !cur.Selected {
		t.Fatalf("selected snapshot row did not highlight: %+v, %v", cur, ok)
	}
	if a.rev.Peek() != revBefore {
		t.Fatalf("selecting a snapshot bumped page rev %d -> %d", revBefore, a.rev.Peek())
	}
	assertReactiveClean(t, tt)
}

func TestAgentSelectionUpdatesEditorAndBindingsWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.settings.Agents = []models.AgentProfile{
		{ID: "agent-a", Name: "Agent 甲", Role: "甲角色", SystemPrompt: "甲提示", ModelRole: "writing", Enabled: true},
		{ID: "agent-b", Name: "Agent 乙", Role: "乙角色", SystemPrompt: "乙提示", ModelRole: "writing", Enabled: true},
	}
	a.settings.SkillProfiles = []models.SkillProfile{{
		ID: "skill-a", Name: "共享技能", Prompt: "共享提示", Enabled: true, BoundAgentIDs: []string{"agent-a"},
	}}
	a.activeAgentID = "agent-a"
	a.settingsTabState = settingsTabWriting
	a.router.Replace("/settings")
	tt := ui.NewTester(a.View, 1280, 2200)
	t.Cleanup(tt.Close)
	settlePage(tt)

	field, ok := tt.AccessByRole(ui.RoleTextField, "Agent 名称")
	if !ok || field.Value != "Agent 甲" {
		t.Fatalf("initial agent editor = %+v, %v; texts = %q", field, ok, tt.Texts())
	}
	if !tt.HasExactText("已绑定当前") {
		t.Fatalf("initial skill binding state missing: %q", tt.Texts())
	}
	revBefore := a.rev.Peek()
	if err := tt.Click("Agent 乙"); err != nil {
		t.Fatalf("click agent tab: %v", err)
	}
	tt.Frame()
	if a.activeAgentID != "agent-b" || a.activeAgentSignal().Peek() != "agent-b" {
		t.Fatalf("activeAgentID = %q / %q", a.activeAgentID, a.activeAgentSignal().Peek())
	}
	field, ok = tt.AccessByRole(ui.RoleTextField, "Agent 名称")
	if !ok || field.Value != "Agent 乙" {
		t.Fatalf("agent editor did not follow selection: %+v, %v; texts = %q", field, ok, tt.Texts())
	}
	role, ok := tt.AccessByRole(ui.RoleTextField, "角色定位")
	if !ok || role.Value != "乙角色" {
		t.Fatalf("agent role did not follow selection: %+v, %v; texts = %q", role, ok, tt.Texts())
	}
	if tt.HasExactText("已绑定当前") || !tt.HasExactText("绑定当前") {
		t.Fatalf("skill bindings did not follow selection: %q", tt.Texts())
	}
	if old, ok := tt.AccessByRole(ui.RoleTab, "Agent 甲"); !ok || old.Selected {
		t.Fatalf("previous agent tab stayed selected: %+v, %v", old, ok)
	}
	if cur, ok := tt.AccessByRole(ui.RoleTab, "Agent 乙"); !ok || !cur.Selected {
		t.Fatalf("selected agent tab did not highlight: %+v, %v", cur, ok)
	}
	if a.rev.Peek() != revBefore {
		t.Fatalf("selecting an agent bumped page rev %d -> %d", revBefore, a.rev.Peek())
	}
	assertReactiveClean(t, tt)
}

func TestArchiveProjectSelectionUpdatesTargetWithoutPageRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("归档书")
	firstID := a.session.Project.ID
	a.NewProject("归档书")
	secondID := a.session.Project.ID
	a.settingsTabState = settingsTabArchive
	a.router.Replace("/settings")
	tt := ui.NewTester(a.View, 1280, 900)
	t.Cleanup(tt.Close)
	settlePage(tt)

	projects := a.visibleProjects(false)
	if len(projects) != 2 {
		t.Fatalf("archive projects = %d, want 2", len(projects))
	}
	labels := make(map[string]string, len(projects))
	for i, project := range projects {
		labels[project.ID] = fmt.Sprintf("归档书（%d）", i+1)
	}
	initialID := a.archiveProjectID
	initialTitle, targetTitle, targetID := "", "", ""
	for _, project := range projects {
		if project.ID == initialID {
			initialTitle = labels[project.ID]
		} else {
			targetTitle = labels[project.ID]
			targetID = project.ID
		}
	}
	if initialTitle == "" || targetTitle == "" {
		t.Fatalf("initialID = %q, projects = %+v", initialID, projects)
	}
	if targetID != firstID && targetID != secondID {
		t.Fatalf("targetID = %q, want one of %q / %q", targetID, firstID, secondID)
	}
	revBefore := a.rev.Peek()
	if err := tt.Click(initialTitle); err != nil {
		t.Fatalf("open archive project selector: %v", err)
	}
	settlePage(tt)
	if err := tt.Click(targetTitle); err != nil {
		t.Fatalf("select archive project %q: %v", targetTitle, err)
	}
	settlePage(tt)

	got, ok := a.archiveProject(projects)
	if !ok || got.ID != targetID {
		t.Fatalf("active archive target = %+v, %v; want %q", got, ok, targetID)
	}
	if a.archiveProjectID != targetID || a.archiveProjectSignal().Peek() != targetID {
		t.Fatalf("archiveProjectID = %q / %q, want %q", a.archiveProjectID, a.archiveProjectSignal().Peek(), targetID)
	}
	if !tt.HasText(targetTitle) {
		t.Fatalf("archive selector did not update: %q", tt.Texts())
	}
	if a.rev.Peek() != revBefore {
		t.Fatalf("selecting an archive project bumped page rev %d -> %d", revBefore, a.rev.Peek())
	}
	assertReactiveClean(t, tt)
}
