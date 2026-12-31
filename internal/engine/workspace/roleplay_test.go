package workspace

import (
	"path/filepath"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/roleplay"
	"frthink/internal/core/store"
)

func TestRoleplayArchiveEncryptedRoundTripAndBackupInterop(t *testing.T) {
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ws := New(st)

	project := models.NewProject("演绎存档测试")
	if err := st.SaveProject(project); err != nil {
		t.Fatal(err)
	}
	payload := models.ProjectPayload{
		Manuscript: "正文第一章。",
	}
	if err := st.SavePayload(project.ID, payload); err != nil {
		t.Fatal(err)
	}

	// Missing archive returns (zero, false, nil).
	_, exists, err := ws.LoadRoleplayArchive(project.ID)
	if err != nil {
		t.Fatalf("LoadRoleplayArchive(missing) error: %v", err)
	}
	if exists {
		t.Fatal("expected exists=false for missing roleplay archive")
	}

	world := roleplay.World{
		Enabled:          true,
		StartLocationID:  "loc:main",
		PlayerLocationID: "loc:main",
		Clock:            roleplay.WorldClock{Year: 1, Month: 4, Day: 2, Slot: roleplay.SlotEvening},
		Locations:        []roleplay.Location{{ID: "loc:main", Name: "主场景"}},
		CharacterStates: map[string]roleplay.CharacterState{
			"c1": {LocationID: "loc:main", Mood: "愉快", DailyActivity: "喝茶"},
		},
	}
	sess := roleplay.NewSession("第一分支", world, "player")
	sess.Turns = append(sess.Turns, roleplay.Turn{
		ID:        "t1",
		Action:    roleplay.ActionPlay,
		Input:     "你好",
		Narration: "灯火渐明。",
	})
	arch := roleplay.Archive{
		FormatVersion: roleplay.ArchiveFormatV1,
		ActiveID:      sess.ID,
		Sessions:      []roleplay.Session{sess},
		World:         world,
	}

	if err := ws.SaveRoleplayArchive(project.ID, arch); err != nil {
		t.Fatalf("SaveRoleplayArchive error: %v", err)
	}

	loaded, exists, err := ws.LoadRoleplayArchive(project.ID)
	if err != nil {
		t.Fatalf("LoadRoleplayArchive error: %v", err)
	}
	if !exists {
		t.Fatal("expected exists=true after save")
	}
	if loaded.ActiveID != arch.ActiveID || len(loaded.Sessions) != 1 {
		t.Fatalf("unexpected loaded archive: active=%q sessions=%d", loaded.ActiveID, len(loaded.Sessions))
	}
	if loaded.Sessions[0].Title != "第一分支" || len(loaded.Sessions[0].Turns) != 1 {
		t.Fatalf("unexpected loaded session: %+v", loaded.Sessions[0])
	}
	if loaded.Sessions[0].World.CharacterStates["c1"].Mood != "愉快" {
		t.Fatalf("unexpected mood: %+v", loaded.Sessions[0].World.CharacterStates["c1"])
	}

	// Verify .frthink archive export/import round-trip preserves roleplayArchive.
	data, err := ws.ExportStoredBook(models.AppSettings{}, project)
	if err != nil {
		t.Fatalf("ExportStoredBook error: %v", err)
	}
	archivePath := filepath.Join(t.TempDir(), "book.frthink")
	if err := ws.WriteBytesAtomic(archivePath, data); err != nil {
		t.Fatalf("WriteBytesAtomic error: %v", err)
	}

	st2, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ws2 := New(st2)
	res := ws2.ImportArchive(archivePath, "")
	if res.ReadErr != nil || res.WriteErr != nil || res.Imported != 1 {
		t.Fatalf("ImportArchive failed: read=%v write=%v imported=%d", res.ReadErr, res.WriteErr, res.Imported)
	}
	if len(res.Backups) != 1 {
		t.Fatalf("expected 1 backup entry, got %d", len(res.Backups))
	}
	importedID := res.Backups[0].Project.ID
	reloaded, exists, err := ws2.LoadRoleplayArchive(importedID)
	if err != nil {
		t.Fatalf("LoadRoleplayArchive(reimported) error: %v", err)
	}
	if !exists {
		t.Fatal("expected exists=true for reimported roleplay archive")
	}
	if reloaded.ActiveID != arch.ActiveID || len(reloaded.Sessions) != 1 || reloaded.Sessions[0].Turns[0].Narration != "灯火渐明。" {
		t.Fatalf("reimported roleplay archive mismatch: %+v", reloaded)
	}
}
