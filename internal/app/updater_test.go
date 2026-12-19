package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

type stubUpdateBackend struct {
	enabled    bool
	mirror     string
	candidate  *updateCandidate
	err        error
	relaunched bool
}

func (b *stubUpdateBackend) Enabled() bool           { return b.enabled }
func (b *stubUpdateBackend) SetMirror(mirror string) { b.mirror = mirror }
func (b *stubUpdateBackend) Check(context.Context) (*updateCandidate, error) {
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
			notes:   "改为直接下载安装程序。",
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
	if !tt.HasText("下载并更新") {
		t.Fatalf("expected 下载并更新 button, got %q", tt.Texts())
	}
	if err := tt.Click("下载并更新"); err != nil {
		t.Fatalf("click 下载并更新: %v", err)
	}
	waitFor(t, "update ready", func() bool {
		tt.Frame()
		return a.update.stage == updateStageReady
	})
	if err := tt.Click("运行安装程序"); err != nil {
		t.Fatalf("click 运行安装程序: %v", err)
	}
	if !backend.relaunched {
		t.Fatal("expected installation launch")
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
