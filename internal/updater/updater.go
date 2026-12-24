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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"frthink/internal/version"
)

const (
	githubRepo      = "Reylumina/Frthink-Desktop"
	releasePageURL  = "https://github.com/" + githubRepo + "/releases/latest"
	downloadBaseURL = "https://github.com/" + githubRepo + "/releases/download/"
	setupAssetName  = "FrthinkSetup.exe"
	probeTimeout    = 6 * time.Second
	maxReleaseBytes = 1 << 20
)

var (
	releaseAPIURL  = "https://api.github.com/repos/" + githubRepo + "/releases/latest"
	errRateLimited = errors.New("GitHub API 触发频率限制 (HTTP 403)，请稍后重试或配置镜像/代理")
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
	Relaunch() error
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
		assetURL = downloadBaseURL + strings.TrimSpace(release.TagName) + "/" + setupAssetName
	}
	candidate := &Candidate{Version: latest, Notes: release.Body}
	candidate.Install = func(runCtx context.Context, progress Progress) error {
		// Remove a previously downloaded installer before fetching a new one
		// so temp installers do not pile up across retries.
		if previous := b.takeSetupPath(); previous != "" {
			_ = os.Remove(previous)
		}
		cleanupStaleSetupFiles(os.TempDir(), time.Now())
		path, err := downloadSetup(runCtx, b.client, b.currentMirror(), assetURL, assetSize, progress)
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
func (b *ReleaseBackend) Relaunch() error {
	b.mu.RLock()
	setupPath := b.setupPath
	b.mu.RUnlock()
	if setupPath == "" {
		return errors.New("尚未下载更新安装程序，请重新下载")
	}
	cmd := exec.Command(setupPath, "/S", "--wait-pid="+strconv.Itoa(os.Getpid()))
	cmd.Dir = filepath.Dir(setupPath)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动更新安装程序失败：%w", err)
	}
	mygo.App.Quit()
	return nil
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
		ResponseHeaderTimeout: headerTimeout,
		IdleConnTimeout:       30 * time.Second,
	}
	return &http.Client{Transport: transport}
}

type releaseInfo struct {
	TagName string         `json:"tag_name"`
	Body    string         `json:"body"`
	Assets  []releaseAsset `json:"assets"`
}

type releaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

func (r *releaseInfo) setupAsset() (string, int64) {
	for _, asset := range r.Assets {
		if strings.EqualFold(asset.Name, setupAssetName) {
			return asset.BrowserDownloadURL, asset.Size
		}
	}
	return "", 0
}

func fetchLatestRelease(ctx context.Context, client *http.Client, mirror string) (*releaseInfo, error) {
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
		return &releaseInfo{TagName: res.tag}, nil
	}
	return nil, apiErr
}

func fetchReleaseFromAPI(ctx context.Context, client *http.Client) (*releaseInfo, error) {
	attemptCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, releaseAPIURL, nil)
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
	if resp.StatusCode == http.StatusForbidden {
		return nil, errRateLimited
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &httpStatusError{code: resp.StatusCode}
	}
	var release releaseInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxReleaseBytes)).Decode(&release); err != nil {
		return nil, err
	}
	if strings.TrimSpace(release.TagName) == "" {
		return nil, errors.New("更新信息缺少版本号")
	}
	return &release, nil
}

func fetchLatestReleaseTag(ctx context.Context, client *http.Client, mirror string) (string, error) {
	candidates := orderedMirrors(mirror, releasePageURL)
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

	attempts := make([]func(context.Context) (string, error), len(candidates))
	for i, item := range candidates {
		attempts[i] = func(ctx context.Context) (string, error) {
			tag, err := fetchReleaseTagOnce(ctx, client, item.url)
			if err == nil && tag == "" {
				return "", errors.New("更新地址未返回版本信息")
			}
			return tag, err
		}
	}
	_, tag, release, err := raceFirst(ctx, attempts, nil)
	if release != nil {
		defer release()
	}
	return tag, err
}

func fetchReleaseTagOnce(ctx context.Context, client *http.Client, url string) (string, error) {
	noRedirect := *client
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	attemptCtx, cancel := context.WithTimeout(ctx, probeTimeout)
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

// raceFirst runs attempts concurrently and returns the first successful value.
// Each attempt receives its own context. Losing contexts are canceled, every
// late outcome is drained, and cleanup runs for any unchosen successful value
// before this function returns. The returned cancel releases the winning
// attempt's context and must be called once its value is no longer needed.
func raceFirst[T any](
	ctx context.Context,
	attempts []func(context.Context) (T, error),
	cleanup func(T),
) (int, T, context.CancelFunc, error) {
	var zero T
	if len(attempts) == 0 {
		return -1, zero, nil, errors.New("没有可用的更新通道")
	}

	type outcome struct {
		index int
		value T
		err   error
	}
	results := make(chan outcome, len(attempts))
	cancels := make([]context.CancelFunc, len(attempts))
	var wg sync.WaitGroup
	for i, attempt := range attempts {
		attemptCtx, cancel := context.WithCancel(ctx)
		cancels[i] = cancel
		wg.Go(func() {
			value, err := attempt(attemptCtx)
			results <- outcome{index: i, value: value, err: err}
		})
	}

	var lastErr error
	for pending := len(attempts); pending > 0; pending-- {
		res := <-results
		if res.err == nil {
			for i, cancel := range cancels {
				if i != res.index {
					cancel()
				}
			}
			for range pending - 1 {
				discarded := <-results
				if discarded.err == nil && cleanup != nil {
					cleanup(discarded.value)
				}
			}
			wg.Wait()
			return res.index, res.value, cancels[res.index], nil
		}
		lastErr = res.err
	}
	for _, cancel := range cancels {
		cancel()
	}
	wg.Wait()
	if lastErr == nil {
		lastErr = errors.New("没有可用的更新通道")
	}
	return -1, zero, nil, lastErr
}
