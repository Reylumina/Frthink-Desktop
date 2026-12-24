package updater

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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

func stubReleaseAPI(t *testing.T, endpoint string) {
	t.Helper()
	old := releaseAPIURL
	releaseAPIURL = endpoint
	t.Cleanup(func() { releaseAPIURL = old })
}

func stubDefaultMirrors(t *testing.T, mirrors ...string) {
	t.Helper()
	old := defaultGitHubMirrors
	defaultGitHubMirrors = mirrors
	t.Cleanup(func() { defaultGitHubMirrors = old })
}

func stubSlowThresholds(t *testing.T, grace time.Duration, minBytesPerSec int64) {
	t.Helper()
	oldGrace, oldRate := slowGrace, minDownloadRate
	slowGrace, minDownloadRate = grace, minBytesPerSec
	t.Cleanup(func() { slowGrace, minDownloadRate = oldGrace, oldRate })
}

func newSetupServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func assertDownloadedSetup(t *testing.T, path, want string) {
	t.Helper()
	t.Cleanup(func() { _ = os.Remove(path) })
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Fatalf("downloaded %q, want %q", data, want)
	}
}

func TestApplyMirrorPrefix(t *testing.T) {
	raw := "https://github.com/Reylumina/Frthink-Desktop/releases/download/v0.5.56/FrthinkSetup.exe"
	if got := applyMirrorPrefix("https://ghproxy.net/", raw); got != "https://ghproxy.net/"+raw {
		t.Fatalf("got %q", got)
	}
	if got := applyMirrorPrefix("https://mirror.example.com", raw); got != "https://mirror.example.com/"+raw {
		t.Fatalf("got %q", got)
	}
	if got := applyMirrorPrefix("https://proxy.example/?target={url}", raw); got != "https://proxy.example/?target="+raw {
		t.Fatalf("got %q", got)
	}
}

func TestDefaultGitHubMirrorsKeepOnlyWorkingProxy(t *testing.T) {
	if len(defaultGitHubMirrors) != 1 || defaultGitHubMirrors[0] != "https://ghproxy.net/" {
		t.Fatalf("default mirrors = %v, want only ghproxy.net", defaultGitHubMirrors)
	}
	candidates := orderedMirrors("", "https://example.com/FrthinkSetup.exe")
	if len(candidates) != 2 || candidates[0].prefix != "https://ghproxy.net/" || candidates[1].prefix != "" {
		t.Fatalf("ordered candidates = %+v, want mirror then direct GitHub", candidates)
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
		"https://github.com/Reylumina/Frthink-Desktop/releases/tag/v0.5.56":   "v0.5.56",
		"https://ghproxy.net/https://github.com/x/y/releases/tag/v0.5.57?x=1": "v0.5.57",
		"/Reylumina/Frthink-Desktop/releases/tag/v0.5.58":                     "v0.5.58",
		"https://github.com/Reylumina/Frthink-Desktop/releases/latest":        "",
	}
	for loc, want := range cases {
		if got := releaseTagFromLocation(loc); got != want {
			t.Fatalf("releaseTagFromLocation(%q) = %q, want %q", loc, got, want)
		}
	}
}

func TestFetchReleaseFromAPIPicksSetupAsset(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v0.5.56","body":"更新说明","assets":[{"name":"Frthink.exe","browser_download_url":"https://example.com/Frthink.exe","size":10},{"name":"FrthinkSetup.exe","browser_download_url":"https://example.com/FrthinkSetup.exe","size":20}]}`))
	}))
	defer srv.Close()
	stubReleaseAPI(t, srv.URL)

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
	notFound := httptest.NewServer(http.NotFoundHandler())
	defer notFound.Close()
	html := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>not json</html>"))
	}))
	defer html.Close()
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()

	stubReleaseAPI(t, notFound.URL)
	if _, err := fetchReleaseFromAPI(t.Context(), notFound.Client()); !errors.Is(err, ErrNoUpdatePublished) {
		t.Fatalf("404 API error = %v, want ErrNoUpdatePublished", err)
	}
	releaseAPIURL = deadURL
	if _, err := fetchReleaseFromAPI(t.Context(), http.DefaultClient); err == nil || errors.Is(err, ErrNoUpdatePublished) {
		t.Fatalf("network error = %v, want real failure", err)
	}
	releaseAPIURL = html.URL
	if _, err := fetchReleaseFromAPI(t.Context(), html.Client()); err == nil || errors.Is(err, ErrNoUpdatePublished) {
		t.Fatalf("invalid JSON = %v, want real failure", err)
	}
}

func TestFetchReleaseFromAPIRateLimitError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	stubReleaseAPI(t, srv.URL)

	_, err := fetchReleaseFromAPI(t.Context(), srv.Client())
	if err == nil || !strings.Contains(err.Error(), "频率限制") || !strings.Contains(err.Error(), "HTTP 403") {
		t.Fatalf("403 error = %v, want Chinese rate-limit message", err)
	}
}

func TestDownloadSetupInstallFallsBackToNextMirror(t *testing.T) {
	stubHasActiveProxy(t, false)
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bad.Close()
	good := newSetupServer(t, "MZ!!")
	stubDefaultMirrors(t, bad.URL+"/?u={url}", good.URL+"/?u={url}")

	path, err := downloadSetup(t.Context(), good.Client(), "", "https://github.com/x/y/FrthinkSetup.exe", 4, func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	assertDownloadedSetup(t, path, "MZ!!")
}

func TestDownloadSetupInstallRejectsHTMLErrorPageAndFallsBack(t *testing.T) {
	stubHasActiveProxy(t, false)
	bad := newSetupServer(t, "<html>mirror error</html>")
	good := newSetupServer(t, "MZ!!")
	stubDefaultMirrors(t, bad.URL+"/?u={url}", good.URL+"/?u={url}")

	path, err := downloadSetup(t.Context(), good.Client(), "", "https://github.com/x/y/FrthinkSetup.exe", 4, func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	assertDownloadedSetup(t, path, "MZ!!")
}

func TestDownloadSetupInstallRacesMirrorsAndSkipsHangingMirror(t *testing.T) {
	stubHasActiveProxy(t, false)

	hanging := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer hanging.Close()
	fast := newSetupServer(t, "MZfast")
	stubDefaultMirrors(t, hanging.URL+"/?u={url}", fast.URL+"/?u={url}")

	start := time.Now()
	path, err := downloadSetup(t.Context(), fast.Client(), "", fast.URL+"/direct", 6, func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	assertDownloadedSetup(t, path, "MZfast")
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("parallel race took %v, expected immediate fast mirror", elapsed)
	}
}

func TestReleaseBackendCheckInstallsAndReplacesPreviousSetup(t *testing.T) {
	stubHasActiveProxy(t, false)

	installer := newSetupServer(t, "MZ!!")
	downloadURL := installer.URL + "/FrthinkSetup.exe"
	release := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("u") {
			http.Redirect(w, r, "https://github.com/Reylumina/Frthink-Desktop/releases/tag/v999.0.0", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte(`{"tag_name":"v999.0.0","body":"更新说明","assets":[{"name":"FrthinkSetup.exe","browser_download_url":"` + downloadURL + `","size":4}]}`))
	}))
	defer release.Close()
	stubReleaseAPI(t, release.URL)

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
	if string(data) != "MZ!!" {
		t.Fatalf("downloaded %q, want MZ!!", data)
	}
}

func TestDownloadSetupInstallTriesDirectFirstWithProxy(t *testing.T) {
	stubHasActiveProxy(t, true)

	var mirrorHits atomic.Int64
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mirrorHits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer mirror.Close()
	direct := newSetupServer(t, "MZdir!")
	stubDefaultMirrors(t, mirror.URL+"/?u={url}")

	path, err := downloadSetup(t.Context(), direct.Client(), "", direct.URL+"/FrthinkSetup.exe", 6, func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	if hits := mirrorHits.Load(); hits != 0 {
		t.Fatalf("mirror hits = %d, want 0 when direct succeeds first", hits)
	}
	assertDownloadedSetup(t, path, "MZdir!")
}

func TestDownloadSetupInstallDirectFirstFallsBackToMirror(t *testing.T) {
	stubHasActiveProxy(t, true)

	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer direct.Close()
	mirror := newSetupServer(t, "MZmirr")
	stubDefaultMirrors(t, mirror.URL+"/?u={url}")

	path, err := downloadSetup(t.Context(), direct.Client(), "", direct.URL+"/FrthinkSetup.exe", 6, func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	assertDownloadedSetup(t, path, "MZmirr")
}

func TestDownloadSetupInstallSlowChannelAbortsAndFallsBack(t *testing.T) {
	stubSlowThresholds(t, 50*time.Millisecond, 1<<20)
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

	if _, err := downloadSetupFromURL(t.Context(), slowClient, slow.URL, 1048576, nil, true); err == nil || err.Error() != "下载通道速度过慢" {
		t.Fatalf("abortOnSlow error = %v, want 下载通道速度过慢", err)
	}

	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(120 * time.Millisecond)
		w.Header().Set("Content-Length", "6")
		_, _ = w.Write([]byte("MZfast"))
	}))
	defer direct.Close()
	stubDefaultMirrors(t, slow.URL+"/?u={url}")

	path, err := downloadSetup(t.Context(), direct.Client(), "", direct.URL+"/FrthinkSetup.exe", 6, func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	assertDownloadedSetup(t, path, "MZfast")
}

func TestDownloadSetupInstallLastChannelSlowCompletes(t *testing.T) {
	stubSlowThresholds(t, 20*time.Millisecond, 1<<20)
	stubHasActiveProxy(t, false)

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "4")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		_, _ = w.Write([]byte("MZ"))
		if flusher != nil {
			flusher.Flush()
		}
		time.Sleep(80 * time.Millisecond)
		_, _ = w.Write([]byte("ow"))
	}))
	defer slow.Close()
	stubDefaultMirrors(t)

	path, err := downloadSetup(t.Context(), slow.Client(), "", slow.URL+"/FrthinkSetup.exe", 4, func(int64, int64) {})
	if err != nil {
		t.Fatal(err)
	}
	assertDownloadedSetup(t, path, "MZow")
}

func TestCleanupStaleSetupFiles(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().Truncate(time.Second)
	files := map[string]time.Time{
		"FrthinkSetup-old.exe":   now.Add(-2 * time.Hour),
		"FrthinkSetup-fresh.exe": now.Add(-5 * time.Minute),
		"OtherSetup-old.exe":     now.Add(-2 * time.Hour),
		"FrthinkSetup-old.tmp":   now.Add(-2 * time.Hour),
	}
	for name, modTime := range files {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("MZ"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, modTime, modTime); err != nil {
			t.Fatal(err)
		}
	}
	cleanupStaleSetupFiles(dir, now)

	if _, err := os.Stat(filepath.Join(dir, "FrthinkSetup-old.exe")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale setup still exists: err=%v", err)
	}
	for _, name := range []string{"FrthinkSetup-fresh.exe", "OtherSetup-old.exe", "FrthinkSetup-old.tmp"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s was removed: %v", name, err)
		}
	}
	cleanupStaleSetupFiles(filepath.Join(dir, "missing"), now)
}

func TestReleaseBackendRelaunchErrors(t *testing.T) {
	backend := &ReleaseBackend{}
	if err := backend.Relaunch(); err == nil || !strings.Contains(err.Error(), "安装程序") {
		t.Fatalf("empty setup relaunch error = %v, want missing installer error", err)
	}
	backend.setSetupPath(filepath.Join(t.TempDir(), "missing", "FrthinkSetup.exe"))
	if err := backend.Relaunch(); err == nil || !strings.Contains(err.Error(), "启动更新安装程序失败") {
		t.Fatalf("missing executable relaunch error = %v, want start failure", err)
	}
}

func TestRaceFirstCancelsLosersAndCleansUp(t *testing.T) {
	parentCtx, cancelParent := context.WithCancel(t.Context())
	defer cancelParent()

	winnerCtxCh := make(chan context.Context, 1)
	loserCanceled := make(chan struct{})
	releaseLate := make(chan struct{})
	cleanupCh := make(chan string, 1)

	attempts := []func(context.Context) (string, error){
		func(ctx context.Context) (string, error) {
			winnerCtxCh <- ctx
			return "winner", nil
		},
		func(ctx context.Context) (string, error) {
			<-ctx.Done()
			close(loserCanceled)
			return "", ctx.Err()
		},
		func(context.Context) (string, error) {
			<-releaseLate
			return "late-success", nil
		},
	}
	type outcome struct {
		index   int
		value   string
		release context.CancelFunc
		err     error
	}
	done := make(chan outcome, 1)
	go func() {
		index, value, release, err := raceFirst(parentCtx, attempts, func(value string) {
			cleanupCh <- value
		})
		done <- outcome{index: index, value: value, release: release, err: err}
	}()

	select {
	case <-loserCanceled:
	case <-time.After(time.Second):
		t.Fatal("losing attempt was not canceled")
	}
	close(releaseLate)

	var got outcome
	select {
	case got = <-done:
	case <-time.After(time.Second):
		t.Fatal("raceFirst did not drain late outcomes")
	}
	if got.err != nil || got.index != 0 || got.value != "winner" || got.release == nil {
		t.Fatalf("raceFirst = index %d value %q release=%v err=%v", got.index, got.value, got.release != nil, got.err)
	}
	select {
	case cleaned := <-cleanupCh:
		if cleaned != "late-success" {
			t.Fatalf("cleanup value = %q, want late-success", cleaned)
		}
	default:
		t.Fatal("late successful loser was not cleaned up")
	}

	winnerCtx := <-winnerCtxCh
	select {
	case <-winnerCtx.Done():
		t.Fatal("winner context canceled before release")
	default:
	}
	got.release()
	select {
	case <-winnerCtx.Done():
	case <-time.After(time.Second):
		t.Fatal("winner context not canceled by release")
	}
}

func TestRaceFirstCancelsAllAttemptsWhenEveryCandidateFails(t *testing.T) {
	parentCtx, cancelParent := context.WithCancel(t.Context())
	defer cancelParent()

	contexts := make(chan context.Context, 2)
	attempts := []func(context.Context) (string, error){
		func(ctx context.Context) (string, error) {
			contexts <- ctx
			return "", errors.New("first")
		},
		func(ctx context.Context) (string, error) {
			contexts <- ctx
			return "", errors.New("second")
		},
	}
	index, value, release, err := raceFirst(parentCtx, attempts, nil)
	if index != -1 || value != "" || release != nil || err == nil {
		t.Fatalf("raceFirst failure = index %d value %q release=%v err=%v", index, value, release, err)
	}
	for range len(attempts) {
		attemptCtx := <-contexts
		select {
		case <-attemptCtx.Done():
		default:
			t.Fatal("failed attempt context was not canceled")
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type trackingBody struct {
	io.Reader
	closed atomic.Bool
}

func (b *trackingBody) Close() error {
	b.closed.Store(true)
	return nil
}

func TestOpenFastestSetupResponseCancelsAndClosesLosingResponse(t *testing.T) {
	fastCtxCh := make(chan context.Context, 1)
	lateCanceled := make(chan struct{})
	releaseLate := make(chan struct{})
	lateBody := &trackingBody{Reader: strings.NewReader("late")}

	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Host {
		case "fast.example":
			fastCtxCh <- req.Context()
			return &http.Response{
				StatusCode:    http.StatusOK,
				Header:        make(http.Header),
				Body:          io.NopCloser(strings.NewReader("MZ!!")),
				ContentLength: 4,
			}, nil
		case "late.example":
			<-req.Context().Done()
			close(lateCanceled)
			<-releaseLate
			return &http.Response{
				StatusCode:    http.StatusOK,
				Header:        make(http.Header),
				Body:          lateBody,
				ContentLength: 4,
			}, nil
		default:
			return nil, errors.New("unexpected URL")
		}
	})}

	type result struct {
		index  int
		resp   *http.Response
		cancel context.CancelFunc
		err    error
	}
	done := make(chan result, 1)
	candidates := []mirrorCandidate{
		{url: "https://fast.example/FrthinkSetup.exe"},
		{url: "https://late.example/FrthinkSetup.exe"},
	}
	go func() {
		index, resp, cancel, err := openFastestSetup(t.Context(), client, candidates)
		done <- result{index: index, resp: resp, cancel: cancel, err: err}
	}()

	select {
	case <-lateCanceled:
	case <-time.After(time.Second):
		t.Fatal("losing request was not canceled")
	}
	close(releaseLate)

	var got result
	select {
	case got = <-done:
	case <-time.After(time.Second):
		t.Fatal("openFastestSetup did not drain the late response")
	}
	if got.err != nil || got.index != 0 || got.resp == nil || got.cancel == nil {
		t.Fatalf("openFastestSetup = index %d resp=%v cancel=%v err=%v",
			got.index, got.resp != nil, got.cancel != nil, got.err)
	}
	if !lateBody.closed.Load() {
		t.Fatal("losing response body was not closed")
	}

	fastCtx := <-fastCtxCh
	select {
	case <-fastCtx.Done():
		t.Fatal("winner request context canceled before release")
	default:
	}
	_ = got.resp.Body.Close()
	got.cancel()
	select {
	case <-fastCtx.Done():
	case <-time.After(time.Second):
		t.Fatal("winner request context not canceled by returned cancel")
	}
}
