package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/backup"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/engine/workspace"
)

// readManuscriptText joins the pages before the editor's window with the text the
// editor holds, so an export of a windowed book reads the store off the UI thread.
func TestReadManuscriptText(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("分页的书")
	if err != nil {
		t.Fatal(err)
	}
	whole := strings.Repeat("浓雾从码头漫上来。", 6000)
	if err := st.SaveBody(project.ID, whole, nil); err != nil {
		t.Fatal(err)
	}
	meta, err := st.LoadBodyMeta(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if meta == nil || meta.PageCount < 2 {
		t.Fatalf("the text was not paged: %+v", meta)
	}
	lastPage := meta.PageCount - 1
	tail, exists, err := st.LoadBodyPage(project.ID, lastPage)
	if err != nil || !exists {
		t.Fatalf("tail page %d: exists=%v err=%v", lastPage, exists, err)
	}

	ws := workspace.New(st)
	joined, err := readManuscriptText(ws, project.ID, lastPage, tail)
	if err != nil {
		t.Fatalf("readManuscriptText: %v", err)
	}
	if joined != whole {
		t.Fatalf("joined %d runes, the book holds %d", len([]rune(joined)), len([]rune(whole)))
	}

	windowOnly, err := readManuscriptText(ws, project.ID, 0, "只有窗口里的字。")
	if err != nil {
		t.Fatalf("readManuscriptText: %v", err)
	}
	if windowOnly != "只有窗口里的字。" {
		t.Fatalf("a book without pages produced %q", windowOnly)
	}
}

// readProjectArchive packs a closed book from disk, so the shelf can hand over a copy
// while another book is open.
func TestReadProjectArchivePacksAClosedBook(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("示例书乙")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveBody(project.ID, "浓雾漫上码头时，邮差刚到。", nil); err != nil {
		t.Fatal(err)
	}

	item, err := backup.ReadExportProject(st, models.NewSettings(), project)
	if err != nil {
		t.Fatalf("readExportProject: %v", err)
	}
	data, err := frarchive.ExportProjectJSON(
		item.Project, item.Payload, item.Universe, item.Source,
		item.Translations, item.Narrative, item.StoryGraph,
	)
	if err != nil {
		t.Fatalf("ExportProjectJSON: %v", err)
	}
	path := filepath.Join(dir, "out.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	backups, err := frarchive.ReadFile(path)
	if err != nil {
		t.Fatalf("the archive does not read back: %v", err)
	}
	if len(backups) != 1 || backups[0].Project.Title != "示例书乙" {
		t.Fatalf("the archive holds %d books", len(backups))
	}
	if !strings.Contains(backups[0].Payload.Manuscript, "浓雾漫上码头") {
		t.Fatalf("the archive body is %q", backups[0].Payload.Manuscript)
	}
	if backups[0].SourceText != "" {
		t.Fatalf("the manuscript landed in the translation source: %q", backups[0].SourceText)
	}
}

// A book whose payload is gone reports which read failed instead of producing a
// partial archive.
func TestReadProjectArchiveReportsAMissingPayload(t *testing.T) {
	dir := t.TempDir()
	st, err := store.New(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("断简")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(st.ProjectDir(project.ID), "payload.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.ReadExportProject(st, models.NewSettings(), project); err == nil ||
		!strings.Contains(err.Error(), "读取「断简」失败") {
		t.Fatalf("a book with no payload produced an export: %v", err)
	}
}
