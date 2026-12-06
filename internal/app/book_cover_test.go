package app

import (
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pngBytes writes a tiny valid PNG, so the decode half of the cover import is
// exercised with a picture rather than with a renamed text file.
func pngBytes(t *testing.T) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cover.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if err := png.Encode(file, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeTempFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadCoverImageAcceptsAPicture(t *testing.T) {
	data := pngBytes(t)
	payload, err := readCoverImage(writeTempFile(t, "cover.png", data))
	if err != nil {
		t.Fatalf("a real PNG was rejected: %v", err)
	}
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		t.Fatalf("the payload is not base64: %v", err)
	}
	if string(decoded) != string(data) {
		t.Fatalf("the payload does not carry the file")
	}
}

func TestReadCoverImageRejectsWhatItCannotUse(t *testing.T) {
	if _, err := readCoverImage(writeTempFile(t, "notes.txt", []byte("这不是图片"))); err == nil ||
		!strings.Contains(err.Error(), "不支持的图片格式") {
		t.Fatalf("a text file was accepted: %v", err)
	}
	if _, err := readCoverImage(filepath.Join(t.TempDir(), "missing.png")); err == nil {
		t.Fatalf("a missing file was accepted")
	}
}

// The cover reaches the dialog asynchronously: reading and decoding happen on the
// import goroutine, and the field is written on the UI thread afterwards.
func TestCoverImportLandsOnTheUIThread(t *testing.T) {
	a := newTestApp(t)
	a.bookCoverPayload = ""
	a.applyBookCover(writeTempFile(t, "cover.png", pngBytes(t)))
	waitFor(t, "the cover", func() bool { return a.bookCoverPayload != "" })
}
