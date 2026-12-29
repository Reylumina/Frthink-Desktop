package store

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestBodyPagesRoundTrip(t *testing.T) {
	st, err := New(t.TempDir(), testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("分页")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Repeat("夜风穿过空街。", 9000) + "😀结尾"
	chapters := []models.Chapter{{ID: "c1", Title: "第一章", Location: 0}}
	if err := st.SaveBody(project.ID, text, chapters); err != nil {
		t.Fatal(err)
	}
	meta, err := st.LoadBodyMeta(project.ID)
	if err != nil || meta == nil {
		t.Fatalf("meta = %+v, err = %v", meta, err)
	}
	raw, err := os.ReadFile(filepath.Join(st.ProjectDir(project.ID), "body.pages", "0000.bin"))
	if err != nil || !IsEncrypted(raw) || bytes.Contains(raw, []byte("夜风")) {
		t.Fatalf("page is not encrypted: err=%v", err)
	}
	if meta.PageCount < 2 || meta.UTF16Length != models.UTF16Length(text) || meta.CharacterCount != len([]rune(text)) {
		t.Fatalf("meta = %+v", meta)
	}
	for index := range meta.PageCount {
		page, exists, err := st.LoadBodyPage(project.ID, index)
		if err != nil || !exists || page == "" {
			t.Fatalf("page %d exists=%v err=%v", index, exists, err)
		}
		if models.UTF16Length(page) > BodyPageSize {
			t.Fatalf("page %d length = %d", index, models.UTF16Length(page))
		}
	}
	loaded, exists, err := st.LoadBody(project.ID)
	if err != nil || !exists || loaded != text {
		t.Fatalf("loaded len=%d exists=%v err=%v", len(loaded), exists, err)
	}
}

func TestBodyPagesAvoidSplittingSurrogates(t *testing.T) {
	st, err := New(t.TempDir(), testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	project, _ := st.CreateProject("代理对")
	text := strings.Repeat("a", BodyPageSize-1) + "😀" + strings.Repeat("b", BodyPageSize)
	if err := st.SaveBody(project.ID, text, nil); err != nil {
		t.Fatal(err)
	}
	meta, err := st.LoadBodyMeta(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(meta.PageStarts) < 2 || meta.PageStarts[1] != BodyPageSize-1 {
		t.Fatalf("page starts = %v", meta.PageStarts)
	}
	loaded, _, err := st.LoadBody(project.ID)
	if err != nil || loaded != text {
		t.Fatalf("loaded len=%d err=%v", len(loaded), err)
	}
}

func TestBodyWindowKeepsPrefix(t *testing.T) {
	st, err := New(t.TempDir(), testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("窗口")
	if err != nil {
		t.Fatal(err)
	}
	prefix := strings.Repeat("甲", BodyPageSize)
	oldTail := strings.Repeat("乙", 8000)
	if err := st.SaveBody(project.ID, prefix+oldTail, []models.Chapter{{ID: "c1", Title: "序章", Location: 0}}); err != nil {
		t.Fatal(err)
	}
	newTail := strings.Repeat("丙", 100)
	chapters := []models.Chapter{{ID: "c2", Title: "第二章", Location: 0}}
	meta, err := st.SaveBodyWindow(project.ID, newTail, 1, BodyPageSize, BodyPageSize, chapters)
	if err != nil {
		t.Fatal(err)
	}
	loaded, _, err := st.LoadBody(project.ID)
	if err != nil || loaded != prefix+newTail {
		t.Fatalf("loaded len=%d err=%v", len(loaded), err)
	}
	if meta == nil {
		t.Fatal("SaveBodyWindow returned nil meta")
	}
	if meta.PageCount != 2 || len(meta.Chapters) != 2 || meta.Chapters[1].Location != BodyPageSize {
		t.Fatalf("meta = %+v", meta)
	}
	if len(meta.PageStarts) != 2 || meta.PageStarts[1] != BodyPageSize {
		t.Fatalf("page starts = %v", meta.PageStarts)
	}
	if _, exists, _ := st.LoadBodyPage(project.ID, 2); exists {
		t.Fatal("stale page was not removed")
	}
}

func TestBodyWindowSkipsUnchangedPageWrites(t *testing.T) {
	st, err := New(t.TempDir(), testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("跳过未变页")
	if err != nil {
		t.Fatal(err)
	}
	prefix := strings.Repeat("甲", BodyPageSize)
	if err := st.SaveBody(project.ID, prefix+strings.Repeat("乙", 100), nil); err != nil {
		t.Fatal(err)
	}
	pagePath, err := st.bodyPagePath(project.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	meta, err := st.SaveBodyWindow(project.ID, strings.Repeat("乙", 100), 1, BodyPageSize, BodyPageSize, nil)
	if err != nil || meta == nil || meta.PageCount != 2 {
		t.Fatalf("unchanged save meta=%+v err=%v", meta, err)
	}
	after, err := os.ReadFile(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("unchanged body page was rewritten")
	}

	meta, err = st.SaveBodyWindow(project.ID, strings.Repeat("丙", 100), 1, BodyPageSize, BodyPageSize, nil)
	if err != nil || meta == nil {
		t.Fatalf("changed save meta=%+v err=%v", meta, err)
	}
	changed, err := os.ReadFile(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(after, changed) {
		t.Fatal("changed body page kept old ciphertext")
	}
	loaded, _, err := st.LoadBody(project.ID)
	if err != nil || loaded != prefix+strings.Repeat("丙", 100) {
		t.Fatalf("loaded len=%d err=%v", len(loaded), err)
	}
}

func TestCopyBody(t *testing.T) {
	st, err := New(t.TempDir(), testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	source, _ := st.CreateProject("原书")
	target, _ := st.CreateProject("分支")
	text := strings.Repeat("正文", 30000)
	if err := st.SaveBody(source.ID, text, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.CopyBody(source.ID, target.ID); err != nil {
		t.Fatal(err)
	}
	loaded, _, err := st.LoadBody(target.ID)
	if err != nil || loaded != text {
		t.Fatalf("loaded len=%d err=%v", len(loaded), err)
	}

	// Copying a shorter book over a longer one removes stale trailing pages.
	shorter, _ := st.CreateProject("短书")
	if err := st.SaveBody(shorter.ID, "短内容", nil); err != nil {
		t.Fatal(err)
	}
	if err := st.CopyBody(shorter.ID, target.ID); err != nil {
		t.Fatal(err)
	}
	if _, exists, _ := st.LoadBodyPage(target.ID, 1); exists {
		t.Fatal("stale trailing page in target was not removed by CopyBody")
	}
}

func TestBodyPageRangesFinalUTF16End(t *testing.T) {
	text := strings.Repeat("a", BodyPageSize+100)
	ranges := bodyPageRanges(text)
	if len(ranges) != 2 {
		t.Fatalf("expected 2 pages, got %d", len(ranges))
	}
	last := ranges[len(ranges)-1]
	if last.utf16Start != BodyPageSize || last.utf16End != BodyPageSize+100 {
		t.Fatalf("unexpected final page range: %+v", last)
	}
}
