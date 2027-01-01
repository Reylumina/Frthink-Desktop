package updater

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

const (
	downloadTimeout        = 10 * time.Minute
	headerTimeout          = 6 * time.Second
	stallTimeout           = 12 * time.Second
	progressInterval       = time.Second / 10
	maxSetupBytes          = 512 << 20
	staleSetupMaxAge       = time.Hour
	defaultSlowGrace       = 5 * time.Second
	defaultMinDownloadRate = int64(64 << 10)
)

const defaultGitHubMirror = "https://ghproxy.net/"

var errChannelTooSlow = errors.New("下载通道速度过慢")

type mirrorCandidate struct {
	prefix, url string
}

func orderedMirrors(custom, rawURL string, builtins []string) []mirrorCandidate {
	prefixes := mirrorPrefixes(custom, builtins)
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

func mirrorPrefixes(custom string, builtins []string) []string {
	trimmed := strings.TrimSpace(custom)
	out := make([]string, 0, len(builtins)+1)
	if trimmed != "" {
		out = append(out, trimmed)
	}
	for _, mirror := range builtins {
		if mirror != trimmed {
			out = append(out, mirror)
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

func (rt updateRuntime) downloadInto(ctx context.Context, staged *stagedSetup, mirror string, source setupSource, progress Progress) error {
	if err := source.validate(); err != nil {
		return err
	}
	downloadCtx, cancelDownload := context.WithTimeout(ctx, downloadTimeout)
	defer cancelDownload()

	candidates := orderedMirrors(mirror, source.url, rt.mirrors)
	var lastErr error

	// Honor an explicit custom mirror first; fall through to parallel racing if it fails.
	if strings.TrimSpace(mirror) != "" {
		err := rt.downloadFromURL(downloadCtx, staged, candidates[0].url, source, progress, len(candidates) > 1)
		if err == nil {
			return nil
		}
		lastErr = err
		if downloadCtx.Err() != nil {
			return err
		}
		candidates = candidates[1:]
	}

	// With a system proxy active, direct GitHub usually beats public mirrors.
	// Try it once while mirrors remain as fallback before racing them.
	if len(candidates) > 1 && rt.hasActiveProxy(rt.client, source.url) {
		err := rt.downloadFromURL(downloadCtx, staged, source.url, source, progress, true)
		if err == nil {
			return nil
		}
		lastErr = err
		if downloadCtx.Err() != nil {
			return err
		}
		candidates = slices.DeleteFunc(candidates, func(c mirrorCandidate) bool {
			return c.prefix == ""
		})
	}

	return rt.raceSetupDownloads(downloadCtx, staged, candidates, source, progress, lastErr)
}

func (rt updateRuntime) raceSetupDownloads(
	ctx context.Context,
	staged *stagedSetup,
	candidates []mirrorCandidate,
	source setupSource,
	progress Progress,
	lastErr error,
) error {
	for len(candidates) > 0 && ctx.Err() == nil {
		winnerIndex, resp, cancelWinner, err := openFastestSetup(ctx, rt.client, candidates)
		if err != nil {
			lastErr = err
			break
		}
		err = rt.streamAndVerifySetup(ctx, staged, resp, cancelWinner, source, progress, len(candidates) > 1)
		_ = resp.Body.Close()
		if err == nil {
			return nil
		}
		lastErr = err
		// Drop the failed/stalled channel and race the remaining channels.
		candidates = slices.Delete(candidates, winnerIndex, winnerIndex+1)
	}
	return cmp.Or(lastErr, errors.New("没有可用的更新通道"))
}

// openFastestSetup races direct GitHub and mirror candidates until the
// first healthy 2xx response arrives, then cancels all slower attempts.
func openFastestSetup(ctx context.Context, client *http.Client, candidates []mirrorCandidate) (int, *http.Response, context.CancelFunc, error) {
	type opened struct {
		resp   *http.Response
		cancel context.CancelFunc
	}

	attempts := make([]func(context.Context) (opened, error), len(candidates))
	for i, item := range candidates {
		attempts[i] = func(ctx context.Context) (opened, error) {
			resp, cancel, err := openSetupRequest(ctx, client, item.url) //nolint:bodyclose // raceFirst owns loser cleanup and the caller closes the winner.
			if err != nil {
				return opened{}, err
			}
			return opened{resp: resp, cancel: cancel}, nil
		}
	}

	winner, result, cancelRace, err := raceFirst(ctx, attempts, func(loser opened) {
		_ = loser.resp.Body.Close()
		if loser.cancel != nil {
			loser.cancel()
		}
	})
	if err != nil {
		return -1, nil, nil, err
	}
	cancelWinner := func() {
		if result.cancel != nil {
			result.cancel()
		}
		cancelRace()
	}
	return winner, result.resp, cancelWinner, nil
}

func (rt updateRuntime) downloadFromURL(ctx context.Context, staged *stagedSetup, url string, source setupSource, progress Progress, abortOnSlow bool) error {
	if err := source.validate(); err != nil {
		return err
	}
	resp, cancel, err := openSetupRequest(ctx, rt.client, url)
	if err != nil {
		return err
	}
	err = rt.streamAndVerifySetup(ctx, staged, resp, cancel, source, progress, abortOnSlow)
	_ = resp.Body.Close()
	return err
}

// streamAndVerifySetup stages one candidate and only returns success after
// the independent trust gate accepts its size, SHA-256 digest and PE header.
func (rt updateRuntime) streamAndVerifySetup(
	ctx context.Context,
	staged *stagedSetup,
	resp *http.Response,
	cancel context.CancelFunc,
	source setupSource,
	progress Progress,
	abortOnSlow bool,
) error {
	if err := rt.streamSetup(ctx, staged, resp, cancel, source.size, progress, abortOnSlow); err != nil {
		return err
	}
	artifact, err := verifySetup(staged.root, staged.name, source)
	if err != nil {
		return err
	}
	artifact.Close()
	staged.source = source
	if progress != nil {
		progress(source.size, source.size)
	}
	return nil
}

// openSetupRequest starts one setup download attempt with the shared header
// timeout, user agent, 2xx status check and size limit. The returned cancel
// must be called to release the request context once the response is done.
func openSetupRequest(ctx context.Context, client *http.Client, url string) (*http.Response, context.CancelFunc, error) {
	requestCtx, cancel := context.WithCancel(ctx)
	headerTimer := time.AfterFunc(headerTimeout, cancel)
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, url, nil)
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
	if resp.ContentLength > maxSetupBytes {
		_ = resp.Body.Close()
		cancel()
		return nil, nil, fmt.Errorf("更新安装程序超过大小上限")
	}
	return resp, cancel, nil
}

func (rt updateRuntime) streamSetup(
	ctx context.Context,
	staged *stagedSetup,
	resp *http.Response,
	cancel context.CancelFunc,
	expectedSize int64,
	progress Progress,
	abortOnSlow bool,
) error {
	defer func() {
		if cancel != nil {
			cancel()
		}
	}()
	if expectedSize <= 0 {
		return errSetupSizeMissing
	}
	if expectedSize > maxSetupBytes {
		return fmt.Errorf("更新安装程序超过大小上限")
	}
	file, err := staged.root.OpenFile(staged.name, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	stream := &setupStream{
		rt:           rt,
		ctx:          ctx,
		resp:         resp,
		cancel:       cancel,
		expectedSize: expectedSize,
		progress:     progress,
		abortOnSlow:  abortOnSlow,
		file:         file,
	}
	if progress != nil {
		progress(0, expectedSize)
	}
	stream.stallTimer = time.AfterFunc(stallTimeout, stream.abort)
	defer stream.stallTimer.Stop()
	stream.started = rt.now()
	stream.lastReport = stream.started
	if abortOnSlow {
		slowTimer := time.AfterFunc(rt.slowGrace, stream.checkSlow)
		defer slowTimer.Stop()
	}
	if err := stream.copyBody(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if current := stream.downloaded.Load(); current != expectedSize {
		return sizeMismatchError(expectedSize, current)
	}
	return nil
}

// setupStream owns one response body's staged write, stall watchdog and
// progress throttling for the duration of a single download attempt.
type setupStream struct {
	rt           updateRuntime
	ctx          context.Context
	resp         *http.Response
	cancel       context.CancelFunc
	expectedSize int64
	progress     Progress
	abortOnSlow  bool
	file         *os.File
	stallTimer   *time.Timer
	started      time.Time
	lastReport   time.Time
	downloaded   atomic.Int64
	slowAborted  atomic.Bool
}

func (s *setupStream) abort() {
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *setupStream) checkSlow() {
	if s.rt.channelTooSlow(s.rt.slowGrace, s.downloaded.Load()) {
		s.slowAborted.Store(true)
		s.abort()
	}
}

func (s *setupStream) copyBody() error {
	limited := io.LimitReader(s.resp.Body, s.expectedSize+1)
	buf := make([]byte, 32<<10)
	for {
		n, readErr := limited.Read(buf)
		if n > 0 {
			if err := s.acceptChunk(buf[:n]); err != nil {
				return err
			}
		}
		if readErr == nil {
			continue
		}
		if readErr == io.EOF {
			return nil
		}
		return s.readFailure(readErr)
	}
}

func (s *setupStream) acceptChunk(chunk []byte) error {
	s.stallTimer.Reset(stallTimeout)
	s.downloaded.Add(int64(len(chunk)))
	current := s.downloaded.Load()
	if current > s.expectedSize {
		return sizeMismatchError(s.expectedSize, current)
	}
	if s.abortOnSlow && s.rt.channelTooSlow(time.Since(s.started), current) {
		s.slowAborted.Store(true)
		s.abort()
		return errChannelTooSlow
	}
	if _, err := s.file.Write(chunk); err != nil {
		return err
	}
	now := s.rt.now()
	if s.progress != nil && now.Sub(s.lastReport) >= progressInterval {
		s.progress(current, s.expectedSize)
		s.lastReport = now
	}
	return nil
}

func (s *setupStream) readFailure(readErr error) error {
	if s.slowAborted.Load() {
		return errChannelTooSlow
	}
	if s.ctx.Err() == nil && errors.Is(readErr, context.Canceled) {
		return errors.New("下载通道长时间无响应")
	}
	return readErr
}

func (rt updateRuntime) channelTooSlow(elapsed time.Duration, downloaded int64) bool {
	return elapsed >= rt.slowGrace && downloaded*int64(time.Second) < rt.minDownloadRate*int64(elapsed)
}

// cleanupStaleSetupFiles removes abandoned installers from previous runs.
// Removal is best-effort so a locked file or inaccessible temp directory never
// blocks a fresh download.
func cleanupStaleSetupFiles(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := now.Add(-staleSetupMaxAge)
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "FrthinkSetup-") || !strings.HasSuffix(name, ".exe") {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || !info.ModTime().Before(cutoff) {
			continue
		}
		_ = os.Remove(filepath.Join(dir, name))
	}
}
