package app

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/updater"
)

type stubUpdateBackend struct {
	enabled     bool
	mirror      string
	candidate   *updater.Candidate
	err         error
	relaunchErr error
	relaunched  bool
	checked     chan struct{}
}

func (b *stubUpdateBackend) Enabled() bool           { return b.enabled }
func (b *stubUpdateBackend) SetMirror(mirror string) { b.mirror = mirror }
func (b *stubUpdateBackend) Check(context.Context) (*updater.Candidate, error) {
	if b.checked != nil {
		select {
		case b.checked <- struct{}{}:
		default:
		}
	}
	return b.candidate, b.err
}

func (b *stubUpdateBackend) Relaunch() error {
	b.relaunched = true
	return b.relaunchErr
}

func newAboutUpdateTester(t *testing.T, a *App, backend *stubUpdateBackend) *ui.Tester {
	t.Helper()
	a.updater.backend = backend
	a.router.Replace(settingsRoute(settingsTabAbout))
	tt := newAppTester(t, a, 1280, 820)
	settlePage(tt)
	return tt
}

func clickUpdateStage(t *testing.T, tt *ui.Tester, a *App, label, what string, stage updateStage) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %s: %v", label, err)
	}
	waitFor(t, what, func() bool {
		tt.Frame()
		return a.updater.stage == stage
	})
}

func requireStatusBadge(t *testing.T, tt *ui.Tester, label string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleStatus, label)
	if !ok || info.Bounds.H <= 0 {
		t.Fatalf("status badge %q missing: %q", label, tt.Texts())
	}
	return info
}

func setAutoUpdateDelay(t *testing.T, delay time.Duration) {
	t.Helper()
	old := autoUpdateCheckDelay
	autoUpdateCheckDelay = delay
	t.Cleanup(func() { autoUpdateCheckDelay = old })
}

func TestSettingsAboutShowsUpdateFlow(t *testing.T) {
	a := newTestApp(t)
	backend := &stubUpdateBackend{
		enabled: true,
		candidate: &updater.Candidate{
			Version: "0.5.56",
			Notes:   "改为直接下载安装程序。\n\n- 支持静默安装",
			Install: func(_ context.Context, progress updater.Progress) error {
				progress(50, 100)
				return nil
			},
		},
	}
	tt := newAboutUpdateTester(t, a, backend)
	revBefore := a.rev.Peek()

	clickUpdateStage(t, tt, a, "检查更新", "update available", updateStageAvailable)
	if !tt.HasText("更新日志") || !tt.HasText("改为直接下载安装程序。") || !tt.HasText("支持静默安装") {
		t.Fatalf("update log is not shown in full: %q", tt.Texts())
	}
	if !tt.HasText("立即更新") || !tt.HasText("稍后") {
		t.Fatalf("expected 立即更新 and 稍后 actions, got %q", tt.Texts())
	}
	if a.rev.Peek() != revBefore {
		t.Fatalf("checking for updates rebuilt the page (%d -> %d)", revBefore, a.rev.Peek())
	}
	assertReactiveClean(t, tt)
	clickUpdateStage(t, tt, a, "立即更新", "update ready", updateStageReady)
	if a.rev.Peek() != revBefore {
		t.Fatalf("downloading an update rebuilt the page (%d -> %d)", revBefore, a.rev.Peek())
	}
	assertReactiveClean(t, tt)
	if err := tt.Click("立即重启更新"); err != nil {
		t.Fatalf("click 立即重启更新: %v", err)
	}
	if !backend.relaunched {
		t.Fatal("expected installation launch")
	}
}

func TestAutoUpdateCheckShowsSidebarNoticeAndDeferHidesIt(t *testing.T) {
	a := newTestApp(t)
	backend := &stubUpdateBackend{
		enabled:   true,
		candidate: &updater.Candidate{Version: "0.5.56", Notes: "更新说明"},
	}
	a.updater.backend = backend
	tt := newAppTester(t, a, 1400, 900)
	a.router.Replace("/library")
	settlePage(tt)

	setAutoUpdateDelay(t, 0)

	a.StartAutoUpdateCheck()
	waitFor(t, "update available", func() bool {
		tt.Frame()
		return a.updater.stage == updateStageAvailable
	})
	tt.Frame()
	if !tt.HasText("发现新版本 v0.5.56") {
		t.Fatalf("sidebar has no update notice: %q", tt.Texts())
	}

	a.router.Replace(settingsRoute(settingsTabAbout))
	settlePage(tt)
	if err := tt.Click("稍后"); err != nil {
		t.Fatalf("click 稍后: %v", err)
	}
	if a.settings.UpdateSkippedVersion != "0.5.56" {
		t.Fatalf("skipped version = %q", a.settings.UpdateSkippedVersion)
	}
	a.router.Replace("/library")
	settlePage(tt)
	if tt.HasText("发现新版本 v0.5.56") {
		t.Fatal("sidebar notice ignored the deferred version")
	}
}

func TestAutoUpdateCheckStaysSilentOnErrorAndHonorsSwitch(t *testing.T) {
	a := newTestApp(t)
	backend := &stubUpdateBackend{
		enabled: true,
		err:     errors.New("network down"),
		checked: make(chan struct{}, 1),
	}
	a.updater.backend = backend
	setAutoUpdateDelay(t, 0)

	a.StartAutoUpdateCheck()
	select {
	case <-backend.checked:
	case <-time.After(2 * time.Second):
		t.Fatal("background check did not run")
	}
	time.Sleep(20 * time.Millisecond)
	tt := newAppTester(t, a, 1280, 820)
	a.router.Replace(settingsRoute(settingsTabAbout))
	settlePage(tt)
	if a.updater.stage != updateStageIdle {
		t.Fatalf("silent failure stage = %v, want idle", a.updater.stage)
	}
	if tt.HasText("无法检查更新") || tt.HasText("检查更新失败") {
		t.Fatalf("silent failure leaked into settings: %q", tt.Texts())
	}

	disabled := newTestApp(t)
	disabled.settings.DisableAutoUpdateCheck = true
	backend2 := &stubUpdateBackend{enabled: true, checked: make(chan struct{}, 1)}
	disabled.updater.backend = backend2
	disabled.StartAutoUpdateCheck()
	select {
	case <-backend2.checked:
		t.Fatal("automatic check ran while disabled")
	case <-time.After(30 * time.Millisecond):
	}
}

func TestUpdateRelaunchErrorIsShown(t *testing.T) {
	a := newTestApp(t)
	wantErr := "启动更新安装程序失败：测试错误"
	backend := &stubUpdateBackend{
		enabled: true,
		candidate: &updater.Candidate{
			Version: "0.5.56",
			Install: func(context.Context, updater.Progress) error {
				return nil
			},
		},
		relaunchErr: errors.New(wantErr),
	}
	tt := newAboutUpdateTester(t, a, backend)

	clickUpdateStage(t, tt, a, "检查更新", "update available", updateStageAvailable)
	clickUpdateStage(t, tt, a, "立即更新", "update ready", updateStageReady)
	clickUpdateStage(t, tt, a, "立即重启更新", "relaunch error", updateStageError)
	if !backend.relaunched {
		t.Fatal("expected installation launch attempt")
	}
	if a.updater.errText != wantErr {
		t.Fatalf("update error text = %q, want %q", a.updater.errText, wantErr)
	}
	tt.Frame()
	if !tt.HasText(wantErr) {
		t.Fatalf("relaunch error is not shown in settings: %q", tt.Texts())
	}
}

func TestSettingsAboutUpdateNoReleaseAndUnsupportedAreNotErrors(t *testing.T) {
	a := newTestApp(t)
	tt := newAboutUpdateTester(t, a, &stubUpdateBackend{enabled: false})

	clickUpdateStage(t, tt, a, "检查更新", "unsupported", updateStageUnsupported)
	if a.updater.stage != updateStageUnsupported {
		t.Fatalf("stage = %v, want updateStageUnsupported", a.updater.stage)
	}
	if tt.HasText("检查更新失败") || tt.HasText("无法检查更新") {
		t.Fatalf("unsupported build should not show error callout: %q", tt.Texts())
	}

	a.updater.backend = &stubUpdateBackend{enabled: true, err: updater.ErrNoUpdatePublished}
	clickUpdateStage(t, tt, a, "检查更新", "up to date", updateStageUpToDate)
	tt.Frame()
	requireStatusBadge(t, tt, "已是最新")
}

// TestUpdateCardStatusMapping renders every updater stage through the shared
// status primitives so badges, progress and failures keep one presentation.
func TestUpdateCardStatusMapping(t *testing.T) {
	a := newTestApp(t)
	candidate := &updater.Candidate{
		Version: "0.9.1",
		Install: func(context.Context, updater.Progress) error { return nil },
	}
	tt := newAboutUpdateTester(t, a, &stubUpdateBackend{enabled: true, candidate: candidate})

	show := func() {
		a.updater.bumpRev()
		tt.Frame()
	}

	a.updater.stage = updateStageChecking
	show()
	requireStatusBadge(t, tt, "检查中")

	a.updater.stage = updateStageUpToDate
	show()
	requireStatusBadge(t, tt, "已是最新")
	if !tt.HasText("当前已是最新版本") {
		t.Fatalf("up-to-date hint missing: %q", tt.Texts())
	}

	a.updater.stage = updateStageUnsupported
	show()
	requireStatusBadge(t, tt, "手动更新")
	if !tt.HasText("Releases") {
		t.Fatalf("unsupported hint missing: %q", tt.Texts())
	}
	if tt.HasText("无法检查更新") || tt.HasText("更新失败") {
		t.Fatalf("unsupported state rendered an error callout: %q", tt.Texts())
	}

	a.updater.available = candidate
	a.updater.stage = updateStageAvailable
	show()
	requireStatusBadge(t, tt, "v0.9.1 可用")
	if !tt.HasText("立即更新") || !tt.HasText("稍后") || !tt.HasText("重新检查") {
		t.Fatalf("available actions missing: %q", tt.Texts())
	}

	a.updater.stage = updateStageDownloading
	a.updater.downloaded = 512 << 10
	a.updater.total = 2 << 20
	show()
	requireStatusBadge(t, tt, "下载中")
	if !tt.HasText("下载进度") || !tt.HasText("0.5 / 2.0 MB") || !tt.HasText("25%") {
		t.Fatalf("downloading readout missing: %q", tt.Texts())
	}
	progress, ok := tt.AccessByRole(ui.RoleProgress, "下载进度")
	if !ok || math.Abs(progress.Now-0.25) > 0.001 {
		t.Fatalf("downloading progress = %+v (ok=%v), want 0.25", progress, ok)
	}

	a.updater.downloaded = 0
	a.updater.total = 0
	show()
	requireStatusBadge(t, tt, "下载中")
	if _, ok := tt.AccessByRole(ui.RoleProgress, "下载进度"); !ok {
		t.Fatalf("indeterminate download progress missing: %q", tt.Texts())
	}
	if !tt.HasText("下载进度") || tt.HasText("%") {
		t.Fatalf("indeterminate download readout = %q", tt.Texts())
	}

	a.updater.stage = updateStageReady
	show()
	requireStatusBadge(t, tt, "已就绪")
	if !tt.HasText("立即重启更新") {
		t.Fatalf("ready hint missing: %q", tt.Texts())
	}

	a.updater.stage = updateStageError
	a.updater.failure = updateFailureCheck
	a.updater.errText = "请求超时"
	show()
	for _, want := range []string{"无法检查更新", "请求超时", "重试"} {
		if !tt.HasText(want) {
			t.Fatalf("check failure missing %q: %q", want, tt.Texts())
		}
	}

	a.updater.failure = updateFailureInstall
	a.updater.errText = "写入失败"
	show()
	if !tt.HasText("更新失败") || !tt.HasText("写入失败") {
		t.Fatalf("install failure title missing: %q", tt.Texts())
	}

	a.updater.failure = updateFailureRelaunch
	a.updater.errText = "进程退出"
	show()
	if !tt.HasText("启动安装程序失败") || !tt.HasText("进程退出") {
		t.Fatalf("relaunch failure title missing: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}

// TestUpdateDownloadReportsProgressAndReady drives a controlled install so
// the card shows live determinate progress before it becomes ready.
func TestUpdateDownloadReportsProgressAndReady(t *testing.T) {
	a := newTestApp(t)
	progressSeen := make(chan struct{}, 1)
	release := make(chan struct{})
	released := false
	backend := &stubUpdateBackend{
		enabled: true,
		candidate: &updater.Candidate{
			Version: "0.9.2",
			Install: func(_ context.Context, progress updater.Progress) error {
				progress(512<<10, 1<<20)
				select {
				case progressSeen <- struct{}{}:
				default:
				}
				<-release
				return nil
			},
		},
	}
	tt := newAboutUpdateTester(t, a, backend)
	t.Cleanup(func() {
		if !released {
			close(release)
		}
	})

	clickUpdateStage(t, tt, a, "检查更新", "update available", updateStageAvailable)
	tt.Frame()
	if err := tt.Click("立即更新"); err != nil {
		t.Fatalf("click 立即更新: %v", err)
	}
	select {
	case <-progressSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("install did not report progress")
	}
	waitFor(t, "downloading progress", func() bool {
		tt.Frame()
		return a.updater.stage == updateStageDownloading &&
			a.updater.downloaded == 512<<10 && a.updater.total == 1<<20
	})
	tt.Frame()
	requireStatusBadge(t, tt, "下载中")
	if !tt.HasText("0.5 / 1.0 MB") || !tt.HasText("50%") {
		t.Fatalf("download readout missing: %q", tt.Texts())
	}
	info, ok := tt.AccessByRole(ui.RoleProgress, "下载进度")
	if !ok || math.Abs(info.Now-0.5) > 0.001 {
		t.Fatalf("download progress = %+v (ok=%v), want 0.5", info, ok)
	}

	released = true
	close(release)
	waitFor(t, "update ready", func() bool {
		tt.Frame()
		return a.updater.stage == updateStageReady
	})
	tt.Frame()
	requireStatusBadge(t, tt, "已就绪")
	assertReactiveClean(t, tt)
}

// TestUpdateErrorRetryRepeatsTheFailedAction checks that each failure names
// its action and its retry button resumes that action rather than re-checking.
func TestUpdateErrorRetryRepeatsTheFailedAction(t *testing.T) {
	a := newTestApp(t)
	backend := &stubUpdateBackend{enabled: true, err: errors.New("网络不可用")}
	tt := newAboutUpdateTester(t, a, backend)

	clickUpdateStage(t, tt, a, "检查更新", "check failure", updateStageError)
	tt.Frame()
	if !tt.HasText("无法检查更新") || !tt.HasText("网络不可用") {
		t.Fatalf("check failure presentation = %q", tt.Texts())
	}
	backend.err = nil
	backend.candidate = &updater.Candidate{
		Version: "0.9.3",
		Install: func(context.Context, updater.Progress) error { return nil },
	}
	clickUpdateStage(t, tt, a, "重试", "available after retry", updateStageAvailable)
	tt.Frame()
	requireStatusBadge(t, tt, "v0.9.3 可用")

	installCalls := 0
	backend.candidate.Install = func(context.Context, updater.Progress) error {
		installCalls++
		if installCalls == 1 {
			return errors.New("磁盘空间不足")
		}
		return nil
	}
	clickUpdateStage(t, tt, a, "立即更新", "install failure", updateStageError)
	tt.Frame()
	if !tt.HasText("更新失败") || !tt.HasText("磁盘空间不足") {
		t.Fatalf("install failure presentation = %q", tt.Texts())
	}
	clickUpdateStage(t, tt, a, "重试", "ready after install retry", updateStageReady)
	tt.Frame()
	if installCalls != 2 {
		t.Fatalf("install calls = %d, want 2", installCalls)
	}

	backend.relaunchErr = errors.New("无法启动安装程序")
	clickUpdateStage(t, tt, a, "立即重启更新", "relaunch failure", updateStageError)
	tt.Frame()
	if !tt.HasText("启动安装程序失败") || !tt.HasText("无法启动安装程序") {
		t.Fatalf("relaunch failure presentation = %q", tt.Texts())
	}
	backend.relaunchErr = nil
	backend.relaunched = false
	if err := tt.Click("重试"); err != nil {
		t.Fatalf("click 重试 after relaunch failure: %v", err)
	}
	tt.Frame()
	if !backend.relaunched {
		t.Fatal("retry after relaunch failure did not repeat the relaunch")
	}
	assertReactiveClean(t, tt)
}
