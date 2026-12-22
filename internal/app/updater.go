package app

import (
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
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"frthink/internal/kit"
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

// autoUpdateCheckDelay keeps the launch check out of the first paint.
var autoUpdateCheckDelay = 3 * time.Second

var errNoUpdatePublished = errors.New("no release published")

type updateHTTPStatusError struct {
	code int
}

func (e *updateHTTPStatusError) Error() string {
	return fmt.Sprintf("HTTP %d", e.code)
}

type updateStage int

const (
	updateStageIdle updateStage = iota
	updateStageChecking
	updateStageUpToDate
	updateStageUnsupported
	updateStageAvailable
	updateStageDownloading
	updateStageReady
	updateStageError
)

type updateCandidate struct {
	version string
	notes   string
	install func(ctx context.Context, progress func(downloaded, total int64)) error
}

type updateBackend interface {
	Enabled() bool
	SetMirror(mirror string)
	Check(ctx context.Context) (*updateCandidate, error)
	Relaunch()
}

type releaseUpdateBackend struct {
	mu        sync.RWMutex
	client    *http.Client
	mirror    string
	setupPath string
}

func (b *releaseUpdateBackend) Enabled() bool { return mygo.Updater.Enabled() }

func (b *releaseUpdateBackend) SetMirror(mirror string) {
	b.mu.Lock()
	b.mirror = strings.TrimSpace(mirror)
	b.mu.Unlock()
}

func (b *releaseUpdateBackend) currentMirror() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.mirror
}

func (b *releaseUpdateBackend) takeSetupPath() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	path := b.setupPath
	b.setupPath = ""
	return path
}

func (b *releaseUpdateBackend) setSetupPath(path string) {
	b.mu.Lock()
	previous := b.setupPath
	b.setupPath = path
	b.mu.Unlock()
	if previous != "" && previous != path {
		_ = os.Remove(previous)
	}
}

func (b *releaseUpdateBackend) Check(ctx context.Context) (*updateCandidate, error) {
	mirror := b.currentMirror()
	release, err := fetchLatestRelease(ctx, b.client, mirror)
	if err != nil {
		return nil, err
	}
	latest := strings.TrimPrefix(strings.TrimSpace(release.TagName), "v")
	if latest == "" || compareUpdateVersions(latest, version.Version) <= 0 {
		return nil, nil
	}
	assetURL, assetSize := release.setupAsset()
	if assetURL == "" {
		assetURL = githubReleaseDownload + strings.TrimSpace(release.TagName) + "/" + setupAssetName
	}
	candidate := &updateCandidate{version: latest, notes: release.Body}
	candidate.install = func(runCtx context.Context, progress func(downloaded, total int64)) error {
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

func (b *releaseUpdateBackend) Relaunch() {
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

type updateUIState struct {
	stage      updateStage
	available  *updateCandidate
	downloaded int64
	total      int64
	errText    string
	cancel     context.CancelFunc
	backend    updateBackend
}

func newUpdateHTTPClient() *http.Client {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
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

func (a *App) updater() updateBackend {
	if a.update.backend != nil {
		return a.update.backend
	}
	a.update.backend = &releaseUpdateBackend{client: newUpdateHTTPClient()}
	return a.update.backend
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
	if apiErr == nil || errors.Is(apiErr, errNoUpdatePublished) {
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
		return nil, errNoUpdatePublished
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &updateHTTPStatusError{code: resp.StatusCode}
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

func compareUpdateVersions(a, b string) int {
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
	for i := 0; i < len(av) || i < len(bv); i++ {
		var x, y int
		if i < len(av) {
			x = av[i]
		}
		if i < len(bv) {
			y = bv[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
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
	var out []string
	if trimmed := strings.TrimSpace(custom); trimmed != "" {
		out = append(out, trimmed)
	}
	for _, m := range defaultGitHubMirrors {
		if m != strings.TrimSpace(custom) {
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

func downloadSetupInstall(ctx context.Context, client *http.Client, mirror, rawURL string, knownSize int64, progress func(downloaded, total int64)) (string, error) {
	if knownSize > updateMaxSetupBytes {
		return "", fmt.Errorf("更新安装程序超过大小上限")
	}
	dlCtx, cancelDL := context.WithTimeout(ctx, updateDownloadTimeout)
	defer cancelDL()

	candidates := orderedCandidates(mirror, rawURL)
	var lastErr error

	// Honor an explicit custom mirror first; fall through to parallel racing if it fails.
	if strings.TrimSpace(mirror) != "" && len(candidates) > 0 {
		path, err := downloadSetupFile(dlCtx, client, candidates[0].url, knownSize, progress)
		if err == nil {
			return path, nil
		}
		lastErr = err
		if dlCtx.Err() != nil {
			return "", lastErr
		}
		candidates = candidates[1:]
	}

	remaining := candidates
	for len(remaining) > 0 && dlCtx.Err() == nil {
		winnerIdx, resp, cancelWinner, err := openFastestSetupResponse(dlCtx, client, remaining)
		if err != nil {
			lastErr = err
			break
		}
		path, err := streamSetupResponse(dlCtx, resp, cancelWinner, knownSize, progress)
		if err == nil {
			return path, nil
		}
		lastErr = err
		// Drop the failed/stalled channel and race the remaining channels.
		next := make([]mirrorCandidate, 0, len(remaining)-1)
		next = append(next, remaining[:winnerIdx]...)
		next = append(next, remaining[winnerIdx+1:]...)
		remaining = next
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
		go func(idx int, targetURL string, c context.Context, cancel context.CancelFunc) {
			headerTimer := time.AfterFunc(updateHeaderTimeout, cancel)
			req, err := http.NewRequestWithContext(c, http.MethodGet, targetURL, nil)
			if err != nil {
				headerTimer.Stop()
				cancel()
				results <- opened{index: idx, err: err}
				return
			}
			req.Header.Set("User-Agent", "frthink-updater")
			resp, err := client.Do(req)
			headerTimer.Stop()
			if err != nil {
				cancel()
				results <- opened{index: idx, err: err}
				return
			}
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				_ = resp.Body.Close()
				cancel()
				results <- opened{index: idx, err: &updateHTTPStatusError{code: resp.StatusCode}}
				return
			}
			if resp.ContentLength > updateMaxSetupBytes {
				_ = resp.Body.Close()
				cancel()
				results <- opened{index: idx, err: fmt.Errorf("更新安装程序超过大小上限")}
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

func downloadSetupFile(ctx context.Context, client *http.Client, url string, knownSize int64, progress func(downloaded, total int64)) (string, error) {
	if knownSize > updateMaxSetupBytes {
		return "", fmt.Errorf("更新安装程序超过大小上限")
	}
	reqCtx, cancel := context.WithCancel(ctx)
	headerTimer := time.AfterFunc(updateHeaderTimeout, cancel)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		headerTimer.Stop()
		cancel()
		return "", err
	}
	req.Header.Set("User-Agent", "frthink-updater")
	resp, err := client.Do(req)
	headerTimer.Stop()
	if err != nil {
		cancel()
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = resp.Body.Close()
		cancel()
		return "", &updateHTTPStatusError{code: resp.StatusCode}
	}
	if resp.ContentLength > updateMaxSetupBytes {
		_ = resp.Body.Close()
		cancel()
		return "", fmt.Errorf("更新安装程序超过大小上限")
	}
	return streamSetupResponse(ctx, resp, cancel, knownSize, progress)
}

func streamSetupResponse(parentCtx context.Context, resp *http.Response, cancel context.CancelFunc, knownSize int64, progress func(downloaded, total int64)) (string, error) {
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

	limited := io.LimitReader(resp.Body, updateMaxSetupBytes+1)
	buf := make([]byte, 32<<10)
	var downloaded int64
	lastReport := time.Now()
	for {
		n, readErr := limited.Read(buf)
		if n > 0 {
			stallTimer.Reset(updateStallTimeout)
			downloaded += int64(n)
			if downloaded > updateMaxSetupBytes {
				return "", fmt.Errorf("更新安装程序超过大小上限")
			}
			if _, err := file.Write(buf[:n]); err != nil {
				return "", err
			}
			now := time.Now()
			if progress != nil && (now.Sub(lastReport) >= updateProgressInterval || (total > 0 && downloaded == total)) {
				progress(downloaded, total)
				lastReport = now
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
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
		progress(downloaded, total)
	}
	return path, nil
}

func (a *App) startUpdateCheck() { a.runUpdateCheck(false) }

// StartAutoUpdateCheck runs one silent check after launch when the setting
// allows it. Network and API failures leave no visible state; only a newer
// release raises the sidebar notice.
func (a *App) StartAutoUpdateCheck() {
	if a.settings.DisableAutoUpdateCheck || a.update.stage != updateStageIdle || a.closed.Load() {
		return
	}
	if a.updateCheckTimer != nil {
		a.updateCheckTimer.Stop()
		a.updateCheckTimer = nil
	}
	delay := autoUpdateCheckDelay
	if delay <= 0 {
		a.runUpdateCheck(true)
		return
	}
	a.updateCheckTimer = time.AfterFunc(delay, func() {
		a.Update(func() {
			if a.closed.Load() || a.settings.DisableAutoUpdateCheck || a.update.stage != updateStageIdle {
				return
			}
			a.runUpdateCheck(true)
		})
	})
}

// availableUpdateNotice returns the version to advertise in the sidebar, or
// empty when there is no pending update or the author deferred that version.
func (a *App) availableUpdateNotice() string {
	if a.update.available == nil {
		return ""
	}
	if a.update.stage != updateStageAvailable && a.update.stage != updateStageReady {
		return ""
	}
	if a.update.available.version == a.settings.UpdateSkippedVersion {
		return ""
	}
	return a.update.available.version
}

func (a *App) runUpdateCheck(silent bool) {
	if a.update.stage == updateStageChecking || a.update.stage == updateStageDownloading {
		return
	}
	backend := a.updater()
	if !backend.Enabled() {
		if !silent {
			a.update.stage = updateStageUnsupported
			a.update.errText = ""
			a.invalidateSidebar()
			a.Invalidate()
		}
		return
	}
	if a.update.cancel != nil {
		a.update.cancel()
	}
	ctx, cancel := context.WithCancel(a.lifecycleContext())
	a.update.cancel = cancel
	a.update.stage = updateStageChecking
	a.update.errText = ""
	a.update.available = nil
	backend.SetMirror(a.settings.UpdateMirror)
	a.invalidateSidebar()
	a.Invalidate()

	go func() {
		candidate, err := backend.Check(ctx)
		a.Update(func() {
			if ctx.Err() != nil {
				return
			}
			a.update.cancel = nil
			cancel()
			if errors.Is(err, errNoUpdatePublished) || (err == nil && candidate == nil) {
				a.update.stage = updateStageUpToDate
				a.invalidateSidebar()
				a.Invalidate()
				return
			}
			if err != nil {
				if silent {
					a.update.stage = updateStageIdle
					a.update.errText = ""
					a.invalidateSidebar()
					a.Invalidate()
					return
				}
				a.update.stage = updateStageError
				a.update.errText = err.Error()
				a.invalidateSidebar()
				a.Invalidate()
				return
			}
			a.update.stage = updateStageAvailable
			a.update.available = candidate
			a.invalidateSidebar()
			a.Invalidate()
		})
	}()
}

func (a *App) startUpdateInstall() {
	candidate := a.update.available
	if candidate == nil || candidate.install == nil || a.update.stage == updateStageDownloading {
		return
	}
	if a.update.cancel != nil {
		a.update.cancel()
	}
	ctx, cancel := context.WithCancel(a.lifecycleContext())
	a.update.cancel = cancel
	a.update.stage = updateStageDownloading
	a.update.downloaded = 0
	a.update.total = 0
	a.update.errText = ""
	a.invalidateSidebar()
	a.Invalidate()

	go func() {
		err := candidate.install(ctx, func(downloaded, total int64) {
			a.Update(func() {
				if ctx.Err() != nil {
					return
				}
				a.update.downloaded = downloaded
				a.update.total = total
				a.Invalidate()
			})
		})
		a.Update(func() {
			if ctx.Err() != nil {
				return
			}
			a.update.cancel = nil
			cancel()
			if err != nil {
				a.update.stage = updateStageError
				a.update.errText = err.Error()
				a.invalidateSidebar()
				a.Invalidate()
				return
			}
			a.update.stage = updateStageReady
			a.invalidateSidebar()
			a.Invalidate()
		})
	}()
}

func (a *App) settingsUpdateCard() {
	c := ui.Current()
	moduleCard(moduleHead{Title: "软件更新"}, func() {
		settingsValueRow("当前版本", "v"+version.Version)
		autoCheck := !a.settings.DisableAutoUpdateCheck
		settingSwitch(&autoCheck, "启动后自动检查更新", func() {
			a.settings.DisableAutoUpdateCheck = !autoCheck
			a.scheduleSettingsSave()
			a.Invalidate()
		})
		ui.Row().Style(formRowStyle).Children(func() {
			ui.Text("镜像加速").Style(
				style.FontSize(TypeUISize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
				style.Width(72),
				style.NoShrink(true),
			)
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				settingTextInput(&a.settings.UpdateMirror, "镜像加速", "可选，留空自动选择", false, func() {
					a.scheduleSettingsSave()
				})
			})
		})
		if status := a.updateStatusText(); status != "" {
			if a.update.stage == updateStageError {
				kit.ErrorCallout("无法检查更新", a.update.errText, "重试", func() {
					a.startUpdateCheck()
				})
			} else {
				color := deskColor(c, func(p palette) style.Color {
					if a.update.stage == updateStageReady || a.update.stage == updateStageAvailable {
						return p.Accent
					}
					return p.InkMuted
				})
				ui.Text(status).Style(
					style.FontSize(TypeSmallSize),
					style.TextColor(color),
					style.LineHeight(TypeCaptionLine),
				)
			}
		}
		if a.update.available != nil && strings.TrimSpace(a.update.available.notes) != "" {
			ui.Text("更新日志").Style(
				style.FontSize(TypeCaptionSize),
				style.FontWeight(600),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			ui.Watch(c.Theme, func(theme, _ *ui.Theme) {
				a.md.Theme = a.chatMarkdownTheme(theme)
			})
			markdown.View(strings.TrimSpace(a.update.available.notes), &a.md)
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
			switch a.update.stage {
			case updateStageChecking:
				quietButton("正在检查…").Disabled(true)
			case updateStageAvailable:
				primaryButton("立即更新").OnClick(func() {
					a.startUpdateInstall()
				})
				secondaryButton("稍后").OnClick(func() {
					if a.update.available != nil {
						a.settings.UpdateSkippedVersion = a.update.available.version
						a.scheduleSettingsSave()
						a.invalidateSidebar()
						a.Invalidate()
						a.Toast("已暂缓提示 v" + a.update.available.version)
					}
				})
				secondaryButton("重新检查").OnClick(func() {
					a.startUpdateCheck()
				})
			case updateStageDownloading:
				quietButton("正在下载…").Disabled(true)
			case updateStageReady:
				primaryButton("立即重启更新").OnClick(func() {
					a.updater().Relaunch()
				})
			default:
				primaryButton("检查更新").OnClick(func() {
					a.startUpdateCheck()
				})
			}
		})
	})
}

func (a *App) updateStatusText() string {
	switch a.update.stage {
	case updateStageChecking:
		return "正在检查更新…"
	case updateStageUpToDate:
		return "当前已是最新版本"
	case updateStageUnsupported:
		return "当前为便携版或开发版，请前往 Releases 页面手动更新。"
	case updateStageAvailable:
		if a.update.available != nil {
			return fmt.Sprintf("发现新版本 v%s", a.update.available.version)
		}
		return ""
	case updateStageDownloading:
		if a.update.total > 0 {
			pct := int(a.update.downloaded * 100 / a.update.total)
			return fmt.Sprintf("正在下载更新（%d%% · %.1f / %.1f MB）…",
				pct, float64(a.update.downloaded)/(1<<20), float64(a.update.total)/(1<<20))
		}
		if a.update.downloaded > 0 {
			return fmt.Sprintf("正在下载更新（%.1f MB）…", float64(a.update.downloaded)/(1<<20))
		}
		return "正在下载更新…"
	case updateStageReady:
		return "更新已下载，点击安装并重启"
	case updateStageError:
		return a.update.errText
	default:
		return ""
	}
}
