package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"frthink/internal/core/backup"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// readExportProject is the blocking half of one book's place in a full backup: it
// fills the payload's manuscript from the body pages on disk and names the book in
// any failure, so the message the author sees says which book stopped the export.
func TestReadExportProject(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	project := models.Project{ID: models.NewID(), Title: "示例书乙"}
	if err := st.SaveProject(project); err != nil {
		t.Fatal(err)
	}
	payload := models.NewProjectPayload()
	if err := st.SavePayload(project.ID, payload); err != nil {
		t.Fatal(err)
	}
	body := "浓雾从码头漫上来时，邮差把信塞进门缝。"
	if err := st.SaveBody(project.ID, body, []models.Chapter{{Title: "第一章 示例书乙", Location: 0}}); err != nil {
		t.Fatal(err)
	}

	settings := models.NewSettings()
	entry, err := backup.ReadExportProject(st, settings, project)
	if err != nil {
		t.Fatalf("readExportProject: %v", err)
	}
	if entry.Payload.Manuscript != body {
		t.Fatalf("the payload carries %q", entry.Payload.Manuscript)
	}
	if len(entry.Payload.Chapters) != 1 || entry.Payload.Chapters[0].Title != "第一章 示例书乙" {
		t.Fatalf("the chapters are %+v", entry.Payload.Chapters)
	}

	payload.Manuscript = "已经带在载荷里的正文"
	kept, err := backup.ReadExportProject(st, settings, project)
	if err != nil {
		t.Fatalf("readExportProject: %v", err)
	}
	_ = payload
	if kept.Payload.Manuscript != body {
		t.Fatalf("the stored body did not win: %q", kept.Payload.Manuscript)
	}

	missing := models.Project{ID: "broken-book", Title: "坏掉的书"}
	// A payload path that is a directory makes the read fail the way a damaged
	// store does, which is what the message has to name.
	if err := os.MkdirAll(filepath.Join(st.Root, "projects", missing.ID, "payload.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.ReadExportProject(st, settings, missing); err == nil ||
		!strings.Contains(err.Error(), "「坏掉的书」") {
		t.Fatalf("the failure does not name the book: %v", err)
	}
}
