package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

// The blocking half of an import runs on its own goroutine, so it is tested on its
// own: reading, decoding, the size guard and the chapter scan, without a session in
// sight.
func TestReadManuscriptFileGuardsAndScans(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "正文.txt")
	body := "第一章 灯与钥匙\n\n雨落在某城的铁皮屋顶上。\n\n第二章 关门\n\n没有人应。\n"
	if err := os.WriteFile(good, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	text, chapters, err := readManuscriptFile(good)
	if err != nil {
		t.Fatal(err)
	}
	if text != body {
		t.Fatalf("text = %q", text)
	}
	if len(chapters) != 2 {
		t.Fatalf("chapters = %d, want 2", len(chapters))
	}

	empty := filepath.Join(dir, "空.txt")
	if err := os.WriteFile(empty, []byte("  \n\t\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readManuscriptFile(empty); err == nil || !strings.Contains(err.Error(), "没有正文内容") {
		t.Fatalf("a blank file reported %v", err)
	}

	if _, _, err := readManuscriptFile(filepath.Join(dir, "missing.txt")); err == nil {
		t.Fatalf("a missing file reported no error")
	}
}

// Applying an imported body replaces the manuscript, clears the offsets that pointed
// into the old text and saves.
func TestApplyManuscriptResetsTheOffsets(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("导入正文")
	s := a.session
	anchor := 12
	boundary := 8
	s.Payload.ContinuationAnchor = &anchor
	s.Payload.SceneBoundaryOffset = &boundary
	s.Payload.NarrativeSyncOffset = 40
	s.BodyWindow = nil

	body := "第一章 灯与钥匙\n\n雨落在某城的铁皮屋顶上。\n"
	a.applyManuscript(s, body, models.ScanChapters(body))

	if got := s.Editor.String(); got != body {
		t.Fatalf("editor = %q", got)
	}
	if s.Payload.Manuscript != body || len(s.Payload.Chapters) != 1 {
		t.Fatalf("payload = %q with %d chapters", s.Payload.Manuscript, len(s.Payload.Chapters))
	}
	if s.Payload.ContinuationAnchor != nil || s.Payload.SceneBoundaryOffset != nil || s.Payload.NarrativeSyncOffset != 0 {
		t.Fatalf("offsets survived the import")
	}
}

// The translation source reader carries the same guard, with the wider 50 MiB limit.
func TestReadTranslationSourceDecodes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "原文.txt")
	body := "第一段。\n\n第二段。\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	text, err := readTranslationSource(path)
	if err != nil || text != body {
		t.Fatalf("text = %q, err = %v", text, err)
	}
	if _, err := readTranslationSource(filepath.Join(t.TempDir(), "missing.txt")); err == nil {
		t.Fatalf("a missing file reported no error")
	}
}
