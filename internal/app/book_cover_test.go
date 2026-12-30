package app

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/backup"
	"frthink/internal/core/models"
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
	a.bookInfo.coverPayload = ""
	a.bookInfo.applyCover(writeTempFile(t, "cover.png", pngBytes(t)))
	waitFor(t, "the cover", func() bool { return a.bookInfo.coverPayload != "" })
}

func encodedCover(t *testing.T, width, height int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	fill := color.RGBA{R: 120, G: 90, B: 200, A: 255}
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = fill.R, fill.G, fill.B, fill.A
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestCoverImageDecodesAtDisplayScaleAndReusesCache(t *testing.T) {
	a := newTestApp(t)
	raw := encodedCover(t, 1200, 800)
	source := a.shelf.coverImage(raw)
	if source == nil {
		t.Fatal("large cover did not decode")
	}
	width, height := ui.ImageSize(source)
	if width > maxCoverDisplaySide || height > maxCoverDisplaySide || width <= 0 || height <= 0 {
		t.Fatalf("cover decoded at %.0fx%.0f, want side <= %d", width, height, maxCoverDisplaySide)
	}
	if again := a.shelf.coverImage(raw); again != source {
		t.Fatal("cover cache missed on the same payload")
	}
	if len(a.shelf.coverCache) != 1 {
		t.Fatalf("cache has %d entries after one cover", len(a.shelf.coverCache))
	}
}

func TestCoverCacheRespectsByteAndEntryBudgets(t *testing.T) {
	a := newTestApp(t)
	for _, key := range []string{"old-1", "old-2"} {
		a.shelf.coverCache[key] = coverCacheEntry{bytes: maxCoverCacheBytes / 2}
		a.shelf.coverOrder = append(a.shelf.coverOrder, key)
		a.shelf.coverBytes += maxCoverCacheBytes / 2
	}
	raw := encodedCover(t, 8, 8)
	if a.shelf.coverImage(raw) == nil {
		t.Fatal("cover did not decode")
	}
	if a.shelf.coverBytes > maxCoverCacheBytes {
		t.Fatalf("cache bytes = %d, budget = %d", a.shelf.coverBytes, maxCoverCacheBytes)
	}
	if len(a.shelf.coverCache) != 2 {
		t.Fatalf("byte budget should evict one entry, left %d", len(a.shelf.coverCache))
	}
	if _, ok := a.shelf.coverCache["old-1"]; ok {
		t.Fatal("oldest entry was not evicted for the byte budget")
	}

	a.shelf.coverCache = map[string]coverCacheEntry{}
	a.shelf.coverOrder = nil
	a.shelf.coverBytes = 0
	for i := range maxCoverCacheEntries {
		key := "limit-" + string(rune('a'+i))
		a.shelf.coverCache[key] = coverCacheEntry{bytes: 1}
		a.shelf.coverOrder = append(a.shelf.coverOrder, key)
		a.shelf.coverBytes++
	}
	if a.shelf.coverImage(encodedCover(t, 8, 8)) == nil {
		t.Fatal("cover did not decode at the entry limit")
	}
	if len(a.shelf.coverCache) != maxCoverCacheEntries {
		t.Fatalf("entry budget kept %d covers", len(a.shelf.coverCache))
	}
}

func TestCoverCacheInvalidationDropsKey(t *testing.T) {
	a := newTestApp(t)
	raw := encodedCover(t, 32, 32)
	if a.shelf.coverImageFor("project:book", raw) == nil {
		t.Fatal("cover did not decode")
	}
	a.shelf.invalidateCover("project:book")
	if len(a.shelf.coverCache) != 0 || a.shelf.coverBytes != 0 || len(a.shelf.coverOrder) != 0 {
		t.Fatalf("invalidation left cache=%d bytes=%d order=%d", len(a.shelf.coverCache), a.shelf.coverBytes, len(a.shelf.coverOrder))
	}
}

func TestProjectCoverExternalizesAndSurvivesBranchAndExport(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("封面书")
	project := a.session.Project
	a.bookInfo.begin(project)
	a.bookInfo.coverPayload = encodedCover(t, 64, 48)
	a.bookInfo.save()
	if a.bookInfo.isOpen() || a.bookInfo.coverPayload != "" {
		t.Fatalf("dialog left state behind: open=%v payload=%d", a.bookInfo.isOpen(), len(a.bookInfo.coverPayload))
	}
	var updated models.Project
	for _, item := range a.shelf.projects {
		if item.ID == project.ID {
			updated = item
		}
	}
	if updated.CoverImagePayload != nil || !updated.CoverImageExternal {
		t.Fatalf("project kept inline cover in memory: %+v", updated)
	}
	if a.session.Project.CoverImagePayload != nil || !a.session.Project.CoverImageExternal {
		t.Fatalf("session kept inline cover: %+v", a.session.Project)
	}
	if a.shelf.projectCoverSource(updated) == nil {
		t.Fatal("external cover did not decode from disk")
	}
	if _, err := os.Stat(filepath.Join(a.ws.Store().ProjectDir(project.ID), "cover.b64")); err != nil {
		t.Fatalf("external cover file missing: %v", err)
	}
	entry, err := backup.ReadExportProject(a.ws.Store(), a.settings, updated)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Project.CoverImagePayload == nil || *entry.Project.CoverImagePayload == "" {
		t.Fatal("archive export lost the external cover")
	}
	a.shelf.CreateBranch(updated)
	var branch models.Project
	for _, item := range a.shelf.projects {
		if item.ID != project.ID {
			branch = item
		}
	}
	if branch.ID == "" || !branch.CoverImageExternal {
		t.Fatalf("branch did not inherit cover: %+v", branch)
	}
	if cover, err := a.ws.Store().LoadProjectCover(branch.ID); err != nil || cover == "" {
		t.Fatalf("branch cover file = %q err=%v", cover, err)
	}
}
