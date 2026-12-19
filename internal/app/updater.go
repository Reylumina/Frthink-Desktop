package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"frthink/internal/kit"
	"frthink/internal/version"
)

const (
	githubReleaseBase    = "https://github.com/Reylumina/Frthink-Desktop/releases/latest/download/"
	updateManifestProbe  = 8 * time.Second
	updateDownloadTimout = 10 * time.Minute
)

var defaultGitHubMirrors = []string{
	"https://ghfast.top/",
	"https://gh-proxy.com/",
	"https://ghproxy.net/",
}

var errNoUpdatePublished = errors.New("no update manifest published")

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
	SetSource(src mygo.UpdateSource)
	Check(ctx context.Context) (*updateCandidate, error)
	Relaunch()
}

type mygoUpdateBackend struct{}

func (mygoUpdateBackend) Enabled() bool { return mygo.Updater.Enabled() }

func (mygoUpdateBackend) SetSource(src mygo.UpdateSource) { mygo.Updater.SetSource(src) }

func (mygoUpdateBackend) Check(ctx context.Context) (*updateCandidate, error) {
	up, err := mygo.Updater.Check(ctx)
	if err != nil || up == nil {
		return nil, err
	}
	return &updateCandidate{
		version: up.Version,
		notes:   up.Notes,
		install: up.Install,
	}, nil
}

func (mygoUpdateBackend) Relaunch() { mygo.App.Relaunch() }

type updateUIState struct {
	stage      updateStage
	available  *updateCandidate
	downloaded int64
	total      int64
	errText    string
	cancel     context.CancelFunc
	backend    updateBackend
}

func (a *App) updater() updateBackend {
	if a.update.backend != nil {
		return a.update.backend
	}
	return mygoUpdateBackend{}
}

// githubMirrorUpdateSource implements mygo.UpdateSource so signed manifests and
// archives published on GitHub Releases can be fetched without a proxy via
// configurable mirror prefixes while still relying on MyGo's Ed25519 signature check.
type githubMirrorUpdateSource struct {
	customMirror string
	client       *http.Client

	mu         sync.Mutex
	lastPrefix string
}

func newGitHubMirrorUpdateSource(customMirror string) *githubMirrorUpdateSource {
	return &githubMirrorUpdateSource{
		customMirror: strings.TrimSpace(customMirror),
		client:       &http.Client{Timeout: updateDownloadTimout},
	}
}

func (s *githubMirrorUpdateSource) Manifest(ctx context.Context, _ bool) (io.ReadCloser, error) {
	manifestName := fmt.Sprintf("update-%s-%s.json", runtime.GOOS, runtime.GOARCH)
	return s.fetchWithFallback(ctx, githubReleaseBase+manifestName, true)
}

func (s *githubMirrorUpdateSource) Open(ctx context.Context, rawURL string) (io.ReadCloser, error) {
	return s.fetchWithFallback(ctx, rawURL, false)
}

func (s *githubMirrorUpdateSource) fetchWithFallback(ctx context.Context, rawURL string, expectJSON bool) (io.ReadCloser, error) {
	candidates := s.orderedCandidates(rawURL)
	var lastErr error
	allNotFound := expectJSON && len(candidates) > 0
	for _, item := range candidates {
		attemptCtx := ctx
		var cancel context.CancelFunc
		if expectJSON {
			attemptCtx, cancel = context.WithTimeout(ctx, updateManifestProbe)
		}
		body, err := s.fetchOne(attemptCtx, item.url, expectJSON)
		if cancel != nil {
			cancel()
		}
		if err == nil {
			s.mu.Lock()
			s.lastPrefix = item.prefix
			s.mu.Unlock()
			return body, nil
		}
		if !expectJSON || !isUpdateNotFound(err) {
			allNotFound = false
		}
		lastErr = err
		if ctx.Err() != nil {
			allNotFound = false
			break
		}
	}
	if allNotFound {
		return nil, errNoUpdatePublished
	}
	if lastErr == nil {
		lastErr = errors.New("没有可用的更新通道")
	}
	return nil, lastErr
}

func isUpdateNotFound(err error) bool {
	var statusErr *updateHTTPStatusError
	return errors.As(err, &statusErr) && statusErr.code == http.StatusNotFound
}

type mirrorCandidate struct {
	prefix string
	url    string
}

func (s *githubMirrorUpdateSource) orderedCandidates(rawURL string) []mirrorCandidate {
	prefixes := updateMirrorPrefixes(s.customMirror)
	s.mu.Lock()
	preferred := s.lastPrefix
	s.mu.Unlock()

	candidates := make([]mirrorCandidate, 0, len(prefixes)+1)
	if preferred != "" {
		candidates = append(candidates, mirrorCandidate{
			prefix: preferred,
			url:    applyMirrorPrefix(preferred, rawURL),
		})
	}
	for _, p := range prefixes {
		if p == preferred && preferred != "" {
			continue
		}
		candidates = append(candidates, mirrorCandidate{
			prefix: p,
			url:    applyMirrorPrefix(p, rawURL),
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

func (s *githubMirrorUpdateSource) fetchOne(ctx context.Context, targetURL string, expectJSON bool) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "frthink-updater")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = resp.Body.Close()
		return nil, &updateHTTPStatusError{code: resp.StatusCode}
	}
	if !expectJSON {
		return resp.Body, nil
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, errors.New("返回的不是有效更新清单")
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (a *App) startUpdateCheck() {
	if a.update.stage == updateStageChecking || a.update.stage == updateStageDownloading {
		return
	}
	backend := a.updater()
	if !backend.Enabled() {
		a.update.stage = updateStageUnsupported
		a.update.errText = ""
		return
	}
	if a.update.cancel != nil {
		a.update.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.update.cancel = cancel
	a.update.stage = updateStageChecking
	a.update.errText = ""
	a.update.available = nil
	backend.SetSource(newGitHubMirrorUpdateSource(a.settings.UpdateMirror))

	go func() {
		candidate, err := backend.Check(ctx)
		a.Update(func() {
			if ctx.Err() != nil {
				return
			}
			a.update.cancel = nil
			if errors.Is(err, errNoUpdatePublished) {
				a.update.stage = updateStageUpToDate
				return
			}
			if err != nil {
				a.update.stage = updateStageError
				a.update.errText = err.Error()
				return
			}
			if candidate == nil {
				a.update.stage = updateStageUpToDate
				return
			}
			a.update.stage = updateStageAvailable
			a.update.available = candidate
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
	ctx, cancel := context.WithCancel(context.Background())
	a.update.cancel = cancel
	a.update.stage = updateStageDownloading
	a.update.downloaded = 0
	a.update.total = 0
	a.update.errText = ""

	go func() {
		err := candidate.install(ctx, func(downloaded, total int64) {
			a.Update(func() {
				if ctx.Err() != nil {
					return
				}
				a.update.downloaded = downloaded
				a.update.total = total
			})
		})
		a.Update(func() {
			if ctx.Err() != nil {
				return
			}
			a.update.cancel = nil
			if err != nil {
				a.update.stage = updateStageError
				a.update.errText = err.Error()
				return
			}
			a.update.stage = updateStageReady
		})
	}()
}

func (a *App) settingsUpdateCard(c *ui.Context) {
	p := deskPalette(c.Theme())
	moduleCard(c, moduleHead{Title: "软件更新"}, func() {
		settingsValueRow(c, "当前版本", "v"+version.Version)
		ui.Row(c).FillWidth().MinHeight(ControlHeightRow).Gap(Space3).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "镜像加速").FontSize(TypeUISize).TextColor(p.Ink).Width(72).Shrink(0)
			prev := a.settings.UpdateMirror
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				settingTextInput(c, &a.settings.UpdateMirror, "镜像加速", "可选，留空自动选择", false)
			})
			if a.settings.UpdateMirror != prev {
				a.scheduleSettingsSave()
			}
		})
		if status := a.updateStatusText(); status != "" {
			if a.update.stage == updateStageError {
				kit.ErrorCallout(c, "无法检查更新", a.update.errText, "重试", func() {
					a.startUpdateCheck()
				})
			} else {
				color := p.InkMuted
				if a.update.stage == updateStageReady || a.update.stage == updateStageAvailable {
					color = p.Accent
				}
				ui.Text(c, status).FontSize(TypeSmallSize).TextColor(color).LineHeight(TypeCaptionLine)
			}
		}
		if a.update.available != nil && strings.TrimSpace(a.update.available.notes) != "" {
			ui.Text(c, preview(strings.TrimSpace(a.update.available.notes), 180)).
				FontSize(TypeCaptionSize).TextColor(p.InkMuted).LineHeight(TypeCaptionLine).MaxLines(4)
		}
		ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
			switch a.update.stage {
			case updateStageChecking:
				quietButton(c, "正在检查…").Disabled(true)
			case updateStageAvailable:
				if primaryButton(c, "下载并更新").Clicked() {
					a.startUpdateInstall()
				}
				if secondaryButton(c, "重新检查").Clicked() {
					a.startUpdateCheck()
				}
			case updateStageDownloading:
				quietButton(c, "正在下载…").Disabled(true)
			case updateStageReady:
				if primaryButton(c, "立即重启更新").Clicked() {
					a.updater().Relaunch()
				}
			default:
				if primaryButton(c, "检查更新").Clicked() {
					a.startUpdateCheck()
				}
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
			return fmt.Sprintf("正在下载更新（%d%%）…", pct)
		}
		return "正在下载更新…"
	case updateStageReady:
		return "更新已下载，重启即可完成更新"
	case updateStageError:
		return a.update.errText
	default:
		return ""
	}
}
