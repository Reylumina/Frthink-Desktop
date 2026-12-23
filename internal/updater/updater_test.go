package updater

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func stubHasActiveProxy(t *testing.T, active bool) {
	t.Helper()
	old := hasActiveProxy
	hasActiveProxy = func(*http.Client, string) bool { return active }
	t.Cleanup(func() { hasActiveProxy = old })
}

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

func TestCompareVersions(t *testing.T) {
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
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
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

	rel, err := fetchReleaseFromAPI(t.Context(), srv.Client())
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

func TestUpdateAPINotFoundMeansNoReleasePublished(t *testing.T) {
	oldAPI := githubAPIReleaseLatest
	t.Cleanup(func() { githubAPIReleaseLatest = oldAPI })
	notFound := httptest.NewServer(http.NotFoundHandler())
	defer notFound.Close()
	html := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>not json</html>"))
	}))
	defer html.Close()
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()

	githubAPIReleaseLatest = notFound.URL
	if _, err := fetchReleaseFromAPI(t.Context(), notFound.Client()); !errors.Is(err, ErrNoUpdatePublished) {
		t.Fatalf("404 API error = %v, want ErrNoUpdatePublished", err)
	}
	githubAPIReleaseLatest = deadURL
	if _, err := fetchReleaseFromAPI(t.Context(), http.DefaultClient); err == nil || errors.Is(err, ErrNoUpdatePublished) {
		t.Fatalf("network error = %v, want real failure", err)
	}
	githubAPIReleaseLatest = html.URL
	if _, err := fetchReleaseFromAPI(t.Context(), html.Client()); err == nil || errors.Is(err, ErrNoUpdatePublished) {
		t.Fatalf("invalid JSON = %v, want real failure", err)
	}
}

func TestDownloadSetupInstallFallsBackToNextMirror(t *testing.T) {
	oldMirrors := defaultGitHubMirrors
	t.Cleanup(func() { defaultGitHubMirrors = oldMirrors })
	stubHasActiveProxy(t, false)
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

	path, err := downloadSetupInstall(t.Context(), good.Client(), "", "https://github.com/x/y/FrthinkSetup.exe", 4, func(int64, int64) {})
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

func TestDownloadSetupInstallRacesMirrorsAndSkipsHangingMirror(t *testing.T) {
	oldMirrors := defaultGitHubMirrors
	t.Cleanup(func() { defaultGitHubMirrors = oldMirrors })
	stubHasActiveProxy(t, false)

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
	path, err := downloadSetupInstall(t.Context(), fast.Client(), "", fast.URL+"/direct", 4, func(int64, int64) {})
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

func TestReleaseBackendCheckInstallsAndReplacesPreviousSetup(t *testing.T) {
	oldAPI := githubAPIReleaseLatest
	t.Cleanup(func() { githubAPIReleaseLatest = oldAPI })
	stubHasActiveProxy(t, false)

	installer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "4")
		_, _ = w.Write([]byte("exe!"))
	}))
	defer installer.Close()
	downloadURL := installer.URL + "/FrthinkSetup.exe"
	release := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("u") {
			http.Redirect(w, r, "https://github.com/Reylumina/Frthink-Desktop/releases/tag/v999.0.0", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte(`{"tag_name":"v999.0.0","body":"更新说明","assets":[{"name":"FrthinkSetup.exe","browser_download_url":"` + downloadURL + `","size":4}]}`))
	}))
	defer release.Close()
	githubAPIReleaseLatest = release.URL

	backend := NewReleaseBackend()
	backend.client = release.Client()
	backend.SetMirror(release.URL + "/?u={url}")

	candidate, err := backend.Check(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if candidate == nil || candidate.Version != "999.0.0" || candidate.Notes != "更新说明" || candidate.Install == nil {
		t.Fatalf("candidate = %+v", candidate)
	}

	backend.SetMirror(installer.URL + "/?u={url}")
	var reported [][2]int64
	if err := candidate.Install(t.Context(), func(downloaded, total int64) {
		reported = append(reported, [2]int64{downloaded, total})
	}); err != nil {
		t.Fatal(err)
	}
	if len(reported) == 0 || reported[len(reported)-1] != [2]int64{4, 4} {
		t.Fatalf("progress = %v, want final 4/4", reported)
	}
	backend.mu.RLock()
	first := backend.setupPath
	backend.mu.RUnlock()
	if first == "" {
		t.Fatal("installer path was not recorded")
	}
	if err := candidate.Install(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	backend.mu.RLock()
	second := backend.setupPath
	backend.mu.RUnlock()
	t.Cleanup(func() {
		_ = os.Remove(first)
		_ = os.Remove(second)
	})
	if _, err := os.Stat(first); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("previous setup file still exists: err=%v", err)
	}
	data, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "exe!" {
		t.Fatalf("downloaded %q, want exe!", data)
	}
}

func TestDownloadSetupInstallTriesDirectFirstWithProxy(t *testing.T) {
	oldMirrors := defaultGitHubMirrors
	t.Cleanup(func() { defaultGitHubMirrors = oldMirrors })
	stubHasActiveProxy(t, true)

	var mirrorHits atomic.Int64
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mirrorHits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer mirror.Close()
	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "6")
		_, _ = w.Write([]byte("direct"))
	}))
	defer direct.Close()
	defaultGitHubMirrors = []string{mirror.URL + "/?u={url}"}

	path, err := downloadSetupInstall(t.Context(), direct.Client(), "", direct.URL+"/FrthinkSetup.exe", 6, func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(path) }()
	if hits := mirrorHits.Load(); hits != 0 {
		t.Fatalf("mirror hits = %d, want 0 when direct succeeds first", hits)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "direct" {
		t.Fatalf("downloaded %q, want direct", data)
	}
}

func TestDownloadSetupInstallDirectFirstFallsBackToMirror(t *testing.T) {
	oldMirrors := defaultGitHubMirrors
	t.Cleanup(func() { defaultGitHubMirrors = oldMirrors })
	stubHasActiveProxy(t, true)

	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer direct.Close()
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "6")
		_, _ = w.Write([]byte("mirror"))
	}))
	defer mirror.Close()
	defaultGitHubMirrors = []string{mirror.URL + "/?u={url}"}

	path, err := downloadSetupInstall(t.Context(), direct.Client(), "", direct.URL+"/FrthinkSetup.exe", 6, func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(path) }()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "mirror" {
		t.Fatalf("downloaded %q, want mirror", data)
	}
}

func TestDownloadSetupInstallSlowChannelAbortsAndFallsBack(t *testing.T) {
	oldMirrors := defaultGitHubMirrors
	t.Cleanup(func() { defaultGitHubMirrors = oldMirrors })
	oldGrace, oldMin := updateSlowGrace, updateMinBytesPerSec
	t.Cleanup(func() {
		updateSlowGrace, updateMinBytesPerSec = oldGrace, oldMin
	})
	updateSlowGrace = 50 * time.Millisecond
	updateMinBytesPerSec = 1 << 20
	stubHasActiveProxy(t, false)

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1048576")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		chunk := make([]byte, 16)
		for {
			if _, err := w.Write(chunk); err != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	}))
	defer slow.Close()
	slowClient := slow.Client()

	if _, err := downloadSetupFile(t.Context(), slowClient, slow.URL, 1048576, nil, true); err == nil || err.Error() != "下载通道速度过慢" {
		t.Fatalf("abortOnSlow error = %v, want 下载通道速度过慢", err)
	}

	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(120 * time.Millisecond)
		w.Header().Set("Content-Length", "4")
		_, _ = w.Write([]byte("fast"))
	}))
	defer direct.Close()
	defaultGitHubMirrors = []string{slow.URL + "/?u={url}"}

	path, err := downloadSetupInstall(t.Context(), direct.Client(), "", direct.URL+"/FrthinkSetup.exe", 4, func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(path) }()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "fast" {
		t.Fatalf("downloaded %q, want fast", data)
	}
}

func TestDownloadSetupInstallLastChannelSlowCompletes(t *testing.T) {
	oldMirrors := defaultGitHubMirrors
	t.Cleanup(func() { defaultGitHubMirrors = oldMirrors })
	oldGrace, oldMin := updateSlowGrace, updateMinBytesPerSec
	t.Cleanup(func() {
		updateSlowGrace, updateMinBytesPerSec = oldGrace, oldMin
	})
	updateSlowGrace = 20 * time.Millisecond
	updateMinBytesPerSec = 1 << 20
	stubHasActiveProxy(t, false)

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "4")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		_, _ = w.Write([]byte("sl"))
		if flusher != nil {
			flusher.Flush()
		}
		time.Sleep(80 * time.Millisecond)
		_, _ = w.Write([]byte("ow"))
	}))
	defer slow.Close()
	defaultGitHubMirrors = nil

	path, err := downloadSetupInstall(t.Context(), slow.Client(), "", slow.URL+"/FrthinkSetup.exe", 4, func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(path) }()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "slow" {
		t.Fatalf("downloaded %q, want slow", data)
	}
}
