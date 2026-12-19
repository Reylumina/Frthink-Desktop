package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type stubUpdateBackend struct {
	enabled    bool
	source     mygo.UpdateSource
	candidate  *updateCandidate
	err        error
	relaunched bool
}

func (b *stubUpdateBackend) Enabled() bool                   { return b.enabled }
func (b *stubUpdateBackend) SetSource(src mygo.UpdateSource) { b.source = src }
func (b *stubUpdateBackend) Check(context.Context) (*updateCandidate, error) {
	return b.candidate, b.err
}
func (b *stubUpdateBackend) Relaunch() { b.relaunched = true }

func TestApplyMirrorPrefix(t *testing.T) {
	raw := "https://github.com/Reylumina/Frthink-Desktop/releases/latest/download/update-windows-amd64.json"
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

func TestMirrorSourceRejectsHTMLAndFallsBack(t *testing.T) {
	htmlServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>not json</html>"))
	}))
	defer htmlServer.Close()

	jsonServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"version":"0.5.56"}`))
	}))
	defer jsonServer.Close()

	src := newGitHubMirrorUpdateSource("")
	// Force candidate list to probe htmlServer first then jsonServer.
	old := defaultGitHubMirrors
	defaultGitHubMirrors = []string{htmlServer.URL + "/?u={url}", jsonServer.URL + "/?u={url}"}
	defer func() { defaultGitHubMirrors = old }()

	body, err := src.fetchWithFallback(context.Background(), "https://github.com/x/y/update.json", true)
	if err != nil {
		t.Fatalf("expected fallback to succeed, got %v", err)
	}
	defer func() { _ = body.Close() }()
	data, _ := io.ReadAll(body)
	if !strings.Contains(string(data), "0.5.56") {
		t.Fatalf("unexpected manifest body: %q", string(data))
	}
}

func TestSettingsAboutShowsUpdateFlow(t *testing.T) {
	a := newTestApp(t)
	backend := &stubUpdateBackend{
		enabled: true,
		candidate: &updateCandidate{
			version: "0.5.56",
			notes:   "新增深色模式与自动更新。",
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
	if err := tt.Click("立即重启更新"); err != nil {
		t.Fatalf("click 立即重启更新: %v", err)
	}
	if !backend.relaunched {
		t.Fatal("expected Relaunch to be called")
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
