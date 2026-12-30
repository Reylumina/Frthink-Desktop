package app

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func TestLegacyPagedBodyMigratesToSingleNewlines(t *testing.T) {
	a := newTestApp(t)
	project, err := a.ws.Store().CreateProject("旧稿")
	if err != nil {
		t.Fatal(err)
	}

	legacy := "第一章 开始\n\n" +
		strings.Repeat("甲", store.BodyPageSize*2) +
		"\n\n第二章 结束\n\n尾段。\n"
	chapters := models.ScanChapters(legacy)
	if len(chapters) != 2 {
		t.Fatalf("legacy chapters = %d", len(chapters))
	}
	anchor := models.UTF16Length("第一章 开始\n\n" + strings.Repeat("甲", 20))
	bookmark := models.UTF16Length("第一章 开始\n\n" + strings.Repeat("甲", 10))
	payload := models.NewProjectPayload()
	payload.Chapters = chapters
	payload.ContinuationAnchor = &anchor
	payload.ReaderOffset = anchor
	payload.ReaderBookmarkOffset = bookmark
	payload.BodyAppendReceipts = []models.BodyAppendReceipt{{
		ID:       "legacy-receipt",
		Location: models.UTF16Length("第一章 开始\n\n" + strings.Repeat("甲", 20)),
		Text:     "\n\n尾段。\n",
	}}

	if err := a.ws.Store().SaveBody(project.ID, legacy, chapters); err != nil {
		t.Fatal(err)
	}
	if err := a.ws.Store().SavePayload(project.ID, payload); err != nil {
		t.Fatal(err)
	}
	writeLegacyBodyMeta(t, a.ws.Store(), project.ID)

	a.shelf.loadProject(project)
	s := a.session
	if s == nil || s.BodyWindow == nil {
		t.Fatalf("legacy paged book did not open as a window: %+v", s)
	}
	body := models.NormalizeBody(legacy)
	got, err := s.FullManuscript(a)
	if err != nil || got != body.Text {
		t.Fatalf("pretty body = %q, want %q (err %v)", got, body.Text, err)
	}
	if strings.Contains(s.Body.String(), "\n\n") {
		t.Fatalf("loaded tail still contains blank lines: %q", s.Body.String())
	}
	meta, err := a.ws.Store().LoadBodyMeta(project.ID)
	if err != nil || meta == nil {
		t.Fatalf("meta = %+v, err %v", meta, err)
	}
	if meta.ParagraphFormat != models.BodyParagraphFormat {
		t.Fatalf("paragraph format = %d, want %d", meta.ParagraphFormat, models.BodyParagraphFormat)
	}
	if meta.PageStarts[s.BodyWindow.StartPage] != s.BodyWindow.StartUTF16 {
		t.Fatalf("window start = %d, page start = %d",
			s.BodyWindow.StartUTF16, meta.PageStarts[s.BodyWindow.StartPage])
	}
	if s.Payload.ContinuationAnchor == nil ||
		*s.Payload.ContinuationAnchor != body.MapUTF16(anchor) ||
		s.Payload.ReaderOffset != body.MapUTF16(anchor) ||
		s.Payload.ReaderBookmarkOffset != body.MapUTF16(bookmark) {
		t.Fatalf("anchors were not remapped: anchor=%v reader=%d bookmark=%d",
			s.Payload.ContinuationAnchor, s.Payload.ReaderOffset, s.Payload.ReaderBookmarkOffset)
	}
	if got, want := s.Payload.Chapters[1].Location, body.MapUTF16(chapters[1].Location); got != want {
		t.Fatalf("chapter location = %d, want %d", got, want)
	}
	if got := s.Payload.BodyAppendReceipts[0]; got.Location != body.MapUTF16(anchor) || got.Text != "\n尾段。\n" {
		t.Fatalf("receipt = %+v", got)
	}
	fullOnDisk, exists, err := a.ws.Store().LoadBody(project.ID)
	if err != nil || !exists || fullOnDisk != body.Text {
		t.Fatalf("migrated pages = %q, exists=%v, err=%v", fullOnDisk, exists, err)
	}
}

func writeLegacyBodyMeta(t *testing.T, st *store.Store, projectID string) {
	t.Helper()
	path := filepath.Join(st.ProjectDir(projectID), "body.meta.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var meta map[string]any
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	delete(meta, "paragraphFormat")
	data, err = json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.WriteFileAtomic(path, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestLoadEarlierPageClearsUndoHistory(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	text := strings.Repeat("甲", store.BodyPageSize*2) + "尾部"
	s.Body.Set(text)
	s.SaveNow(a)
	project := s.Project
	a.CloseProject()
	a.shelf.loadProject(project)
	s = a.session
	if s.BodyWindow == nil || s.BodyWindow.StartPage <= 0 {
		t.Fatalf("expected a paged window, got %+v", s.BodyWindow)
	}
	s.LoadEarlierPage(a)
	if s.BodyWindow.StartPage != 0 {
		t.Fatalf("start page = %d, want 0", s.BodyWindow.StartPage)
	}
	if s.Body.CanUndo() {
		t.Fatal("loading an earlier page left the undo stack populated")
	}
	if s.Body.Undo() {
		t.Fatal("undo shrank the editor after loading an earlier page")
	}
	full, err := s.FullManuscript(a)
	if err != nil || full != text {
		t.Fatalf("full manuscript len=%d err=%v", len(full), err)
	}
}

func TestLoadEarlierPageRejectsTruncatedPage(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	s := a.session
	s.Body.Set(strings.Repeat("甲", store.BodyPageSize*3))
	s.SaveNow(a)
	project := s.Project
	a.CloseProject()

	pagePath := filepath.Join(a.ws.Store().ProjectDir(project.ID), "body.pages", "0000.bin")
	if err := os.WriteFile(pagePath, []byte("短页"), 0o644); err != nil {
		t.Fatal(err)
	}

	a.shelf.loadProject(project)
	s = a.session
	if s.BodyWindow == nil {
		t.Fatal("large book did not open as a window")
	}
	before := s.BodyWindow.StartPage
	s.LoadEarlierPage(a)
	if s.BodyWindow.StartPage != before {
		t.Fatalf("start page moved from %d to %d after a truncated page", before, s.BodyWindow.StartPage)
	}
}
