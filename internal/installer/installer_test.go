package installer

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/install"
	"frthink/internal/version"
)

// recordingHost records what the wizard asked the machine to do.
type recordingHost struct {
	files  map[string]string
	links  []install.Shortcut
	values []install.Value
	fail   bool
}

func newRecordingHost() *recordingHost {
	return &recordingHost{files: map[string]string{}}
}

func (*recordingHost) MkdirAll(string) error { return nil }

func (h *recordingHost) WriteFile(path string, data []byte) error {
	if h.fail {
		return errors.New("磁盘已满")
	}
	h.files[path] = string(data)
	return nil
}

func (h *recordingHost) Exists(path string) bool { return h.files[path] != "" }

func (h *recordingHost) CreateShortcut(spec install.Shortcut) error {
	h.links = append(h.links, spec)
	return nil
}

func (h *recordingHost) WriteRegistry(_ string, values []install.Value) error {
	h.values = append(h.values, values...)
	return nil
}

func newWizard(host *recordingHost) *Installer {
	// Use the shipping version so previews and assertions never show a fabricated number.
	wizard := New(version.AppName, version.Version, version.Publisher, version.Executable, []byte("MZ"),
		`C:\Users\tester\Programs\`+version.AppName)
	wizard.Host = host
	wizard.StartMenuDir = `C:\Users\tester\Start Menu\Programs`
	wizard.DesktopDir = `C:\Users\tester\Desktop`
	wizard.CreateShortcut = true
	wizard.Launch = func(string) error { return nil }
	wizard.Minimize = func() {}
	wizard.ToggleMaximize = func() {}
	wizard.IsMaximized = func() bool { return false }
	return wizard
}

func assertReactiveClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
	if s := tt.StaticEffects(); len(s) > 0 {
		t.Fatalf("static effects: %v", s)
	}
}

func newWizardTester(t *testing.T, wizard *Installer) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(wizard.View, WindowWidth, WindowHeight)
	t.Cleanup(tt.Close)
	tt.Frame()
	assertReactiveClean(t, tt)
	return tt
}

func clickButton(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
}

func startWizard(t *testing.T, tt *ui.Tester, wizard *Installer) {
	t.Helper()
	clickButton(t, tt, "安装")
	waitForFinish(t, tt, wizard)
}

// waitForFinish pumps frames until the wizard leaves the running step.
func waitForFinish(t *testing.T, tt *ui.Tester, wizard *Installer) {
	t.Helper()
	// The install reports from a goroutine, so a tight frame loop can outrun it.
	// Yield once per frame for up to 500 ms.
	for range 500 {
		tt.Frame()
		if wizard.Status != StatusRunning {
			assertReactiveClean(t, tt)
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("wizard stayed in the running step: %q", tt.Texts())
}

func TestWizardInstallsThroughItsSteps(t *testing.T) {
	host := newRecordingHost()
	wizard := newWizard(host)
	tt := newWizardTester(t, wizard)

	if !tt.HasText("安装位置") || !tt.HasText("安装") {
		t.Fatalf("welcome step = %q", tt.Texts())
	}
	startWizard(t, tt, wizard)

	if wizard.Status != StatusDone {
		t.Fatalf("status = %v, err = %q", wizard.Status, wizard.Err)
	}
	if len(host.files) != 2 {
		t.Fatalf("files = %v", host.files)
	}
	if len(host.links) != 2 {
		t.Fatalf("links = %+v", host.links)
	}
	for _, link := range host.links {
		if !strings.HasSuffix(link.Path, version.AppName+".lnk") {
			t.Fatalf("link path = %q", link.Path)
		}
		if link.WorkingDir != wizard.TargetDir {
			t.Fatalf("link working directory = %q, want %q", link.WorkingDir, wizard.TargetDir)
		}
	}
	if len(host.values) == 0 {
		t.Fatal("no uninstall values written")
	}
	if !tt.HasText("安装完成。") {
		t.Fatalf("done step = %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleStatus, "安装完成"); !ok {
		t.Fatalf("done badge missing: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}

func TestWizardReportsFailureAndRetries(t *testing.T) {
	host := newRecordingHost()
	host.fail = true
	wizard := newWizard(host)
	tt := newWizardTester(t, wizard)
	startWizard(t, tt, wizard)

	if wizard.Status != StatusFailed {
		t.Fatalf("status = %v", wizard.Status)
	}
	if !strings.Contains(wizard.Err, "写入程序失败") {
		t.Fatalf("err = %q", wizard.Err)
	}
	if !tt.HasText("重试") || !tt.HasText("返回") {
		t.Fatalf("failed step = %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleStatus, "安装失败"); !ok {
		t.Fatalf("failed badge missing: %q", tt.Texts())
	}
	if !tt.HasText("写入程序失败") || !tt.HasText("返回可修改安装位置后重试") {
		t.Fatalf("failed callout missing title or recovery hint: %q", tt.Texts())
	}

	host.fail = false
	clickButton(t, tt, "重试")
	waitForFinish(t, tt, wizard)
	if wizard.Status != StatusDone {
		t.Fatalf("retry status = %v, err = %q", wizard.Status, wizard.Err)
	}
	assertReactiveClean(t, tt)
}

func TestWizardRefusesAnEmptyPayload(t *testing.T) {
	wizard := New("Frthink Desktop", "0.1.3", "Frthink", "Frthink.exe", nil, `C:\Users\tester\Programs\Frthink`)
	wizard.Host = newRecordingHost()
	wizard.CreateShortcut = false
	tt := newWizardTester(t, wizard)
	startWizard(t, tt, wizard)

	if wizard.Status != StatusFailed || !strings.Contains(wizard.Err, "安装包不完整") {
		t.Fatalf("status = %v, err = %q", wizard.Status, wizard.Err)
	}
	assertReactiveClean(t, tt)
}

func TestWizardRestoresTheDefaultLocation(t *testing.T) {
	wizard := newWizard(newRecordingHost())
	wizard.TargetDir = `D:\somewhere else`
	tt := newWizardTester(t, wizard)
	clickButton(t, tt, "恢复默认位置")
	tt.Frame()
	if wizard.TargetDir != wizard.DefaultDir {
		t.Fatalf("target = %q, want %q", wizard.TargetDir, wizard.DefaultDir)
	}
	assertReactiveClean(t, tt)
}

func TestCancellingReturnsToTheWelcomeStep(t *testing.T) {
	host := newRecordingHost()
	wizard := newWizard(host)
	wizard.Host = &blockingHost{recordingHost: host}
	tt := newWizardTester(t, wizard)
	clickButton(t, tt, "安装")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleStatus, "正在安装"); !ok {
		t.Fatalf("running badge missing: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleProgress, "安装进度"); !ok {
		t.Fatalf("running progress readout missing: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleProgress, "当前安装步骤"); !ok {
		t.Fatalf("active step spinner missing: %q", tt.Texts())
	}
	for _, phase := range []string{"准备安装目录", "写入程序文件", "创建快捷方式", "登记卸载信息"} {
		if !tt.HasText(phase) {
			t.Fatalf("running stepper missing phase %q: %q", phase, tt.Texts())
		}
	}
	if !tt.HasText("进行中") || !tt.HasText("等待中") || tt.HasText("已完成") {
		t.Fatalf("running stepper state labels = %q", tt.Texts())
	}
	clickButton(t, tt, "取消安装")
	tt.Frame()
	if wizard.Status != StatusWelcome {
		t.Fatalf("status = %v", wizard.Status)
	}
	assertReactiveClean(t, tt)
}

func TestRunningStepDrawsStepperNodesAndProgress(t *testing.T) {
	wizard := newWizard(newRecordingHost())
	wizard.Status = StatusRunning
	wizard.Phase = install.PhaseWrite
	wizard.Progress = 0.5
	tt := newWizardTester(t, wizard)

	if _, ok := tt.AccessByRole(ui.RoleStatus, "正在安装"); !ok {
		t.Fatalf("running badge missing: %q", tt.Texts())
	}
	if !tt.HasText("阶段 2/4") || !tt.HasText("50%") {
		t.Fatalf("running header or progress missing: %q", tt.Texts())
	}
	for _, want := range []string{"准备安装目录", "写入程序文件", "创建快捷方式", "登记卸载信息", "已完成", "进行中", "等待中"} {
		if !tt.HasText(want) {
			t.Fatalf("stepper missing %q: %q", want, tt.Texts())
		}
	}
	img := tt.Image()
	if got := countColor(img, asRGBA(design.Light().Success)); got < 80 {
		t.Fatalf("completed node covers %d success pixels, want at least 80", got)
	}
	if got := countColor(img, asRGBA(design.Light().Accent)); got < 40 {
		t.Fatalf("active node and progress fill cover %d accent pixels, want at least 40", got)
	}
	assertReactiveClean(t, tt)
}

// blockingHost never finishes a write, so a run stays in the installing step
// until it is canceled.
type blockingHost struct{ *recordingHost }

func (h *blockingHost) WriteFile(string, []byte) error {
	select {}
}

func TestBrowseOpensNonEmptyDirPicker(t *testing.T) {
	parent := t.TempDir()
	child := filepath.Join(parent, "Frthink") // does not exist yet
	wizard := New("Frthink", "0.5.46", "Frthink", "Frthink.exe", []byte("app"), child)
	tt := newWizardTester(t, wizard)
	clickButton(t, tt, "浏览…")
	tt.Frame()
	if !wizard.pickerOpen {
		t.Fatal("expected picker modal to open")
	}
	info, ok := tt.AccessNamed("选择此文件夹")
	if !ok || info.Bounds.H <= 0 || info.Bounds.W <= 0 {
		t.Fatalf("picker collapsed inside modal: %+v (ok=%v)", info, ok)
	}
	clickButton(t, tt, "选择此文件夹")
	tt.Frame()
	if wizard.pickerOpen {
		t.Fatal("expected picker modal to close after confirm")
	}
	if wizard.TargetDir != child {
		t.Fatalf("expected TargetDir %q, got %q", child, wizard.TargetDir)
	}
	if _, err := os.Stat(child); err != nil {
		t.Fatalf("expected auto-created app folder %q: %v", child, err)
	}
	// Closing without installing cleans up the empty auto-created folder.
	wizard.requestClose()
	if _, err := os.Stat(child); !os.IsNotExist(err) {
		t.Fatalf("expected empty auto-created folder %q to be removed on cancel, err=%v", child, err)
	}
	assertReactiveClean(t, tt)
}

func TestSilentInstallFinishesWithoutWindow(t *testing.T) {
	host := newRecordingHost()
	wizard := newWizard(host)
	launched := ""
	wizard.Launch = func(path string) error {
		launched = path
		return nil
	}
	wizard.RunSilent()
	if wizard.Status != StatusDone {
		t.Fatalf("status = %v, err = %q", wizard.Status, wizard.Err)
	}
	if len(host.files) != 2 {
		t.Fatalf("files = %v", host.files)
	}
	if wizard.StartWhenDone && wizard.Launch != nil {
		if err := wizard.Launch(wizard.InstalledPath()); err != nil {
			t.Fatal(err)
		}
	}
	if launched != `C:\Users\tester\Programs\`+version.AppName+`\`+version.Executable {
		t.Fatalf("launched = %q", launched)
	}
}

func TestSilentInstallReportsFailure(t *testing.T) {
	host := newRecordingHost()
	host.fail = true
	wizard := newWizard(host)
	wizard.RunSilent()
	if wizard.Status != StatusFailed || wizard.Err == "" {
		t.Fatalf("status = %v, err = %q", wizard.Status, wizard.Err)
	}
}

func TestWizardStartsInstalledAppBeforeClosing(t *testing.T) {
	host := newRecordingHost()
	wizard := newWizard(host)
	closed := false
	launched := ""
	wizard.Close = func() { closed = true }
	wizard.Launch = func(path string) error {
		if closed {
			t.Fatal("installer closed before starting the installed app")
		}
		launched = path
		return nil
	}
	tt := newWizardTester(t, wizard)
	startWizard(t, tt, wizard)
	clickButton(t, tt, "完成并启动")
	tt.Frame()
	if launched != wizard.InstalledPath() {
		t.Fatalf("launched = %q, want %q", launched, wizard.InstalledPath())
	}
	if !closed {
		t.Fatal("installer stayed open after launching")
	}
	assertReactiveClean(t, tt)
}

func TestWizardHonoursLaunchToggleAndFitsCompactWindow(t *testing.T) {
	host := newRecordingHost()
	wizard := newWizard(host)
	closed := false
	launched := ""
	wizard.Close = func() { closed = true }
	wizard.Launch = func(path string) error {
		launched = path
		return nil
	}
	tt := newWizardTester(t, wizard)

	if !tt.HasText("创建桌面和开始菜单快捷方式") || !tt.HasText("安装完成后启动 "+version.AppName) {
		t.Fatalf("welcome options missing: %q", tt.Texts())
	}
	for _, label := range []string{"最小化", "最大化", "关闭", "退出安装", "安装"} {
		info, ok := tt.AccessNamed(label)
		if !ok || info.Bounds.H <= 0 || info.Bounds.Y+info.Bounds.H > WindowHeight {
			t.Fatalf("%s out of the compact window: %+v (ok=%v)", label, info, ok)
		}
	}
	title, ok := tt.AccessNamed(version.AppName + " " + version.Version)
	if !ok || title.Bounds.Y < 40 {
		t.Fatalf("page content overlaps the title bar: %+v (ok=%v)", title, ok)
	}
	clickButton(t, tt, "安装完成后启动 "+version.AppName)
	tt.Frame()
	if wizard.StartWhenDone {
		t.Fatal("launch toggle did not turn off")
	}
	assertReactiveClean(t, tt)

	startWizard(t, tt, wizard)
	clickButton(t, tt, "完成")
	tt.Frame()
	if launched != "" {
		t.Fatalf("launched %q while the toggle was off", launched)
	}
	if !closed {
		t.Fatal("installer did not close after 完成")
	}
	assertReactiveClean(t, tt)
}

func TestWizardLaunchFailureStaysOpenAndRetries(t *testing.T) {
	host := newRecordingHost()
	wizard := newWizard(host)
	closed := false
	fail := true
	launched := ""
	wizard.Close = func() { closed = true }
	wizard.Launch = func(path string) error {
		if fail {
			return errors.New("未找到程序")
		}
		launched = path
		return nil
	}
	tt := newWizardTester(t, wizard)
	startWizard(t, tt, wizard)
	clickButton(t, tt, "完成并启动")
	tt.Frame()
	if closed || !tt.HasText("启动失败：未找到程序") || !tt.HasText("重试启动") || !tt.HasText("关闭") {
		t.Fatalf("launch failure state = closed:%v texts:%q", closed, tt.Texts())
	}
	assertReactiveClean(t, tt)
	fail = false
	clickButton(t, tt, "重试启动")
	tt.Frame()
	if launched != wizard.InstalledPath() || !closed {
		t.Fatalf("retry launched=%q closed=%v", launched, closed)
	}
	assertReactiveClean(t, tt)
}
