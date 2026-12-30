package app

import (
	"image"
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

func openHygieneRoute(t *testing.T, a *App, route string) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	a.router.Replace(route)
	settlePage(tt)
	return tt
}

func clickWithoutPageRebuild(t *testing.T, tt *ui.Tester, a *App, label string) {
	t.Helper()
	revBefore := a.rev.Peek()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
	tt.Frame()
	if got := a.rev.Peek(); got != revBefore {
		t.Fatalf("clicking %q bumped page rev %d -> %d", label, revBefore, got)
	}
}

func assertTextFieldValue(t *testing.T, tt *ui.Tester, label, want string) {
	t.Helper()
	field, ok := tt.AccessByRole(ui.RoleTextField, label)
	if !ok {
		t.Fatalf("text field %q not found; texts = %q", label, tt.Texts())
	}
	if field.Value != want {
		t.Fatalf("text field %q = %q, want %q; texts = %q", label, field.Value, want, tt.Texts())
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
	sites := map[string]bool{}
	for _, r := range remakesAfter(t, tt, "main-content invalidation", invalidate) {
		// Nested boundaries are recreated by the main-content rebuild; only
		// top-level boundaries are the regions main content itself remade.
		if r.Inside != "" {
			continue
		}
		sites[r.At] = true
	}
	if len(sites) == 0 {
		t.Fatal("main-content invalidation remade no main-content regions")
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

func mountTrackedView(t *testing.T, a *App, width, height float32) (*ui.Tester, func() int) {
	t.Helper()
	builds := 0
	tt := ui.NewTester(func() {
		builds++
		a.View()
	}, width, height)
	t.Cleanup(tt.Close)
	return tt, func() int { return builds }
}

func remakesAfter(t *testing.T, tt *ui.Tester, what string, trigger func()) []ui.Remake {
	t.Helper()
	from := len(tt.Remakes())
	trigger()
	tt.Frame()
	remakes := remakesSince(tt, from)
	if len(remakes) == 0 {
		t.Fatalf("%s remade no regions", what)
	}
	return remakes
}

func recordRemakeSites(t *testing.T, tt *ui.Tester, sites map[string]bool, what string, trigger func()) {
	t.Helper()
	for _, r := range remakesAfter(t, tt, what, trigger) {
		sites[r.At] = true
	}
}

func assertNoProtectedRemakes(t *testing.T, remakes []ui.Remake, protected map[string]bool, what string) {
	t.Helper()
	for _, r := range remakes {
		if protected[r.At] {
			t.Fatalf("%s remade shell/main content at %s", what, r.At)
		}
	}
}

func assertNoRemakesSince(t *testing.T, tt *ui.Tester, from int, what string) {
	t.Helper()
	if remakes := remakesSince(tt, from); len(remakes) != 0 {
		t.Fatalf("%s remade %v", what, remakeLocations(remakes))
	}
}

func requireSliders(t *testing.T, tt *ui.Tester, want int) []ui.AccessInfo {
	t.Helper()
	sliders := visibleSliders(tt)
	if len(sliders) != want {
		t.Fatalf("visible sliders = %d, want %d: %+v", len(sliders), want, sliders)
	}
	return sliders
}

func assertNoPageRebuild(t *testing.T, a *App, builds func() int, revBefore uint64, buildsBefore int, what string) {
	t.Helper()
	if a.rev.Peek() != revBefore || builds() != buildsBefore {
		t.Fatalf("%s rebuilt the page (rev %d -> %d, builds %d -> %d)",
			what, revBefore, a.rev.Peek(), buildsBefore, builds())
	}
}

func TestViewScreensAreReactivelyClean(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("反应式书稿")
	s := a.session
	s.Body.Set("第一章 夜航\n雨落在铁皮屋顶上。")
	s.Sync(a)
	a.SaveAll()
	a.router.Replace("/library")

	tt, builds := mountTrackedView(t, a, 1280, 820)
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
		if builds() != 1 {
			t.Fatalf("navigating to %s rebuilt the view %d times", step.label, builds())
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
	if builds() != 1 {
		t.Fatalf("switching settings tab rebuilt the view %d times", builds())
	}
	assertReactiveClean(t, tt)
}

func TestToastAndDialogsDoNotRebuildShell(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("隔离测试")
	a.session.Body.Set("第一章\n正文。")
	a.session.Sync(a)
	a.SaveAll()
	a.router.Replace("/settings")

	tt, builds := mountTrackedView(t, a, 1280, 820)
	tt.Frame()

	// Learn the remake call sites of the shell and page regions so transient
	// updates can be checked against them without depending on source line
	// numbers.
	protected := map[string]bool{}
	recordRemakeSites(t, tt, protected, "sidebar invalidation", a.invalidateSidebar)
	recordRemakeSites(t, tt, protected, "main-content invalidation", a.Invalidate)
	assertReactiveClean(t, tt)

	// A toast lives in the native toast layer: showing and dismissing it must
	// not remake any shell or page region.
	from := len(tt.Remakes())
	a.Toast("隔离提示")
	tt.Frame()
	assertNoRemakesSince(t, tt, from, "showing a toast")
	if !tt.HasText("隔离提示") {
		t.Fatalf("toast text is missing: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)

	from = len(tt.Remakes())
	if err := tt.Click("关闭提示"); err != nil {
		t.Fatalf("dismiss toast: %v", err)
	}
	tt.Frame()
	assertNoRemakesSince(t, tt, from, "dismissing a toast")
	if tt.HasText("隔离提示") {
		t.Fatalf("toast stayed visible: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)

	// Command palette: the layer opens and closes without touching the page,
	// sidebar, window bar or toast stack.
	from = len(tt.Remakes())
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !a.palette.open.Peek() || !tt.HasText("打开宇宙") {
		t.Fatalf("command palette did not open: %q", tt.Texts())
	}
	opened := remakesSince(tt, from)
	if len(opened) == 0 {
		t.Fatal("opening the command palette made no elements")
	}
	assertNoProtectedRemakes(t, opened, protected, "opening the command palette")
	assertReactiveClean(t, tt)

	from = len(tt.Remakes())
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.palette.open.Peek() {
		t.Fatal("command palette stayed open after Escape")
	}
	assertNoProtectedRemakes(t, remakesSince(tt, from), protected, "closing the command palette")
	assertReactiveClean(t, tt)

	// A modal confirmation opened from background work also stays in its own
	// layer.
	from = len(tt.Remakes())
	a.confirm.ask("隔离确认", "不会重建页面。", false, nil)
	tt.Frame()
	if !a.confirm.open.Peek() || !tt.HasText("隔离确认") {
		t.Fatalf("confirmation did not open: %q", tt.Texts())
	}
	assertNoProtectedRemakes(t, remakesSince(tt, from), protected, "opening the confirmation")
	assertReactiveClean(t, tt)

	from = len(tt.Remakes())
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.confirm.open.Peek() {
		t.Fatal("confirmation stayed open after Escape")
	}
	assertNoProtectedRemakes(t, remakesSince(tt, from), protected, "closing the confirmation")
	assertReactiveClean(t, tt)

	// The in-window file picker owns its own dynamic view.
	from = len(tt.Remakes())
	a.fileDialog.openInWindowFileDialog("隔离文件", "save", t.TempDir(), "note.txt", []string{"txt"}, nil)
	tt.Frame()
	if !a.fileDialog.open.Peek() || !tt.HasText("隔离文件") {
		t.Fatalf("file picker did not open: %q", tt.Texts())
	}
	assertNoProtectedRemakes(t, remakesSince(tt, from), protected, "opening the file picker")
	assertReactiveClean(t, tt)

	from = len(tt.Remakes())
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.fileDialog.open.Peek() {
		t.Fatal("file picker stayed open after Escape")
	}
	assertNoProtectedRemakes(t, remakesSince(tt, from), protected, "closing the file picker")
	assertReactiveClean(t, tt)

	if builds() != 1 {
		t.Fatalf("transient updates rebuilt the view %d times", builds())
	}
}

func TestThemeSwitchRestylesInPlace(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("主题切换")
	a.SaveAll()
	a.router.Replace("/settings")

	tt, builds := mountTrackedView(t, a, 1280, 820)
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
	assertNoRemakesSince(t, tt, before, "switching to light")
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
	assertNoRemakesSince(t, tt, before, "switching to dark")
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
	assertNoRemakesSince(t, tt, before, "switching back to system")
	if builds() != 1 {
		t.Fatalf("theme switch rebuilt the view %d times", builds())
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
	if builds() != 1 {
		t.Fatalf("switching theme family rebuilt the view %d times", builds())
	}
	for _, r := range remakesSince(tt, from) {
		if !strings.Contains(r.At, "settings.go:") {
			t.Fatalf("switching theme family remade an unrelated region at %s", r.At)
		}
	}
	assertReactiveClean(t, tt)
}
