package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func newTestService(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	return New(st), st
}

func TestSettingsRoundTrip(t *testing.T) {
	ws, _ := newTestService(t)
	settings := models.NewSettings()
	settings.GlobalPreset = "workspace-preset"
	if err := ws.SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	loaded, err := ws.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if loaded.GlobalPreset != "workspace-preset" {
		t.Fatalf("loaded GlobalPreset = %q, want %q", loaded.GlobalPreset, "workspace-preset")
	}
	if err := ws.SaveSettingsJSON([]byte(`{"globalPreset":"raw-preset"}`)); err != nil {
		t.Fatalf("SaveSettingsJSON: %v", err)
	}
	loaded, err = ws.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings after JSON save: %v", err)
	}
	if loaded.GlobalPreset != "raw-preset" {
		t.Fatalf("loaded GlobalPreset = %q, want %q", loaded.GlobalPreset, "raw-preset")
	}
}

func TestCoverRoundTrip(t *testing.T) {
	ws, st := newTestService(t)
	project, err := st.CreateProject("Cover Book")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if ws.HasCover(project.ID) {
		t.Fatal("expected no cover initially")
	}
	if got := ws.CoverPath(project.ID); !strings.HasSuffix(got, filepath.Join(project.ID, "cover.b64")) {
		t.Fatalf("CoverPath = %q", got)
	}
	if err := ws.SaveCover(project.ID, "data:image/png;base64,AAAA"); err != nil {
		t.Fatalf("SaveCover: %v", err)
	}
	if !ws.HasCover(project.ID) {
		t.Fatal("expected HasCover to be true after SaveCover")
	}
	got, err := ws.LoadCover(project.ID)
	if err != nil {
		t.Fatalf("LoadCover: %v", err)
	}
	if got != "data:image/png;base64,AAAA" {
		t.Fatalf("LoadCover = %q", got)
	}
	if err := ws.DeleteCover(project.ID); err != nil {
		t.Fatalf("DeleteCover: %v", err)
	}
	if ws.HasCover(project.ID) {
		t.Fatal("expected no cover after DeleteCover")
	}
}

func TestSingleBookArchiveRoundTrip(t *testing.T) {
	srcWS, srcStore := newTestService(t)
	project, err := srcStore.CreateProject("Archive Book")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	payload, err := srcStore.LoadPayload(project.ID)
	if err != nil {
		t.Fatalf("LoadPayload: %v", err)
	}
	payload.Manuscript = "Harbor fog rolls in."
	if err := srcStore.SavePayload(project.ID, payload); err != nil {
		t.Fatalf("SavePayload: %v", err)
	}
	settings := models.NewSettings()
	data, err := srcWS.ExportBook(ExportBookInput{
		Project:  project,
		Payload:  payload,
		Settings: settings,
	})
	if err != nil {
		t.Fatalf("ExportBook: %v", err)
	}
	path := filepath.Join(t.TempDir(), "book.json")
	if err := srcWS.WriteBytesAtomic(path, data); err != nil {
		t.Fatalf("WriteBytesAtomic: %v", err)
	}

	dstWS, dstStore := newTestService(t)
	res := dstWS.ImportArchive(path, "owner-1")
	if res.ReadErr != nil || res.WriteErr != nil {
		t.Fatalf("ImportArchive readErr=%v writeErr=%v", res.ReadErr, res.WriteErr)
	}
	if res.Imported != 1 || len(res.Backups) != 1 {
		t.Fatalf("imported=%d backups=%d", res.Imported, len(res.Backups))
	}
	projects, err := dstStore.LoadProjects()
	if err != nil {
		t.Fatalf("LoadProjects: %v", err)
	}
	if len(projects) != 1 || projects[0].Title != "Archive Book" {
		t.Fatalf("projects = %+v", projects)
	}
	loadedPayload, err := dstStore.LoadPayload(projects[0].ID)
	if err != nil {
		t.Fatalf("LoadPayload: %v", err)
	}
	if loadedPayload.Manuscript != "Harbor fog rolls in." {
		t.Fatalf("manuscript = %q", loadedPayload.Manuscript)
	}
}

func TestFullBackupStreamRoundTrip(t *testing.T) {
	srcWS, srcStore := newTestService(t)
	project, err := srcStore.CreateProject("Backup Book")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if err := srcStore.SaveBody(project.ID, "Full backup body.", nil); err != nil {
		t.Fatalf("SaveBody: %v", err)
	}
	projects, err := srcStore.LoadProjects()
	if err != nil {
		t.Fatalf("LoadProjects: %v", err)
	}
	settings := models.NewSettings()
	settings.GlobalPreset = "backup-preset"
	source := FullBackupSource{
		Projects:      projects,
		Settings:      settings,
		SettingsValue: srcWS.SettingsObject(settings),
		CorpusValue:   BackupCorpusNode(settings),
		ActiveID:      project.ID,
	}
	backupPath := filepath.Join(t.TempDir(), "full.json")
	count, err := srcWS.WriteFullBackup(backupPath, source)
	if err != nil || count != 1 {
		t.Fatalf("WriteFullBackup count=%d err=%v", count, err)
	}

	dstWS, dstStore := newTestService(t)
	plan, err := dstWS.PlanFullImport(backupPath)
	if err != nil {
		t.Fatalf("PlanFullImport: %v", err)
	}
	defer func() { _ = plan.Close() }()
	tombstones, err := dstWS.LoadDeletionTombstones()
	if err != nil {
		t.Fatalf("LoadDeletionTombstones: %v", err)
	}
	job, err := dstWS.PrepareStreamingImport(plan, tombstones, LocalBackupState{
		OwnerID: "owner-2",
	})
	if err != nil {
		t.Fatalf("PrepareStreamingImport: %v", err)
	}
	_, imported, err := dstWS.ExecuteStreamingImport(plan, job)
	if err != nil || imported != 1 {
		t.Fatalf("ExecuteStreamingImport imported=%d err=%v", imported, err)
	}
	importedProjects, err := dstStore.LoadProjects()
	if err != nil {
		t.Fatalf("LoadProjects: %v", err)
	}
	if len(importedProjects) != 1 || importedProjects[0].Title != "Backup Book" {
		t.Fatalf("importedProjects = %+v", importedProjects)
	}
	importedPayload, err := dstStore.LoadPayload(importedProjects[0].ID)
	if err != nil {
		t.Fatalf("LoadPayload: %v", err)
	}
	if importedPayload.Manuscript != "Full backup body." {
		t.Fatalf("imported manuscript = %q, want %q", importedPayload.Manuscript, "Full backup body.")
	}
}

func TestMeasureStorageAndAppendBodyConflict(t *testing.T) {
	ws, _ := newTestService(t)
	if err := ws.WriteBytesAtomic(filepath.Join(ws.Root(), "sample.bin"), []byte("12345")); err != nil {
		t.Fatalf("WriteBytesAtomic: %v", err)
	}
	stats, err := ws.MeasureStorage()
	if err != nil {
		t.Fatalf("MeasureStorage: %v", err)
	}
	if stats.Bytes < 5 {
		t.Fatalf("MeasureStorage bytes = %d, want >= 5", stats.Bytes)
	}
	if _, err := os.Stat(filepath.Join(ws.Root(), "sample.bin")); err != nil {
		t.Fatalf("sample.bin missing: %v", err)
	}
	merged := AppendBodyConflict("line 1", "line 2", 3)
	if !strings.Contains(merged, "line 1") || !strings.Contains(merged, "v3") || !strings.Contains(merged, "line 2") {
		t.Fatalf("AppendBodyConflict = %q", merged)
	}
}

func TestProjectCRUDAndPayloadRoundTrip(t *testing.T) {
	ws, _ := newTestService(t)
	project, err := ws.CreateProject("Harbor Notes")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	projects, err := ws.LoadProjects()
	if err != nil || len(projects) != 1 || projects[0].ID != project.ID {
		t.Fatalf("LoadProjects got=%+v err=%v", projects, err)
	}
	has, err := ws.HasPayload(project.ID)
	if err != nil || !has {
		t.Fatalf("HasPayload got=%v err=%v", has, err)
	}
	payload, err := ws.LoadPayload(project.ID)
	if err != nil {
		t.Fatalf("LoadPayload: %v", err)
	}
	payload.Manuscript = "First line."
	if err := ws.SavePayload(project.ID, payload); err != nil {
		t.Fatalf("SavePayload: %v", err)
	}
	if err := ws.SaveSource(project.ID, "Original text"); err != nil {
		t.Fatalf("SaveSource: %v", err)
	}
	source, err := ws.LoadSource(project.ID)
	if err != nil || source != "Original text" {
		t.Fatalf("LoadSource got=%q err=%v", source, err)
	}
	segs := []models.TranslationSegment{
		models.NewTranslationSegment("owner-1", project.ID, "hash-1", 0, "Translated text"),
	}
	if err := ws.SaveTranslations(project.ID, segs); err != nil {
		t.Fatalf("SaveTranslations: %v", err)
	}
	loadedSegs, err := ws.LoadTranslations(project.ID)
	if err != nil || len(loadedSegs) != 1 || loadedSegs[0].Payload != "Translated text" {
		t.Fatalf("LoadTranslations got=%+v err=%v", loadedSegs, err)
	}
	project.Title = "Harbor Notes v2"
	if err := ws.SaveProject(project); err != nil {
		t.Fatalf("SaveProject: %v", err)
	}
	touched, err := ws.TouchProject(project)
	if err != nil || touched.Revision <= project.Revision {
		t.Fatalf("TouchProject got rev=%d err=%v", touched.Revision, err)
	}
	if err := ws.DeleteProject(project.ID); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	if err := ws.RecordDeletionTombstone(project.ID); err != nil {
		t.Fatalf("RecordDeletionTombstone: %v", err)
	}
	remaining, err := ws.LoadProjects()
	if err != nil || len(remaining) != 0 {
		t.Fatalf("LoadProjects after delete got=%+v err=%v", remaining, err)
	}
}

func TestBodyWindowAndDraftJournalHelpers(t *testing.T) {
	ws, _ := newTestService(t)
	project, err := ws.CreateProject("Paged Book")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	text := strings.Repeat("甲乙丙丁戊己庚辛壬癸", 7000)
	meta, err := ws.SaveBodyWindow(project.ID, text, 0, 0, 0, models.ScanChapters(text))
	if err != nil || meta == nil {
		t.Fatalf("SaveBodyWindow meta=%v err=%v", meta, err)
	}
	if BodyInline(meta.PageCount) {
		t.Fatalf("expected paged body for pageCount=%d", meta.PageCount)
	}
	if !ws.HasBodyPages(project.ID) {
		t.Fatal("expected HasBodyPages to be true")
	}
	loadedMeta, err := ws.LoadBodyMeta(project.ID)
	if err != nil || loadedMeta == nil || loadedMeta.PageCount != meta.PageCount {
		t.Fatalf("LoadBodyMeta got=%+v err=%v", loadedMeta, err)
	}
	page0, exists, err := ws.LoadBodyPage(project.ID, 0)
	if err != nil || !exists || page0 == "" {
		t.Fatalf("LoadBodyPage(0) exists=%v len=%d err=%v", exists, len(page0), err)
	}
	joined, err := ws.LoadBodyRange(project.ID, 0, meta.PageCount)
	if err != nil || joined != text {
		t.Fatalf("LoadBodyRange mismatch len=%d want=%d err=%v", len(joined), len(text), err)
	}
	full, exists, err := ws.LoadBody(project.ID)
	if err != nil || !exists || full != text {
		t.Fatalf("LoadBody mismatch exists=%v len=%d want=%d err=%v", exists, len(full), len(text), err)
	}
	journal := models.IncrementalDraftJournal{
		ProjectID:   project.ID,
		BaseVersion: project.Revision,
		Deltas: []models.IncrementalDraftDelta{
			{ID: "d1", Seq: 1, Start: 0, Text: "draft", Timestamp: 1},
		},
		UpdatedAt: 1,
	}
	if err := ws.SaveDraftJournal(journal); err != nil {
		t.Fatalf("SaveDraftJournal: %v", err)
	}
	loadedJournal, err := ws.LoadDraftJournal(project.ID)
	if err != nil || len(loadedJournal.Deltas) != 1 || loadedJournal.Deltas[0].Text != "draft" {
		t.Fatalf("LoadDraftJournal got=%+v err=%v", loadedJournal, err)
	}
	if err := ws.ClearDraftJournal(project.ID); err != nil {
		t.Fatalf("ClearDraftJournal: %v", err)
	}
	cleared, err := ws.LoadDraftJournal(project.ID)
	if err != nil || len(cleared.Deltas) != 0 {
		t.Fatalf("LoadDraftJournal after clear got=%+v err=%v", cleared, err)
	}
}

func TestSharedSourcesHelpers(t *testing.T) {
	ws, _ := newTestService(t)
	docs := []models.LocalSourceDocument{
		{
			ID:        "doc-1",
			Name:      "Notes.txt",
			MediaType: "text/plain",
			Content:   "Shared reference body",
		},
	}
	if err := ws.SaveSharedSources(docs); err != nil {
		t.Fatalf("SaveSharedSources: %v", err)
	}
	meta, err := ws.LoadSharedSourcesMeta()
	if err != nil || len(meta.Documents) != 1 || meta.Documents[0].ID != "doc-1" {
		t.Fatalf("LoadSharedSourcesMeta got=%+v err=%v", meta, err)
	}
	content, err := ws.LoadSharedSourceContent("doc-1")
	if err != nil || content != "Shared reference body" {
		t.Fatalf("LoadSharedSourceContent got=%q err=%v", content, err)
	}
}
