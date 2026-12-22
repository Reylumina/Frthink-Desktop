package installer

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/install"
	"frthink/internal/version"
)

// fakeHost records what the wizard asked the machine to do.
type fakeHost struct {
	files  map[string]string
	links  []install.Shortcut
	values []install.Value
	fail   bool
}

func newFakeHost() *fakeHost { return &fakeHost{files: map[string]string{}} }

func (h *fakeHost) MkdirAll(string) error { return nil }

func (h *fakeHost) WriteFile(path string, data []byte) error {
	if h.fail {
		return errors.New("磁盘已满")
	}
	h.files[path] = string(data)
	return nil
}

func (h *fakeHost) Exists(path string) bool { return h.files[path] != "" }

func (h *fakeHost) CreateShortcut(spec install.Shortcut) error {
	h.links = append(h.links, spec)
	return nil
}

func (h *fakeHost) WriteRegistry(_ string, values []install.Value) error {
	h.values = append(h.values, values...)
	return nil
}

func newTestWizard(host *fakeHost) *Installer {
	// The shipping version, so a preview or an assertion never shows a number the
	// product does not have.
	in := New(version.AppName, version.Version, version.Publisher, version.Executable, []byte("MZ"),
		`C:\Users\tester\Programs\`+version.AppName)
	in.Host = host
	in.StartMenuDir = `C:\Users\tester\Start Menu\Programs`
	in.DesktopDir = `C:\Users\tester\Desktop`
	in.CreateShortcut = true
	in.Launch = func(string) error { return nil }
	in.Minimize = func() {}
	in.ToggleMaximize = func() {}
	in.IsMaximized = func() bool { return false }
	return in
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

// settle pumps frames until the wizard leaves the running step.
func settle(t *testing.T, tt *ui.Tester, in *Installer) {
	t.Helper()
	// The install runs on a goroutine and reports back through the view, so a tight
	// frame loop can outrun it when the whole suite is compiling and testing in
	// parallel. Every step yields to the scheduler once and the cap is a half second.
	for range 500 {
		tt.Frame()
		if in.Status != StatusRunning {
			assertReactiveClean(t, tt)
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("wizard stayed in the running step: %q", tt.Texts())
}

func TestWizardInstallsThroughItsSteps(t *testing.T) {
	host := newFakeHost()
	in := newTestWizard(host)
	tt := ui.NewTester(in.View, WindowWidth, WindowHeight)
	tt.Frame()
	assertReactiveClean(t, tt)

	if !tt.HasText("安装位置") || !tt.HasText("安装") {
		t.Fatalf("welcome step = %q", tt.Texts())
	}
	if err := tt.Click("安装"); err != nil {
		t.Fatal(err)
	}
	settle(t, tt, in)

	if in.Status != StatusDone {
		t.Fatalf("status = %v, err = %q", in.Status, in.Err)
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
		if link.WorkingDir != in.TargetDir {
			t.Fatalf("link working directory = %q, want %q", link.WorkingDir, in.TargetDir)
		}
	}
	if len(host.values) == 0 {
		t.Fatal("no uninstall values written")
	}
	if !tt.HasText("安装完成。") {
		t.Fatalf("done step = %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}

func TestWizardReportsFailureAndRetries(t *testing.T) {
	host := newFakeHost()
	host.fail = true
	in := newTestWizard(host)
	tt := ui.NewTester(in.View, WindowWidth, WindowHeight)
	tt.Frame()
	assertReactiveClean(t, tt)
	if err := tt.Click("安装"); err != nil {
		t.Fatal(err)
	}
	settle(t, tt, in)

	if in.Status != StatusFailed {
		t.Fatalf("status = %v", in.Status)
	}
	if !strings.Contains(in.Err, "写入程序失败") {
		t.Fatalf("err = %q", in.Err)
	}
	if !tt.HasText("重试") || !tt.HasText("返回") {
		t.Fatalf("failed step = %q", tt.Texts())
	}

	host.fail = false
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	settle(t, tt, in)
	if in.Status != StatusDone {
		t.Fatalf("retry status = %v, err = %q", in.Status, in.Err)
	}
	assertReactiveClean(t, tt)
}

func TestWizardRefusesAnEmptyPayload(t *testing.T) {
	in := New("Frthink Desktop", "0.1.3", "Frthink", "Frthink.exe", nil, `C:\Users\tester\Programs\Frthink`)
	in.Host = newFakeHost()
	in.CreateShortcut = false
	tt := ui.NewTester(in.View, WindowWidth, WindowHeight)
	tt.Frame()
	assertReactiveClean(t, tt)
	if err := tt.Click("安装"); err != nil {
		t.Fatal(err)
	}
	settle(t, tt, in)

	if in.Status != StatusFailed || !strings.Contains(in.Err, "安装包不完整") {
		t.Fatalf("status = %v, err = %q", in.Status, in.Err)
	}
	assertReactiveClean(t, tt)
}

func TestWizardRestoresTheDefaultLocation(t *testing.T) {
	in := newTestWizard(newFakeHost())
	in.TargetDir = `D:\somewhere else`
	tt := ui.NewTester(in.View, WindowWidth, WindowHeight)
	tt.Frame()
	assertReactiveClean(t, tt)
	if err := tt.Click("恢复默认位置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if in.TargetDir != in.DefaultDir {
		t.Fatalf("target = %q, want %q", in.TargetDir, in.DefaultDir)
	}
	assertReactiveClean(t, tt)
}

func TestCancellingReturnsToTheWelcomeStep(t *testing.T) {
	host := newFakeHost()
	in := newTestWizard(host)
	in.Host = &blockingHost{fakeHost: host}
	tt := ui.NewTester(in.View, WindowWidth, WindowHeight)
	tt.Frame()
	assertReactiveClean(t, tt)
	if err := tt.Click("安装"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("取消安装"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if in.Status != StatusWelcome {
		t.Fatalf("status = %v", in.Status)
	}
	assertReactiveClean(t, tt)
}

// blockingHost never finishes a write, so a run stays in the installing step
// until it is canceled.
type blockingHost struct{ *fakeHost }

func (h *blockingHost) WriteFile(string, []byte) error {
	select {}
}

func TestBrowseOpensNonEmptyDirPicker(t *testing.T) {
	parent := t.TempDir()
	child := filepath.Join(parent, "Frthink") // does not exist yet
	in := New("Frthink", "0.5.46", "Frthink", "Frthink.exe", []byte("app"), child)
	tt := ui.NewTester(in.View, WindowWidth, WindowHeight)
	tt.Frame()
	assertReactiveClean(t, tt)
	if err := tt.Click("浏览…"); err != nil {
		t.Fatalf("click 浏览…: %v", err)
	}
	tt.Frame()
	if !in.pickerOpen {
		t.Fatal("expected picker modal to open")
	}
	info, ok := tt.AccessNamed("选择此文件夹")
	if !ok || info.Bounds.H <= 0 || info.Bounds.W <= 0 {
		t.Fatalf("picker collapsed inside modal: %+v (ok=%v)", info, ok)
	}
	if err := tt.Click("选择此文件夹"); err != nil {
		t.Fatalf("click 选择此文件夹: %v", err)
	}
	tt.Frame()
	if in.pickerOpen {
		t.Fatal("expected picker modal to close after confirm")
	}
	if in.TargetDir != child {
		t.Fatalf("expected TargetDir %q, got %q", child, in.TargetDir)
	}
	if _, err := os.Stat(child); err != nil {
		t.Fatalf("expected auto-created app folder %q: %v", child, err)
	}
	// Closing without installing cleans up the empty auto-created folder.
	in.requestClose()
	if _, err := os.Stat(child); !os.IsNotExist(err) {
		t.Fatalf("expected empty auto-created folder %q to be removed on cancel, err=%v", child, err)
	}
	assertReactiveClean(t, tt)
}

func TestSilentInstallFinishesWithoutWindow(t *testing.T) {
	host := newFakeHost()
	in := newTestWizard(host)
	launched := ""
	in.Launch = func(path string) error {
		launched = path
		return nil
	}
	in.RunSilent()
	if in.Status != StatusDone {
		t.Fatalf("status = %v, err = %q", in.Status, in.Err)
	}
	if len(host.files) != 2 {
		t.Fatalf("files = %v", host.files)
	}
	if in.StartWhenDone && in.Launch != nil {
		if err := in.Launch(in.InstalledPath()); err != nil {
			t.Fatal(err)
		}
	}
	if launched != `C:\Users\tester\Programs\`+version.AppName+`\`+version.Executable {
		t.Fatalf("launched = %q", launched)
	}
}

func TestSilentInstallReportsFailure(t *testing.T) {
	host := newFakeHost()
	host.fail = true
	in := newTestWizard(host)
	in.RunSilent()
	if in.Status != StatusFailed || in.Err == "" {
		t.Fatalf("status = %v, err = %q", in.Status, in.Err)
	}
}

func TestWizardStartsInstalledAppBeforeClosing(t *testing.T) {
	host := newFakeHost()
	in := newTestWizard(host)
	closed := false
	launched := ""
	in.Close = func() { closed = true }
	in.Launch = func(path string) error {
		if closed {
			t.Fatal("installer closed before starting the installed app")
		}
		launched = path
		return nil
	}
	tt := ui.NewTester(in.View, WindowWidth, WindowHeight)
	tt.Frame()
	assertReactiveClean(t, tt)
	if err := tt.Click("安装"); err != nil {
		t.Fatal(err)
	}
	settle(t, tt, in)
	if err := tt.Click("完成并启动"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if launched != in.InstalledPath() {
		t.Fatalf("launched = %q, want %q", launched, in.InstalledPath())
	}
	if !closed {
		t.Fatal("installer stayed open after launching")
	}
	assertReactiveClean(t, tt)
}

func TestWizardHonoursLaunchToggleAndFitsCompactWindow(t *testing.T) {
	host := newFakeHost()
	in := newTestWizard(host)
	closed := false
	launched := ""
	in.Close = func() { closed = true }
	in.Launch = func(path string) error {
		launched = path
		return nil
	}
	tt := ui.NewTester(in.View, WindowWidth, WindowHeight)
	tt.Frame()
	assertReactiveClean(t, tt)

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
	if err := tt.Click("安装完成后启动 " + version.AppName); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if in.StartWhenDone {
		t.Fatal("launch toggle did not turn off")
	}
	assertReactiveClean(t, tt)

	if err := tt.Click("安装"); err != nil {
		t.Fatal(err)
	}
	settle(t, tt, in)
	if err := tt.Click("完成"); err != nil {
		t.Fatal(err)
	}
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
	host := newFakeHost()
	in := newTestWizard(host)
	closed := false
	fail := true
	launched := ""
	in.Close = func() { closed = true }
	in.Launch = func(path string) error {
		if fail {
			return errors.New("未找到程序")
		}
		launched = path
		return nil
	}
	tt := ui.NewTester(in.View, WindowWidth, WindowHeight)
	tt.Frame()
	assertReactiveClean(t, tt)
	if err := tt.Click("安装"); err != nil {
		t.Fatal(err)
	}
	settle(t, tt, in)
	if err := tt.Click("完成并启动"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if closed || !tt.HasText("启动失败：未找到程序") || !tt.HasText("重试启动") || !tt.HasText("关闭") {
		t.Fatalf("launch failure state = closed:%v texts:%q", closed, tt.Texts())
	}
	assertReactiveClean(t, tt)
	fail = false
	if err := tt.Click("重试启动"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if launched != in.InstalledPath() || !closed {
		t.Fatalf("retry launched=%q closed=%v", launched, closed)
	}
	assertReactiveClean(t, tt)
}
