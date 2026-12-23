// Package updater is the auto-update engine: it discovers the latest GitHub
// release, downloads the setup installer through direct and mirror channels
// with header, stall and size limits, and launches the installer on relaunch.
// It keeps no UI state.
package updater

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"frthink/internal/version"
)

const (
	githubRepo              = "Reylumina/Frthink-Desktop"
	githubWebReleasesLatest = "https://github.com/" + githubRepo + "/releases/latest"
	githubReleaseDownload   = "https://github.com/" + githubRepo + "/releases/download/"
	setupAssetName          = "FrthinkSetup.exe"
	updateProbeTimeout      = 6 * time.Second
	updateDownloadTimeout   = 10 * time.Minute
	updateHeaderTimeout     = 6 * time.Second
	updateStallTimeout      = 12 * time.Second
	updateProgressInterval  = time.Second / 10
	updateMaxReleaseBytes   = 1 << 20
	updateMaxSetupBytes     = 512 << 20
)

var githubAPIReleaseLatest = "https://api.github.com/repos/" + githubRepo + "/releases/latest"

var defaultGitHubMirrors = []string{
	"https://ghfast.top/",
	"https://gh-proxy.com/",
	"https://ghproxy.net/",
}

var (
	updateSlowGrace               = 5 * time.Second
	updateMinBytesPerSec    int64 = 64 << 10
	errUpdateChannelTooSlow       = errors.New("下载通道速度过慢")
)

// ErrNoUpdatePublished reports that the release API has no published release.
var ErrNoUpdatePublished = errors.New("no release published")

// Progress receives the installer bytes downloaded so far and the total size
// when the server reports one.
type Progress func(downloaded, total int64)

// Candidate is a newer published release and the download that installs it.
type Candidate struct {
	Version string
	Notes   string
	Install func(ctx context.Context, progress Progress) error
}

// Backend checks for a newer release, downloads its installer and relaunches
// into the installed build.
type Backend interface {
	Enabled() bool
	SetMirror(mirror string)
	Check(ctx context.Context) (*Candidate, error)
	Relaunch()
}

type httpStatusError struct {
	code int
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("HTTP %d", e.code)
}

// ReleaseBackend implements Backend against GitHub releases and their mirror
// proxies.
type ReleaseBackend struct {
	mu        sync.RWMutex
	client    *http.Client
	mirror    string
	setupPath string
}

// NewReleaseBackend returns a ReleaseBackend using the default update HTTP
// client.
func NewReleaseBackend() *ReleaseBackend {
	return &ReleaseBackend{client: newHTTPClient()}
}

// Enabled reports whether the running build can update itself in place.
func (b *ReleaseBackend) Enabled() bool { return mygo.Updater.Enabled() }

// SetMirror sets the optional custom mirror prefix.
func (b *ReleaseBackend) SetMirror(mirror string) {
	b.mu.Lock()
	b.mirror = strings.TrimSpace(mirror)
	b.mu.Unlock()
}

func (b *ReleaseBackend) currentMirror() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.mirror
}

func (b *ReleaseBackend) takeSetupPath() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	path := b.setupPath
	b.setupPath = ""
	return path
}

func (b *ReleaseBackend) setSetupPath(path string) {
	b.mu.Lock()
	previous := b.setupPath
	b.setupPath = path
	b.mu.Unlock()
	if previous != "" && previous != path {
		_ = os.Remove(previous)
	}
}

// Check returns a candidate when the latest release is newer than this build,
// or nil when the build is current.
func (b *ReleaseBackend) Check(ctx context.Context) (*Candidate, error) {
	mirror := b.currentMirror()
	release, err := fetchLatestRelease(ctx, b.client, mirror)
	if err != nil {
		return nil, err
	}
	latest := strings.TrimPrefix(strings.TrimSpace(release.TagName), "v")
	if latest == "" || CompareVersions(latest, version.Version) <= 0 {
		return nil, nil
	}
	assetURL, assetSize := release.setupAsset()
	if assetURL == "" {
		assetURL = githubReleaseDownload + strings.TrimSpace(release.TagName) + "/" + setupAssetName
	}
	candidate := &Candidate{Version: latest, Notes: release.Body}
	candidate.Install = func(runCtx context.Context, progress Progress) error {
		// Remove a previously downloaded installer before fetching a new one
		// so temp installers do not pile up across retries.
		if previous := b.takeSetupPath(); previous != "" {
			_ = os.Remove(previous)
		}
		path, err := downloadSetupInstall(runCtx, b.client, b.currentMirror(), assetURL, assetSize, progress)
		if err != nil {
			return err
		}
		b.setSetupPath(path)
		return nil
	}
	return candidate, nil
}

// Relaunch starts the downloaded setup program silently and quits this app so
// the installer can replace it.
func (b *ReleaseBackend) Relaunch() {
	b.mu.RLock()
	setupPath := b.setupPath
	b.mu.RUnlock()
	if setupPath == "" {
		return
	}
	cmd := exec.Command(setupPath, "/S", "--wait-pid="+strconv.Itoa(os.Getpid()))
	cmd.Dir = filepath.Dir(setupPath)
	if err := cmd.Start(); err != nil {
		return
	}
	mygo.App.Quit()
}

func newHTTPClient() *http.Client {
	transport := &http.Transport{
		Proxy: proxyFunc,
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: updateHeaderTimeout,
		IdleConnTimeout:       30 * time.Second,
	}
	return &http.Client{Transport: transport}
}

type githubRelease struct {
	TagName string               `json:"tag_name"`
	Body    string               `json:"body"`
	Assets  []githubReleaseAsset `json:"assets"`
}

type githubReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

func (r *githubRelease) setupAsset() (string, int64) {
	for _, asset := range r.Assets {
		if strings.EqualFold(asset.Name, setupAssetName) {
			return asset.BrowserDownloadURL, asset.Size
		}
	}
	return "", 0
}

func fetchLatestRelease(ctx context.Context, client *http.Client, mirror string) (*githubRelease, error) {
	// Run the GitHub API probe and the parallel tag redirect race together so
	// a rate-limited or blocked API never delays fallback by a full timeout.
	raceCtx, cancelRace := context.WithCancel(ctx)
	defer cancelRace()

	type tagResult struct {
		tag string
		err error
	}
	tagCh := make(chan tagResult, 1)
	go func() {
		tag, err := fetchLatestReleaseTag(raceCtx, client, mirror)
		tagCh <- tagResult{tag: tag, err: err}
	}()

	release, apiErr := fetchReleaseFromAPI(raceCtx, client)
	if apiErr == nil || errors.Is(apiErr, ErrNoUpdatePublished) {
		cancelRace()
		return release, apiErr
	}
	res := <-tagCh
	if res.err == nil && res.tag != "" {
		return &githubRelease{TagName: res.tag}, nil
	}
	return nil, apiErr
}

func fetchReleaseFromAPI(ctx context.Context, client *http.Client) (*githubRelease, error) {
	attemptCtx, cancel := context.WithTimeout(ctx, updateProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, githubAPIReleaseLatest, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "frthink-updater")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNoUpdatePublished
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &httpStatusError{code: resp.StatusCode}
	}
	var release githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, updateMaxReleaseBytes)).Decode(&release); err != nil {
		return nil, err
	}
	if strings.TrimSpace(release.TagName) == "" {
		return nil, errors.New("更新信息缺少版本号")
	}
	return &release, nil
}

func fetchLatestReleaseTag(ctx context.Context, client *http.Client, mirror string) (string, error) {
	candidates := orderedCandidates(mirror, githubWebReleasesLatest)
	if len(candidates) == 0 {
		return "", errors.New("没有可用的更新通道")
	}
	// If the author configured a custom mirror, honor it before racing fallbacks.
	if strings.TrimSpace(mirror) != "" {
		if tag, err := fetchReleaseTagOnce(ctx, client, candidates[0].url); err == nil && tag != "" {
			return tag, nil
		}
		candidates = candidates[1:]
		if len(candidates) == 0 {
			return "", errors.New("更新地址未返回版本信息")
		}
	}

	raceCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type outcome struct {
		tag string
		err error
	}
	results := make(chan outcome, len(candidates))
	var wg sync.WaitGroup
	for _, item := range candidates {
		wg.Go(func() {
			tag, err := fetchReleaseTagOnce(raceCtx, client, item.url)
			if err == nil && tag == "" {
				err = errors.New("更新地址未返回版本信息")
			}
			results <- outcome{tag: tag, err: err}
		})
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	var lastErr error
	for res := range results {
		if res.err == nil && res.tag != "" {
			cancel()
			return res.tag, nil
		}
		if res.err != nil {
			lastErr = res.err
		}
	}
	if lastErr == nil {
		lastErr = errors.New("没有可用的更新通道")
	}
	return "", lastErr
}

func fetchReleaseTagOnce(ctx context.Context, client *http.Client, url string) (string, error) {
	noRedirect := *client
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	attemptCtx, cancel := context.WithTimeout(ctx, updateProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "frthink-updater")
	resp, err := noRedirect.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	return releaseTagFromLocation(resp.Header.Get("Location")), nil
}

func releaseTagFromLocation(location string) string {
	if location == "" {
		return ""
	}
	for _, marker := range []string{"/releases/tag/", "/tag/"} {
		if _, rest, ok := strings.Cut(location, marker); ok {
			if cut := strings.IndexAny(rest, "/?#"); cut >= 0 {
				rest = rest[:cut]
			}
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

// CompareVersions compares two dotted version strings, ignoring a leading "v"
// and pre-release or build metadata, and returns -1, 0 or 1.
func CompareVersions(a, b string) int {
	parse := func(v string) []int {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		v, _, _ = strings.Cut(v, "-")
		v, _, _ = strings.Cut(v, "+")
		parts := strings.Split(v, ".")
		out := make([]int, len(parts))
		for i, part := range parts {
			out[i], _ = strconv.Atoi(part)
		}
		return out
	}
	av, bv := parse(a), parse(b)
	for i := range max(len(av), len(bv)) {
		var x, y int
		if i < len(av) {
			x = av[i]
		}
		if i < len(bv) {
			y = bv[i]
		}
		if c := cmp.Compare(x, y); c != 0 {
			return c
		}
	}
	return 0
}

type mirrorCandidate struct {
	prefix string
	url    string
}

func orderedCandidates(custom string, rawURL string) []mirrorCandidate {
	prefixes := updateMirrorPrefixes(custom)
	candidates := make([]mirrorCandidate, 0, len(prefixes)+1)
	for _, prefix := range prefixes {
		candidates = append(candidates, mirrorCandidate{
			prefix: prefix,
			url:    applyMirrorPrefix(prefix, rawURL),
		})
	}
	// Keep direct GitHub last so mainland users do not block on a timed-out
	// direct socket before trying mirrors.
	candidates = append(candidates, mirrorCandidate{prefix: "", url: rawURL})
	return candidates
}

func updateMirrorPrefixes(custom string) []string {
	trimmed := strings.TrimSpace(custom)
	out := make([]string, 0, len(defaultGitHubMirrors)+1)
	if trimmed != "" {
		out = append(out, trimmed)
	}
	for _, m := range defaultGitHubMirrors {
		if m != trimmed {
			out = append(out, m)
		}
	}
	return out
}

func applyMirrorPrefix(prefix, rawURL string) string {
	if prefix == "" {
		return rawURL
	}
	if strings.Contains(prefix, "{url}") {
		return strings.ReplaceAll(prefix, "{url}", rawURL)
	}
	return strings.TrimRight(prefix, "/") + "/" + rawURL
}

func downloadSetupInstall(ctx context.Context, client *http.Client, mirror, rawURL string, knownSize int64, progress Progress) (string, error) {
	if knownSize > updateMaxSetupBytes {
		return "", fmt.Errorf("更新安装程序超过大小上限")
	}
	dlCtx, cancelDL := context.WithTimeout(ctx, updateDownloadTimeout)
	defer cancelDL()

	candidates := orderedCandidates(mirror, rawURL)
	var lastErr error

	// Honor an explicit custom mirror first; fall through to parallel racing if it fails.
	if strings.TrimSpace(mirror) != "" && len(candidates) > 0 {
		path, err := downloadSetupFile(dlCtx, client, candidates[0].url, knownSize, progress, len(candidates) > 1)
		if err == nil {
			return path, nil
		}
		lastErr = err
		if dlCtx.Err() != nil {
			return "", lastErr
		}
		candidates = candidates[1:]
	}

	// With a system proxy active, direct GitHub usually beats public mirrors.
	// Try it once while mirrors remain as fallback before racing them.
	if len(candidates) > 1 && hasActiveProxy(client, rawURL) {
		path, err := downloadSetupFile(dlCtx, client, rawURL, knownSize, progress, true)
		if err == nil {
			return path, nil
		}
		lastErr = err
		if dlCtx.Err() != nil {
			return "", lastErr
		}
		candidates = slices.DeleteFunc(candidates, func(c mirrorCandidate) bool {
			return c.prefix == ""
		})
	}

	remaining := candidates
	for len(remaining) > 0 && dlCtx.Err() == nil {
		winnerIdx, resp, cancelWinner, err := openFastestSetupResponse(dlCtx, client, remaining)
		if err != nil {
			lastErr = err
			break
		}
		path, err := streamSetupResponse(dlCtx, resp, cancelWinner, knownSize, progress, len(remaining) > 1)
		if err == nil {
			return path, nil
		}
		lastErr = err
		// Drop the failed/stalled channel and race the remaining channels.
		remaining = slices.Delete(remaining, winnerIdx, winnerIdx+1)
	}
	if lastErr == nil {
		lastErr = errors.New("没有可用的更新通道")
	}
	return "", lastErr
}

// openFastestSetupResponse races direct GitHub and mirror candidates until the
// first healthy 2xx response arrives, then cancels all slower attempts.
func openFastestSetupResponse(ctx context.Context, client *http.Client, candidates []mirrorCandidate) (int, *http.Response, context.CancelFunc, error) {
	type opened struct {
		index  int
		resp   *http.Response
		cancel context.CancelFunc
		err    error
	}

	results := make(chan opened, len(candidates))
	cancels := make([]context.CancelFunc, len(candidates))
	for i, item := range candidates {
		reqCtx, reqCancel := context.WithCancel(ctx)
		cancels[i] = reqCancel
		go func(idx int, targetURL string, c context.Context, outerCancel context.CancelFunc) {
			resp, cancel, err := openSetupRequest(c, client, targetURL)
			if err != nil {
				outerCancel()
				results <- opened{index: idx, err: err}
				return
			}
			results <- opened{index: idx, resp: resp, cancel: cancel}
		}(i, item.url, reqCtx, reqCancel)
	}

	var lastErr error
	pending := len(candidates)
	for pending > 0 {
		res := <-results
		pending--
		if res.err == nil && res.resp != nil {
			for i, cancel := range cancels {
				if i != res.index {
					cancel()
				}
			}
			go func(left int) {
				for range left {
					extra := <-results
					if extra.resp != nil {
						_ = extra.resp.Body.Close()
					}
					if extra.cancel != nil {
						extra.cancel()
					}
				}
			}(pending)
			return res.index, res.resp, res.cancel, nil
		}
		if res.err != nil {
			lastErr = res.err
		}
	}
	if lastErr == nil {
		lastErr = errors.New("没有可用的更新通道")
	}
	return -1, nil, nil, lastErr
}

func downloadSetupFile(ctx context.Context, client *http.Client, url string, knownSize int64, progress Progress, abortOnSlow bool) (string, error) {
	if knownSize > updateMaxSetupBytes {
		return "", fmt.Errorf("更新安装程序超过大小上限")
	}
	resp, cancel, err := openSetupRequest(ctx, client, url)
	if err != nil {
		return "", err
	}
	return streamSetupResponse(ctx, resp, cancel, knownSize, progress, abortOnSlow)
}

// openSetupRequest starts one setup download attempt with the shared header
// timeout, user agent, 2xx status check and size limit. The returned cancel
// must be called to release the request context once the response is done.
func openSetupRequest(ctx context.Context, client *http.Client, url string) (*http.Response, context.CancelFunc, error) {
	reqCtx, cancel := context.WithCancel(ctx)
	headerTimer := time.AfterFunc(updateHeaderTimeout, cancel)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		headerTimer.Stop()
		cancel()
		return nil, nil, err
	}
	req.Header.Set("User-Agent", "frthink-updater")
	resp, err := client.Do(req)
	headerTimer.Stop()
	if err != nil {
		cancel()
		return nil, nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = resp.Body.Close()
		cancel()
		return nil, nil, &httpStatusError{code: resp.StatusCode}
	}
	if resp.ContentLength > updateMaxSetupBytes {
		_ = resp.Body.Close()
		cancel()
		return nil, nil, fmt.Errorf("更新安装程序超过大小上限")
	}
	return resp, cancel, nil
}

func streamSetupResponse(parentCtx context.Context, resp *http.Response, cancel context.CancelFunc, knownSize int64, progress Progress, abortOnSlow bool) (string, error) {
	defer func() {
		_ = resp.Body.Close()
		if cancel != nil {
			cancel()
		}
	}()
	file, err := os.CreateTemp("", "FrthinkSetup-*.exe")
	if err != nil {
		return "", err
	}
	path := file.Name()
	keep := false
	defer func() {
		if !keep {
			_ = file.Close()
			_ = os.Remove(path)
		}
	}()
	total := resp.ContentLength
	if total <= 0 {
		total = knownSize
	}
	if progress != nil {
		progress(0, total)
	}
	stallTimer := time.AfterFunc(updateStallTimeout, func() {
		if cancel != nil {
			cancel()
		}
	})
	defer stallTimer.Stop()

	started := time.Now()
	var downloaded atomic.Int64
	var slowAborted atomic.Bool
	if abortOnSlow {
		slowTimer := time.AfterFunc(updateSlowGrace, func() {
			if channelTooSlow(updateSlowGrace, downloaded.Load()) {
				slowAborted.Store(true)
				if cancel != nil {
					cancel()
				}
			}
		})
		defer slowTimer.Stop()
	}

	limited := io.LimitReader(resp.Body, updateMaxSetupBytes+1)
	buf := make([]byte, 32<<10)
	lastReport := time.Now()
	for {
		n, readErr := limited.Read(buf)
		if n > 0 {
			stallTimer.Reset(updateStallTimeout)
			downloaded.Add(int64(n))
			current := downloaded.Load()
			if current > updateMaxSetupBytes {
				return "", fmt.Errorf("更新安装程序超过大小上限")
			}
			if abortOnSlow && channelTooSlow(time.Since(started), current) {
				slowAborted.Store(true)
				if cancel != nil {
					cancel()
				}
				return "", errUpdateChannelTooSlow
			}
			if _, err := file.Write(buf[:n]); err != nil {
				return "", err
			}
			now := time.Now()
			if progress != nil && (now.Sub(lastReport) >= updateProgressInterval || (total > 0 && current == total)) {
				progress(current, total)
				lastReport = now
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			if slowAborted.Load() {
				return "", errUpdateChannelTooSlow
			}
			if parentCtx.Err() == nil && errors.Is(readErr, context.Canceled) {
				return "", errors.New("下载通道长时间无响应")
			}
			return "", readErr
		}
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	keep = true
	if progress != nil {
		progress(downloaded.Load(), total)
	}
	return path, nil
}

func channelTooSlow(elapsed time.Duration, downloaded int64) bool {
	return elapsed >= updateSlowGrace && downloaded*int64(time.Second) < updateMinBytesPerSec*int64(elapsed)
}
