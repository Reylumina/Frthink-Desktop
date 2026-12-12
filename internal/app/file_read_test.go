package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadFileWithinChecksSizeBeforeReading(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chapter.txt")
	if err := os.WriteFile(path, bytes.Repeat([]byte("正文"), 16), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readFileWithin(path, 32, "正文文件"); err == nil || !strings.Contains(err.Error(), "正文文件过大（超过 0 MB）") {
		t.Fatalf("oversized read err = %v", err)
	}

	data, err := readFileWithin(path, 1<<20, "正文文件")
	if err != nil || !bytes.Equal(data, bytes.Repeat([]byte("正文"), 16)) {
		t.Fatalf("read = %d bytes, %v", len(data), err)
	}

	if _, err := readFileWithin(filepath.Join(dir, "missing.txt"), 1<<20, "正文文件"); err == nil ||
		!strings.Contains(err.Error(), "读取正文文件信息失败") {
		t.Fatalf("missing read err = %v", err)
	}
}
