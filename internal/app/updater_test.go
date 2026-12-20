package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type stubUpdateBackend struct {
	enabled    bool
	mirror     string
	candidate  *updateCandidate
	err        error
	relaunched bool
	checked    chan struct{}
}

func (b *stubUpdateBackend) Enabled() bool           { return b.enabled }
func (b *stubUpdateBackend) SetMirror(mirror string) { b.mirror = mirror }
func (b *stubUpdateBackend) Check(context.Context) (*updateCandidate, error) {
	if b.checked != nil {
		select {
		case b.checked <- struct{}{}:
		default:
		}
	}
	return b.candidate, b.err
}
func (b *stubUpdateBackend) Relaunch() { b.relaunched = true }

func TestApplyMirrorPrefix(t *testing.T) {
	raw := "https://github.com/Reylumina/Frthink-Desktop/releases/download/v0.5.56/FrthinkSetup.exe"
	if got := applyMirrorPrefix("https://ghfast.top/", raw); got != "https://ghfast.top/"+raw {
		t.Fatalf("got %q", got)
	}
	if got := applyMirrorPrefix("https://mirror.example.com", raw); got != "https://mirror.example.com/"+raw {
		t.Fatalf("got %q", got)
	}
	if got := applyMirrorPrefix("https://proxy.example/?target={url}", raw); got != "https://proxy.example/?target="+raw {
		t.Fatalf("got %q", got)
	}
}

func TestCompareUpdateVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.5.56", "0.5.55", 1},
		{"v0.5.56", "0.5.56", 0},
		{"0.5.9", "0.5.10", -1},
		{"1.0.0", "0.9.9", 1},
	}
	for _, tc := range cases {
		if got := compareUpdateVersions(tc.a, tc.b); got != tc.want {
			t.Fatalf("compare(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestReleaseTagFromLocation(t *testing.T) {
	cases := map[string]string{
		"https://github.com/Reylumina/Frthink-Desktop/releases/tag/v0.5.56":  "v0.5.56",
		"https://ghfast.top/https://github.com/x/y/releases/tag/v0.5.57?x=1": "v0.5.57",
		"/Reylumina/Frthink-Desktop/releases/tag/v0.5.58":                    "v0.5.58",
		"https://github.com/Reylumina/Frthink-Desktop/releases/latest":       "",
	}
	for loc, want := range cases {
		if got := releaseTagFromLocation(loc); got != want {
			t.Fatalf("releaseTagFromLocation(%q) = %q, want %q", loc, got, want)
		}
	}
}

func TestFetchReleaseFromAPIPicksSetupAsset(t *testing.T) {
	oldAPI := githubAPIReleaseLatest
	t.Cleanup(func() { githubAPIReleaseLatest = oldAPI })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v0.5.56","body":"更新说明","assets":[{"name":"Frthink.exe","browser_download_url":"https://example.com/Frthink.exe","size":10},{"name":"FrthinkSetup.exe","browser_download_url":"https://example.com/FrthinkSetup.exe","size":20}]}`))
	}))
	defer srv.Close()
	githubAPIReleaseLatest = srv.URL

	rel, err := fetchReleaseFromAPI(context.Background(), srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if rel.TagName != "v0.5.56" || rel.Body != "更新说明" {
		t.Fatalf("release = %+v", rel)
	}
	url, size := rel.setupAsset()
	if url != "https://example.com/FrthinkSetup.exe" || size != 20 {
		t.Fatalf("setup asset = %q %d", url, size)
	}
}

func TestDownloadSetupInstallFallsBackToNextMirror(t *testing.T) {
	oldMirrors := defaultGitHubMirrors
	t.Cleanup(func() { defaultGitHubMirrors = oldMirrors })
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bad.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "4")
		_, _ = w.Write([]byte("exe!"))
	}))
	defer good.Close()
	defaultGitHubMirrors = []string{bad.URL + "/?u={url}", good.URL + "/?u={url}"}

	path, err := downloadSetupInstall(context.Background(), good.Client(), "", "https://github.com/x/y/FrthinkSetup.exe", 4, func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(path) }()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "exe!" {
		t.Fatalf("downloaded %q, want exe!", data)
	}
}

func TestSettingsAboutShowsUpdateFlow(t *testing.T) {
	a := newTestApp(t)
	backend := &stubUpdateBackend{
		enabled: true,
		candidate: &updateCandidate{
			version: "0.5.56",
			notes:   "改为直接下载安装程序。\n\n- 支持静默安装",
			install: func(_ context.Context, progress func(downloaded, total int64)) error {
				progress(50, 100)
				return nil
			},
		},
	}
	a.update.backend = backend
	a.router.Replace("/about")
	tt := ui.NewTester(a.View, 1280, 820)
	settlePage(tt)

	if err := tt.Click("检查更新"); err != nil {
		t.Fatalf("click 检查更新: %v", err)
	}
	waitFor(t, "update available", func() bool {
		tt.Frame()
		return a.update.stage == updateStageAvailable
	})
	if !tt.HasText("更新日志") || !tt.HasText("改为直接下载安装程序。") || !tt.HasText("支持静默安装") {
		t.Fatalf("update log is not shown in full: %q", tt.Texts())
	}
	if !tt.HasText("立即更新") || !tt.HasText("稍后") {
		t.Fatalf("expected 立即更新 and 稍后 actions, got %q", tt.Texts())
	}
	if err := tt.Click("立即更新"); err != nil {
		t.Fatalf("click 立即更新: %v", err)
	}
	waitFor(t, "update ready", func() bool {
		tt.Frame()
		return a.update.stage == updateStageReady
	})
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
		candidate: &updateCandidate{version: "0.5.56", notes: "更新说明"},
	}
	a.update.backend = backend
	tt := ui.NewTester(a.View, 1400, 900)
	a.router.Replace("/library")
	settlePage(tt)

	oldDelay := autoUpdateCheckDelay
	autoUpdateCheckDelay = 0
	t.Cleanup(func() { autoUpdateCheckDelay = oldDelay })

	a.StartAutoUpdateCheck()
	waitFor(t, "update available", func() bool {
		tt.Frame()
		return a.update.stage == updateStageAvailable
	})
	tt.Frame()
	if !tt.HasText("发现新版本 v0.5.56") {
		t.Fatalf("sidebar has no update notice: %q", tt.Texts())
	}

	a.router.Replace("/about")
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
	a.update.backend = backend
	oldDelay := autoUpdateCheckDelay
	autoUpdateCheckDelay = 0
	t.Cleanup(func() { autoUpdateCheckDelay = oldDelay })

	a.StartAutoUpdateCheck()
	select {
	case <-backend.checked:
	case <-time.After(2 * time.Second):
		t.Fatal("background check did not run")
	}
	time.Sleep(20 * time.Millisecond)
	tt := ui.NewTester(a.View, 1280, 820)
	a.router.Replace("/about")
	settlePage(tt)
	if a.update.stage != updateStageIdle {
		t.Fatalf("silent failure stage = %v, want idle", a.update.stage)
	}
	if tt.HasText("无法检查更新") || tt.HasText("检查更新失败") {
		t.Fatalf("silent failure leaked into settings: %q", tt.Texts())
	}

	disabled := newTestApp(t)
	disabled.settings.DisableAutoUpdateCheck = true
	backend2 := &stubUpdateBackend{enabled: true, checked: make(chan struct{}, 1)}
	disabled.update.backend = backend2
	disabled.StartAutoUpdateCheck()
	select {
	case <-backend2.checked:
		t.Fatal("automatic check ran while disabled")
	case <-time.After(30 * time.Millisecond):
	}
}

func TestSettingsAboutUpdateNoReleaseAndUnsupportedAreNotErrors(t *testing.T) {
	a := newTestApp(t)
	a.update.backend = &stubUpdateBackend{enabled: false}
	a.router.Replace("/about")
	tt := ui.NewTester(a.View, 1280, 820)
	settlePage(tt)

	if err := tt.Click("检查更新"); err != nil {
		t.Fatalf("click 检查更新: %v", err)
	}
	tt.Frame()
	if a.update.stage != updateStageUnsupported {
		t.Fatalf("stage = %v, want updateStageUnsupported", a.update.stage)
	}
	if tt.HasText("检查更新失败") || tt.HasText("无法检查更新") {
		t.Fatalf("unsupported build should not show error callout: %q", tt.Texts())
	}

	a.update.backend = &stubUpdateBackend{enabled: true, err: errNoUpdatePublished}
	if err := tt.Click("检查更新"); err != nil {
		t.Fatalf("click 检查更新: %v", err)
	}
	waitFor(t, "up to date", func() bool {
		tt.Frame()
		return a.update.stage == updateStageUpToDate
	})
	if !tt.HasText("当前已是最新版本") {
		t.Fatalf("expected up-to-date message, got %q", tt.Texts())
	}
}

func TestDownloadSetupInstallRacesMirrorsAndSkipsHangingMirror(t *testing.T) {
	oldMirrors := defaultGitHubMirrors
	t.Cleanup(func() { defaultGitHubMirrors = oldMirrors })

	hanging := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer hanging.Close()
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "4")
		_, _ = w.Write([]byte("fast"))
	}))
	defer fast.Close()
	defaultGitHubMirrors = []string{hanging.URL + "/?u={url}", fast.URL + "/?u={url}"}

	start := time.Now()
	path, err := downloadSetupInstall(context.Background(), fast.Client(), "", fast.URL+"/direct", 4, func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(path) }()
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("parallel race took %v, expected immediate fast mirror", elapsed)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "fast" {
		t.Fatalf("downloaded %q, want fast", data)
	}
}
