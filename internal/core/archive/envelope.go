package archive

import (
	"bufio"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// writeCompressedJSON streams an Android-compatible gzip+base64 JSON backup
// wrapper directly to w without buffering the inner JSON in memory.
func writeCompressedJSON(w io.Writer, format string, now int64, writeInner func(io.Writer) error) error {
	header := fmt.Sprintf(`{"format":%q,"version":%d,"compression":%q,"createdAt":%d,"payload":"`,
		format, EnvelopeVersion, CompressionName, now)
	if _, err := io.WriteString(w, header); err != nil {
		return err
	}
	b64 := base64.NewEncoder(base64.StdEncoding, w)
	gz := gzip.NewWriter(b64)
	if err := writeInner(gz); err != nil {
		_ = gz.Close()
		_ = b64.Close()
		return err
	}
	if err := gz.Close(); err != nil {
		_ = b64.Close()
		return err
	}
	if err := b64.Close(); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\"}\n")
	return err
}

func validateEnvelope(env Envelope) error {
	if env.Version != EnvelopeVersion {
		return fmt.Errorf("不支持的存档版本：%d", env.Version)
	}
	if env.Compression != CompressionName {
		return fmt.Errorf("不支持的压缩方式：%s", env.Compression)
	}
	if env.Format != ProjectFormat && env.Format != ProjectsFormat && env.Format != FullFormat && !strings.HasSuffix(env.Format, "-backup") {
		return fmt.Errorf("不支持的存档类型：%s", env.Format)
	}
	return nil
}

// detectEnvelopeFile scans top-level object keys instead of assuming a fixed
// envelope key order. It stops at the first key that identifies either form.
func detectEnvelopeFile(path string) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer func() { _ = file.Close() }()
	decoder := json.NewDecoder(bufio.NewReaderSize(file, 64<<10))
	token, err := decoder.Token()
	if err != nil {
		return false, fmt.Errorf("存档内容无法解析：%w", err)
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return false, fmt.Errorf("存档内容无法解析：不是 JSON 对象")
	}
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return false, fmt.Errorf("存档内容无法解析：%w", err)
		}
		key, ok := keyToken.(string)
		if !ok {
			return false, fmt.Errorf("存档内容无法解析：缺少字段名")
		}
		switch key {
		case "format", "version", "compression", "payload":
			return true, nil
		case "formatVersion", "settings", "projects", "activeProjectId", "corpusLibrary", "projectDeletionTombstones", "sharedSources":
			return false, nil
		}
		if err := skipJSONValue(decoder); err != nil {
			return false, fmt.Errorf("存档内容无法解析：%w", err)
		}
	}
	return false, nil
}

func unwrapEnvelopeFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	decoder := json.NewDecoder(bufio.NewReaderSize(file, 64<<10))
	var env Envelope
	if err := decoder.Decode(&env); err != nil {
		return "", fmt.Errorf("存档信封无法解析：%w", err)
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("信封后存在多余内容")
		}
		return "", fmt.Errorf("存档信封无法解析：%w", err)
	}
	if err := validateEnvelope(env); err != nil {
		return "", err
	}
	compressed := base64.NewDecoder(base64.StdEncoding, strings.NewReader(env.Payload))
	reader, err := gzip.NewReader(compressed)
	if err != nil {
		return "", envelopeReadError(err)
	}
	temp, err := os.CreateTemp("", "frthink-unwrapped-*.json")
	if err != nil {
		_ = reader.Close()
		return "", err
	}
	tempPath := temp.Name()
	written, copyErr := io.Copy(temp, io.LimitReader(reader, MaxBytes+1))
	closeReaderErr := reader.Close()
	closeTempErr := temp.Close()
	if copyErr != nil {
		_ = os.Remove(tempPath)
		return "", envelopeReadError(copyErr)
	}
	if closeReaderErr != nil {
		_ = os.Remove(tempPath)
		return "", envelopeReadError(closeReaderErr)
	}
	if closeTempErr != nil {
		_ = os.Remove(tempPath)
		return "", closeTempErr
	}
	if written > MaxBytes {
		_ = os.Remove(tempPath)
		return "", fmt.Errorf("存档超过 300 MiB，拒绝读取")
	}
	return tempPath, nil
}

func envelopeReadError(err error) error {
	if _, ok := errors.AsType[base64.CorruptInputError](err); ok {
		return fmt.Errorf("存档载荷不是有效的 base64：%w", err)
	}
	if errors.Is(err, gzip.ErrHeader) || errors.Is(err, gzip.ErrChecksum) {
		return fmt.Errorf("存档载荷不是有效的 gzip：%w", err)
	}
	return fmt.Errorf("存档载荷解压失败：%w", err)
}

// resolveArchiveFile returns the plain JSON path, unwrapping a .frthink
// envelope into a temporary file when needed.
func resolveArchiveFile(path string) (resolved string, temporary bool, err error) {
	envelope, err := detectEnvelopeFile(path)
	if err != nil || !envelope {
		return path, false, err
	}
	unwrapped, err := unwrapEnvelopeFile(path)
	if err != nil {
		return "", false, err
	}
	return unwrapped, true, nil
}
