package app

import (
	"os"
	"path/filepath"
	"testing"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/backup"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
	"frthink/internal/engine/workspace"
)

func TestFullBackupStreamsToFileAndImports(t *testing.T) {
	source := newTestApp(t)
	source.NewProject("第一本")
	source.session.Body.Set("第一本的正文。")
	source.session.SaveNow(source)
	source.NewProject("第二本")
	source.session.Body.Set("第二本的正文。")
	source.session.SaveNow(source)
	source.settings.GlobalPreset = "流式预设"
	source.sharedSources.docs = []models.LocalSourceDocument{{
		ID: "shared-stream", Name: "设定集", Content: "海雾常年不散。",
		EnabledForPrompt: true, SendWholeSource: true,
		PromptStartCodePoint: -1, PromptEndCodePoint: -1,
		ImportedAt: models.Now().UnixMilli(),
	}}

	snapshot, err := source.archive.snapshotFullBackup()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "full.json")
	count, err := backup.WriteFile(path, source.ws.Store(), snapshot)
	if err != nil || count != 2 {
		t.Fatalf("writeFullBackupFile count=%d err=%v", count, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	full, err := frarchive.ParseFull(raw)
	if err != nil {
		t.Fatalf("streamed archive does not parse: %v", err)
	}
	if len(full.Projects) != 2 || len(full.SharedSources) != 1 {
		t.Fatalf("archive projects=%d shared=%d", len(full.Projects), len(full.SharedSources))
	}

	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	target := New(workspace.New(st))
	target.archive.importFullBackupFile(path)
	if target.lastError != "" {
		t.Fatalf("import reported %q", target.lastError)
	}
	if len(target.shelf.projects) != 2 {
		t.Fatalf("imported %d projects, want 2", len(target.shelf.projects))
	}
	for _, project := range target.shelf.projects {
		payload, err := st.LoadPayload(project.ID)
		if err != nil {
			t.Fatalf("load %q: %v", project.Title, err)
		}
		want := "第一本的正文。"
		if project.Title == "第二本" {
			want = "第二本的正文。"
		}
		if payload.Manuscript != want {
			t.Fatalf("%q manuscript = %q, want %q", project.Title, payload.Manuscript, want)
		}
	}
	if len(target.sharedSources.docs) != 1 {
		t.Fatalf("shared sources = %+v", target.sharedSources.docs)
	}
	content, err := st.LoadSharedSourceContent(target.sharedSources.docs[0].ID)
	if err != nil || content != "海雾常年不散。" {
		t.Fatalf("stored shared source = %q err=%v", content, err)
	}
	if target.settings.GlobalPreset != "流式预设" {
		t.Fatalf("preset = %q", target.settings.GlobalPreset)
	}
}

func TestStreamingFullBackupRollsBackWhenLaterWriteFails(t *testing.T) {
	source := newTestApp(t)
	source.NewProject("导入书")
	source.session.Body.Set("正文。")
	source.session.SaveNow(source)
	source.sharedSources.docs = []models.LocalSourceDocument{{
		ID: "shared-rollback", Name: "存档", Content: "存档内容", ImportedAt: 2,
	}}
	snapshot, err := source.archive.snapshotFullBackup()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "full.json")
	if _, err := backup.WriteFile(path, source.ws.Store(), snapshot); err != nil {
		t.Fatal(err)
	}

	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	target := New(workspace.New(st))
	target.sharedSources.docs = []models.LocalSourceDocument{{
		ID: "shared-local", Name: "本地", Content: "本地内容", ImportedAt: 1,
	}}
	if err := os.MkdirAll(filepath.Join(st.Root, "shared-sources.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	target.archive.importFullBackupFile(path)
	if len(target.shelf.projects) != 0 {
		t.Fatalf("failed import left %d projects behind", len(target.shelf.projects))
	}
	projects, err := st.LoadProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 0 {
		t.Fatalf("failed import left project dirs: %+v", projects)
	}
	if len(target.sharedSources.docs) != 1 || target.sharedSources.docs[0].ID != "shared-local" {
		t.Fatalf("shared sources changed after rollback: %+v", target.sharedSources.docs)
	}
}

func TestStreamingFullBackupDeletesTombstonedLocalBook(t *testing.T) {
	source := newTestApp(t)
	source.NewProject("新书")
	source.session.Body.Set("新正文。")
	source.session.SaveNow(source)
	snapshot, err := source.archive.snapshotFullBackup()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	target := New(workspace.New(st))
	old := models.NewProject("旧书")
	if err := st.SaveProject(old); err != nil {
		t.Fatal(err)
	}
	if err := st.SavePayload(old.ID, models.NewProjectPayload()); err != nil {
		t.Fatal(err)
	}
	target.shelf.RefreshProjects()
	now := models.Now().UnixMilli() + 1000
	snapshot.Tombstones = []models.ProjectDeletionTombstone{{ProjectID: old.ID, MarkedAt: now}}
	path := filepath.Join(t.TempDir(), "full.json")
	if _, err := backup.WriteFile(path, source.ws.Store(), snapshot); err != nil {
		t.Fatal(err)
	}
	target.archive.importFullBackupFile(path)
	if len(target.shelf.projects) != 1 || target.shelf.projects[0].Title != "新书" {
		t.Fatalf("projects after tombstoned import = %+v", target.shelf.projects)
	}
	if _, err := os.Stat(st.ProjectDir(old.ID)); !os.IsNotExist(err) {
		t.Fatalf("tombstoned project directory still exists: %v", err)
	}
}
