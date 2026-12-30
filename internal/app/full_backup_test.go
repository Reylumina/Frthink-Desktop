package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/backup"
	"frthink/internal/core/models"
)

// A full archive is the migration unit: every book, the settings the apps
// exchange, the shared reference library and the deletion tombstones. The
// per-book batch export writes one file per book and stays separate.
func TestFullBackupCarriesEveryBookAndSharedSource(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("第一本")
	a.session.Body.Set("第一本的正文。")
	a.session.SaveNow(a)
	a.NewProject("第二本")
	a.session.Body.Set("第二本的正文。")
	a.session.SaveNow(a)

	a.settings.GlobalPreset = "全量预设"
	a.sharedSources.docs = []models.LocalSourceDocument{{
		ID: "shared-1", Name: "设定集", Content: "海雾常年不散。",
		EnabledForPrompt: true, SendWholeSource: true,
		PromptStartCodePoint: -1, PromptEndCodePoint: -1,
		ImportedAt: models.Now().UnixMilli(),
	}}

	source, err := a.archive.snapshotFullBackup()
	if err != nil {
		t.Fatal(err)
	}
	data, count, err := backup.Document(a.ws.Store(), source)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("the archive carries %d books, want 2", count)
	}
	path := filepath.Join(t.TempDir(), "full.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	full, err := frarchive.ReadFull(path)
	if err != nil {
		t.Fatalf("the exported archive does not read back: %v", err)
	}
	if len(full.Projects) != 2 {
		t.Fatalf("projects = %d, want 2", len(full.Projects))
	}
	if len(full.SharedSources) != 1 || full.SharedSources[0].Name != "设定集" {
		t.Fatalf("shared sources = %+v", full.SharedSources)
	}
	var settings map[string]any
	if err := json.Unmarshal(full.Settings, &settings); err != nil {
		t.Fatal(err)
	}
	if settings["globalPreset"] != "全量预设" {
		t.Fatalf("settings = %+v", settings)
	}
}
