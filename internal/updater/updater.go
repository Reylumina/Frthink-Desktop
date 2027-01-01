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
	githubRepo             = "Reylumina/Frthink-Desktop"
	downloadBaseURL        = "https://github.com/" + githubRepo + "/releases/download/"
	defaultReleasePageURL  = "https://github.com/" + githubRepo + "/releases/latest"
	defaultReleaseAPIURL   = "https://api.github.com/repos/" + githubRepo + "/releases/latest"
	defaultManifestBaseURL = downloadBaseURL
	setupAssetName         = "FrthinkSetup.exe"
	probeTimeout           = 6 * time.Second
	maxReleaseBytes        = 1 << 20
)

var (
	errRateLimited = errors.New("GitHub API 触发频率限制 (HTTP 403)，请稍后重试或配置镜像/代理")
	errUpdateBusy  = errors.New("已有更新安装或重启正在进行")
)

// ErrNoUpdatePublished reports that the release API has no published release.
var ErrNoUpdatePublished = errors.New("no release published")

// Progress receives the installer bytes downloaded so far and the trusted
// total size from release metadata.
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

type updateRuntime struct {
	client                                                  *http.Client
	releaseAPIURL, releasePageURL, manifestBaseURL, tempDir string
	mirrors                                                 []string
	slowGrace                                               time.Duration
	minDownloadRate                                         int64
	hasActiveProxy                                          func(*http.Client, string) bool
	startSetup                                              func(string) error
	quit                                                    func()
	now                                                     func() time.Time
}

func defaultUpdateRuntime() updateRuntime {
	return updateRuntime{
		client: newHTTPClient(), releaseAPIURL: defaultReleaseAPIURL, releasePageURL: defaultReleasePageURL, manifestBaseURL: defaultManifestBaseURL,
		tempDir: os.TempDir(), mirrors: []string{defaultGitHubMirror}, slowGrace: defaultSlowGrace, minDownloadRate: defaultMinDownloadRate,
		hasActiveProxy: requestUsesProxy, now: time.Now, startSetup: func(path string) error { return newSetupCommand(path).Start() }, quit: mygo.App.Quit,
	}
}

type httpStatusError struct {
	code int
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("HTTP %d", e.code)
}

type jobState uint8

const (
	jobIdle jobState = iota
	jobDownloading
	jobStaged
	jobRelaunching
)

// updateJob is the sole owner of one update lifecycle under ReleaseBackend.mu.
type updateJob struct {
	state  jobState
	staged *stagedSetup
	cancel context.CancelFunc
}

func (j *updateJob) resetLocked() {
	if j.cancel != nil {
		j.cancel()
		j.cancel = nil
	}
	if j.staged != nil {
		j.staged.remove()
		j.staged = nil
	}
	j.state = jobIdle
}

// ReleaseBackend implements Backend against GitHub releases and their mirror
// proxies.
type ReleaseBackend struct {
	mu      sync.RWMutex
	runtime updateRuntime
	mirror  string
	job     updateJob
}

// NewReleaseBackend returns a ReleaseBackend using the real platform runtime.
func NewReleaseBackend() *ReleaseBackend {
	return newReleaseBackend(defaultUpdateRuntime())
}

func newReleaseBackend(rt updateRuntime) *ReleaseBackend {
	return &ReleaseBackend{runtime: rt}
}

// Enabled reports whether the running build can update itself in place.
func (b *ReleaseBackend) Enabled() bool {
	return mygo.Updater.Enabled()
}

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

// Check returns a candidate when the latest release is newer than this build,
// or nil when the build is current.
func (b *ReleaseBackend) Check(ctx context.Context) (*Candidate, error) {
	mirror := b.currentMirror()
	release, err := b.runtime.fetchLatestRelease(ctx, mirror)
	if err != nil {
		return nil, err
	}
	tag := strings.TrimSpace(release.TagName)
	latest := strings.TrimPrefix(tag, "v")
	if latest == "" || CompareVersions(latest, version.Version) <= 0 {
		return nil, nil
	}
	source, err := b.runtime.resolveSetupSource(ctx, release, latest)
	if err != nil {
		return nil, err
	}
	candidate := &Candidate{Version: latest, Notes: release.Body}
	candidate.Install = func(runCtx context.Context, progress Progress) error {
		return b.install(runCtx, source, progress)
	}
	return candidate, nil
}

func (b *ReleaseBackend) install(ctx context.Context, source setupSource, progress Progress) error {
	b.mu.Lock()
	if b.job.state != jobIdle && b.job.state != jobStaged {
		b.mu.Unlock()
		return errUpdateBusy
	}
	b.job.resetLocked()
	staged, err := newStagedSetup(b.runtime.tempDir)
	if err != nil {
		b.mu.Unlock()
		return err
	}
	jobCtx, cancel := context.WithCancel(ctx)
	b.job.cancel, b.job.staged, b.job.state = cancel, staged, jobDownloading
	b.mu.Unlock()
	cleanupStaleSetupFiles(b.runtime.tempDir, b.runtime.now())
	err = b.runtime.downloadInto(jobCtx, staged, b.currentMirror(), source, progress)
	b.mu.Lock()
	if err != nil {
		b.job.resetLocked()
	} else {
		b.job.cancel()
		b.job.state = jobStaged
	}
	b.mu.Unlock()
	return err
}

func (rt updateRuntime) resolveSetupSource(ctx context.Context, release *releaseInfo, latest string) (setupSource, error) {
	tag := strings.TrimSpace(release.TagName)
	asset, ok := release.setupAsset()
	assetURL := strings.TrimSpace(asset.BrowserDownloadURL)
	if assetURL == "" {
		assetURL = downloadBaseURL + tag + "/" + setupAssetName
	}
	if !ok || asset.Size <= 0 {
		return setupSource{}, errSetupSizeMissing
	}
	if asset.Size > maxSetupBytes {
		return setupSource{}, errors.New("更新安装程序超过大小上限")
	}
	var (
		digest setupDigest
		err    error
	)
	if raw := strings.TrimSpace(asset.Digest); raw != "" {
		digest, err = parseReleaseDigest(raw)
	} else {
		digest, err = rt.fetchSetupManifest(ctx, rt.manifestBaseURL+tag+"/"+setupManifestName)
	}
	if err != nil {
		return setupSource{}, err
	}
	return newSetupSource(latest, assetURL, asset.Size, digest)
}

// Relaunch starts the downloaded setup program silently and quits this app so
// the installer can replace it.
func (b *ReleaseBackend) Relaunch() error {
	b.mu.Lock()
	if b.job.state == jobIdle {
		b.mu.Unlock()
		return errors.New("尚未下载更新安装程序，请重新下载")
	}
	if b.job.state != jobStaged {
		b.mu.Unlock()
		return errUpdateBusy
	}
	b.job.state = jobRelaunching
	staged := b.job.staged
	b.mu.Unlock()

	artifact, err := verifySetup(staged.root, staged.name, staged.source)
	if err != nil {
		b.mu.Lock()
		b.job.resetLocked()
		b.mu.Unlock()
		return err
	}
	defer artifact.Close()

	b.mu.Lock()
	info, statErr := staged.root.Stat(staged.name)
	if statErr != nil || !os.SameFile(artifact.info, info) ||
		info.Size() != artifact.info.Size() || !info.ModTime().Equal(artifact.info.ModTime()) {
		b.job.resetLocked()
		b.mu.Unlock()
		if statErr != nil {
			return fmt.Errorf("读取更新安装程序失败：%w", statErr)
		}
		return errors.New("更新安装程序在验证后发生变化")
	}
	path := staged.path
	b.mu.Unlock()

	if err := b.runtime.startSetup(path); err != nil {
		b.mu.Lock()
		b.job.state = jobStaged
		b.mu.Unlock()
		return fmt.Errorf("启动更新安装程序失败：%w", err)
	}
	b.mu.Lock()
	staged.remove()
	b.job.staged = nil
	b.mu.Unlock()
	b.runtime.quit()
	return nil
}

func newSetupCommand(path string) *exec.Cmd {
	cmd := exec.Command(path, "/S", "--wait-pid="+strconv.Itoa(os.Getpid()))
	cmd.Dir = filepath.Dir(path)
	return cmd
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
	Digest             string `json:"digest"`
}

func (r *releaseInfo) setupAsset() (releaseAsset, bool) {
	for _, asset := range r.Assets {
		if strings.EqualFold(asset.Name, setupAssetName) {
			return asset, true
		}
	}
	return releaseAsset{}, false
}

func (rt updateRuntime) fetchLatestRelease(ctx context.Context, mirror string) (*releaseInfo, error) {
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
		tag, err := rt.fetchLatestReleaseTag(raceCtx, mirror)
		tagCh <- tagResult{tag: tag, err: err}
	}()

	release, apiErr := rt.fetchReleaseFromAPI(raceCtx)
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

func (rt updateRuntime) fetchReleaseFromAPI(ctx context.Context) (*releaseInfo, error) {
	attemptCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, rt.releaseAPIURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "frthink-updater")
	resp, err := rt.client.Do(req)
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

func (rt updateRuntime) fetchLatestReleaseTag(ctx context.Context, mirror string) (string, error) {
	candidates := orderedMirrors(mirror, rt.releasePageURL, rt.mirrors)
	if len(candidates) == 0 {
		return "", errors.New("没有可用的更新通道")
	}
	// If the author configured a custom mirror, honor it before racing fallbacks.
	if strings.TrimSpace(mirror) != "" {
		if tag, err := fetchReleaseTagOnce(ctx, rt.client, candidates[0].url); err == nil && tag != "" {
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
			tag, err := fetchReleaseTagOnce(ctx, rt.client, item.url)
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

	race := &raceState[T]{
		results: make(chan raceOutcome[T], len(attempts)),
		cancels: make([]context.CancelFunc, len(attempts)),
	}
	for i, attempt := range attempts {
		attemptCtx, cancel := context.WithCancel(ctx)
		race.cancels[i] = cancel
		race.wg.Go((&raceJob[T]{race: race, ctx: attemptCtx, index: i, attempt: attempt}).run)
	}
	return race.collect(cleanup)
}

type raceOutcome[T any] struct {
	index int
	value T
	err   error
}

// raceState tracks the attempts launched by raceFirst and the shared result
// channel they report to.
type raceState[T any] struct {
	results chan raceOutcome[T]
	cancels []context.CancelFunc
	wg      sync.WaitGroup
}

type raceJob[T any] struct {
	race    *raceState[T]
	ctx     context.Context
	index   int
	attempt func(context.Context) (T, error)
}

func (j *raceJob[T]) run() {
	value, err := j.attempt(j.ctx)
	j.race.results <- raceOutcome[T]{index: j.index, value: value, err: err}
}

func (r *raceState[T]) collect(cleanup func(T)) (int, T, context.CancelFunc, error) {
	var zero T
	var lastErr error
	for pending := len(r.cancels); pending > 0; pending-- {
		res := <-r.results
		if res.err == nil {
			return r.finish(res, pending, cleanup)
		}
		lastErr = res.err
	}
	for _, cancel := range r.cancels {
		cancel()
	}
	r.wg.Wait()
	if lastErr == nil {
		lastErr = errors.New("没有可用的更新通道")
	}
	return -1, zero, nil, lastErr
}

func (r *raceState[T]) finish(winner raceOutcome[T], pending int, cleanup func(T)) (int, T, context.CancelFunc, error) {
	for i, cancel := range r.cancels {
		if i != winner.index {
			cancel()
		}
	}
	for range pending - 1 {
		discarded := <-r.results
		if discarded.err == nil && cleanup != nil {
			cleanup(discarded.value)
		}
	}
	r.wg.Wait()
	return winner.index, winner.value, r.cancels[winner.index], nil
}
