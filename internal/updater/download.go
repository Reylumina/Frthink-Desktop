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
	downloadTimeout  = 10 * time.Minute
	headerTimeout    = 6 * time.Second
	stallTimeout     = 12 * time.Second
	progressInterval = time.Second / 10
	maxSetupBytes    = 512 << 20
	staleSetupMaxAge = time.Hour
)

var defaultGitHubMirrors = []string{
	"https://ghproxy.net/",
}

var (
	slowGrace                       = 5 * time.Second
	minDownloadRate           int64 = 64 << 10
	errChannelTooSlow               = errors.New("下载通道速度过慢")
	errInvalidSetupExecutable       = errors.New("下载的安装程序不是有效的 Windows 可执行文件")
)

type mirrorCandidate struct {
	prefix string
	url    string
}

func orderedMirrors(custom string, rawURL string) []mirrorCandidate {
	prefixes := mirrorPrefixes(custom)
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

func mirrorPrefixes(custom string) []string {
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

func downloadSetup(ctx context.Context, client *http.Client, mirror, rawURL string, knownSize int64, progress Progress) (string, error) {
	if knownSize > maxSetupBytes {
		return "", fmt.Errorf("更新安装程序超过大小上限")
	}
	downloadCtx, cancelDownload := context.WithTimeout(ctx, downloadTimeout)
	defer cancelDownload()

	candidates := orderedMirrors(mirror, rawURL)
	var lastErr error

	// Honor an explicit custom mirror first; fall through to parallel racing if it fails.
	if strings.TrimSpace(mirror) != "" {
		path, err := downloadSetupFromURL(downloadCtx, client, candidates[0].url, knownSize, progress, len(candidates) > 1)
		if err == nil {
			return path, nil
		}
		lastErr = err
		if downloadCtx.Err() != nil {
			return "", err
		}
		candidates = candidates[1:]
	}

	// With a system proxy active, direct GitHub usually beats public mirrors.
	// Try it once while mirrors remain as fallback before racing them.
	if len(candidates) > 1 && hasActiveProxy(client, rawURL) {
		path, err := downloadSetupFromURL(downloadCtx, client, rawURL, knownSize, progress, true)
		if err == nil {
			return path, nil
		}
		lastErr = err
		if downloadCtx.Err() != nil {
			return "", err
		}
		candidates = slices.DeleteFunc(candidates, func(c mirrorCandidate) bool {
			return c.prefix == ""
		})
	}

	return raceSetupDownloads(downloadCtx, client, candidates, knownSize, progress, lastErr)
}

func raceSetupDownloads(
	ctx context.Context,
	client *http.Client,
	candidates []mirrorCandidate,
	knownSize int64,
	progress Progress,
	lastErr error,
) (string, error) {
	for len(candidates) > 0 && ctx.Err() == nil {
		winnerIndex, resp, cancelWinner, err := openFastestSetup(ctx, client, candidates)
		if err != nil {
			lastErr = err
			break
		}
		path, err := streamSetup(ctx, resp, cancelWinner, knownSize, progress, len(candidates) > 1)
		if err == nil {
			return path, nil
		}
		lastErr = err
		// Drop the failed/stalled channel and race the remaining channels.
		candidates = slices.Delete(candidates, winnerIndex, winnerIndex+1)
	}
	return "", cmp.Or(lastErr, errors.New("没有可用的更新通道"))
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
			resp, cancel, err := openSetupRequest(ctx, client, item.url)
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

func downloadSetupFromURL(ctx context.Context, client *http.Client, url string, knownSize int64, progress Progress, abortOnSlow bool) (string, error) {
	if knownSize > maxSetupBytes {
		return "", fmt.Errorf("更新安装程序超过大小上限")
	}
	resp, cancel, err := openSetupRequest(ctx, client, url)
	if err != nil {
		return "", err
	}
	return streamSetup(ctx, resp, cancel, knownSize, progress, abortOnSlow)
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

func streamSetup(parentCtx context.Context, resp *http.Response, cancel context.CancelFunc, knownSize int64, progress Progress, abortOnSlow bool) (string, error) {
	abortRequest := func() {
		if cancel != nil {
			cancel()
		}
	}
	defer func() {
		_ = resp.Body.Close()
		abortRequest()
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
	stallTimer := time.AfterFunc(stallTimeout, abortRequest)
	defer stallTimer.Stop()

	started := time.Now()
	var downloaded atomic.Int64
	var slowAborted atomic.Bool
	if abortOnSlow {
		slowTimer := time.AfterFunc(slowGrace, func() {
			if channelTooSlow(slowGrace, downloaded.Load()) {
				slowAborted.Store(true)
				abortRequest()
			}
		})
		defer slowTimer.Stop()
	}

	limited := io.LimitReader(resp.Body, maxSetupBytes+1)
	buf := make([]byte, 32<<10)
	lastReport := time.Now()
	for {
		n, readErr := limited.Read(buf)
		if n > 0 {
			stallTimer.Reset(stallTimeout)
			downloaded.Add(int64(n))
			current := downloaded.Load()
			if current > maxSetupBytes {
				return "", fmt.Errorf("更新安装程序超过大小上限")
			}
			if abortOnSlow && channelTooSlow(time.Since(started), current) {
				slowAborted.Store(true)
				abortRequest()
				return "", errChannelTooSlow
			}
			if _, err := file.Write(buf[:n]); err != nil {
				return "", err
			}
			now := time.Now()
			if progress != nil && (now.Sub(lastReport) >= progressInterval || (total > 0 && current == total)) {
				progress(current, total)
				lastReport = now
			}
		}
		if readErr == nil {
			continue
		}
		if readErr == io.EOF {
			break
		}
		if slowAborted.Load() {
			return "", errChannelTooSlow
		}
		if parentCtx.Err() == nil && errors.Is(readErr, context.Canceled) {
			return "", errors.New("下载通道长时间无响应")
		}
		return "", readErr
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	if err := validateSetupExecutable(path); err != nil {
		return "", err
	}
	keep = true
	if progress != nil {
		progress(downloaded.Load(), total)
	}
	return path, nil
}

func channelTooSlow(elapsed time.Duration, downloaded int64) bool {
	return elapsed >= slowGrace && downloaded*int64(time.Second) < minDownloadRate*int64(elapsed)
}

// validateSetupExecutable rejects HTML error pages and other 2xx responses
// that a mirror may return in place of the Windows setup executable.
func validateSetupExecutable(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	var magic [2]byte
	if _, err := io.ReadFull(file, magic[:]); err != nil {
		return errInvalidSetupExecutable
	}
	if magic != [2]byte{'M', 'Z'} {
		return errInvalidSetupExecutable
	}
	return nil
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
