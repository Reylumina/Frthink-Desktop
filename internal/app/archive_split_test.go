package app

import (
	"testing"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/backup"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// ImportBooks is the half of an import that runs on the goroutine: it writes
// the books and hands the shared entries back, so the caller merges them on the
// UI thread with the rest of the state.
func TestWriteArchiveSharedEntries(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	payload := models.NewProjectPayload()
	first := models.Project{ID: models.NewID(), Title: "第一本"}
	second := models.Project{ID: models.NewID(), Title: "第二本"}
	backups := []frarchive.Backup{
		{
			Project: first,
			Payload: payload,
			UniverseEntries: []models.UniverseEntry{
				{ID: "u1", Kind: models.UniversePreset, Title: "某城叙事视角", Body: "第三人称限知"},
			},
		},
		{
			Project:         second,
			Payload:         payload,
			UniverseEntries: []models.UniverseEntry{{ID: "u2", Kind: models.UniversePreset, Title: "雨夜"}},
		},
	}

	shared, imported, err := backup.ImportBooks(st, "owner-1", backups)
	if err != nil {
		t.Fatalf("ImportBooks: %v", err)
	}
	if imported != 2 || len(shared) != 2 {
		t.Fatalf("imported %d books with %d shared entries", imported, len(shared))
	}
	for _, id := range []string{first.ID, second.ID} {
		if _, err := st.LoadPayload(id); err != nil {
			t.Fatalf("the book %s was not written: %v", id, err)
		}
	}
}
