package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	setupManifestName = "SHA256SUMS"
	maxManifestBytes  = 64 << 10
	digestHexLength   = sha256.Size * 2
)

var (
	errSetupDigestMissing     = errors.New("发布元数据缺少安装程序摘要，已拒绝更新")
	errSetupSizeMissing       = errors.New("发布元数据缺少安装程序大小，已拒绝更新")
	errSetupDigestFormat      = errors.New("发布元数据中的安装程序摘要格式非法，已拒绝更新")
	errSetupManifestFormat    = errors.New("SHA256SUMS 格式非法，已拒绝更新")
	errSetupManifestMissing   = errors.New("SHA256SUMS 缺少 FrthinkSetup.exe 条目，已拒绝更新")
	errSetupDigestMismatch    = errors.New("更新安装程序校验失败：SHA-256 摘要与发布元数据不一致")
	errInvalidSetupExecutable = errors.New("下载的安装程序不是有效的 Windows 可执行文件")
)

type setupDigest [sha256.Size]byte

type setupSource struct {
	version, url string
	size         int64
	digest       setupDigest
}

func newSetupSource(version, rawURL string, size int64, digest setupDigest) (setupSource, error) {
	source := setupSource{version: version, url: rawURL, size: size, digest: digest}
	return source, source.validate()
}

func (s setupSource) validate() error {
	if strings.TrimSpace(s.url) == "" {
		return errors.New("更新元数据缺少安装程序地址")
	}
	if s.size <= 0 {
		return errSetupSizeMissing
	}
	if s.size > maxSetupBytes {
		return errors.New("更新安装程序超过大小上限")
	}
	if s.digest == (setupDigest{}) {
		return errSetupDigestMissing
	}
	return nil
}

func parseSetupDigest(raw string) (setupDigest, error) {
	var digest setupDigest
	if len(raw) != digestHexLength || strings.Trim(raw, "0123456789abcdef") != "" {
		return digest, errSetupDigestFormat
	}
	_, _ = hex.Decode(digest[:], []byte(raw))
	return digest, nil
}

func parseReleaseDigest(raw string) (setupDigest, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return setupDigest{}, errSetupDigestMissing
	}
	hexPart, ok := strings.CutPrefix(raw, "sha256:")
	if !ok {
		return setupDigest{}, fmt.Errorf("%w：%q", errSetupDigestFormat, raw)
	}
	return parseSetupDigest(hexPart)
}

func (rt updateRuntime) fetchSetupManifest(ctx context.Context, url string) (setupDigest, error) {
	attemptCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, url, nil)
	if err != nil {
		return setupDigest{}, err
	}
	req.Header.Set("User-Agent", "frthink-updater")
	resp, err := rt.client.Do(req)
	if err != nil {
		return setupDigest{}, fmt.Errorf("获取 SHA256SUMS 失败：%w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return setupDigest{}, fmt.Errorf("获取 SHA256SUMS 失败：HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxManifestBytes+1))
	if err != nil {
		return setupDigest{}, fmt.Errorf("读取 SHA256SUMS 失败：%w", err)
	}
	if len(data) > maxManifestBytes {
		return setupDigest{}, errors.New("SHA256SUMS 文件过大")
	}
	return parseSetupManifest(data)
}

func parseSetupManifest(data []byte) (setupDigest, error) {
	text := string(data)
	if text == "" {
		return setupDigest{}, fmt.Errorf("%w：文件为空", errSetupManifestFormat)
	}
	var digest setupDigest
	found := false
	for line := range strings.Lines(text) {
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if len(line) < digestHexLength+2 || line[digestHexLength:digestHexLength+2] != "  " {
			return setupDigest{}, errSetupManifestFormat
		}
		sum, err := parseSetupDigest(line[:digestHexLength])
		if err != nil {
			return setupDigest{}, fmt.Errorf("%w：摘要不是 64 位小写十六进制", errSetupManifestFormat)
		}
		name := line[digestHexLength+2:]
		if name == "" {
			return setupDigest{}, errSetupManifestFormat
		}
		if name != setupAssetName {
			continue
		}
		if found {
			return setupDigest{}, fmt.Errorf("%w：FrthinkSetup.exe 条目重复", errSetupManifestFormat)
		}
		digest = sum
		found = true
	}
	if !found {
		return setupDigest{}, errSetupManifestMissing
	}
	return digest, nil
}

func sizeMismatchError(expected, actual int64) error {
	return fmt.Errorf("更新安装程序大小不匹配：期望 %d 字节，实际 %d 字节", expected, actual)
}

type stagedSetup struct {
	root       *os.Root
	name, path string
	source     setupSource
}

func newStagedSetup(dir string) (*stagedSetup, error) {
	file, err := os.CreateTemp(dir, "FrthinkSetup-*.exe")
	if err != nil {
		return nil, err
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	return &stagedSetup{root: root, name: filepath.Base(path), path: path}, nil
}

func (s *stagedSetup) remove() {
	if s.root == nil {
		return
	}
	_ = s.root.Remove(s.name)
	_ = s.root.Close()
	s.root = nil
}

// verifiedArtifact owns the verified file handle until launch or rejection.
type verifiedArtifact struct {
	*os.File
	info os.FileInfo
}

func verifySetup(root *os.Root, name string, source setupSource) (artifact *verifiedArtifact, err error) {
	if err := source.validate(); err != nil {
		return nil, err
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, fmt.Errorf("读取更新安装程序失败：%w", err)
	}
	defer func() {
		if err != nil {
			_ = file.Close()
		}
	}()
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("读取更新安装程序失败：%w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("更新安装程序不是普通文件")
	}
	if info.Size() != source.size {
		return nil, sizeMismatchError(source.size, info.Size())
	}
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return nil, fmt.Errorf("读取更新安装程序失败：%w", err)
	}
	var sum setupDigest
	copy(sum[:], hasher.Sum(nil))
	if sum != source.digest {
		return nil, errSetupDigestMismatch
	}
	var magic [2]byte
	if _, err := file.ReadAt(magic[:], 0); err != nil || magic != [2]byte{'M', 'Z'} {
		return nil, errInvalidSetupExecutable
	}
	return &verifiedArtifact{File: file, info: info}, nil
}
