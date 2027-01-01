package backup

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func newBaselineStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	return st
}

func TestBaselineStreamBounds(t *testing.T) {
	empty := Stream(nil, Source{})
	assertBaselineEmptyStream(t, empty)

	source := Source{
		Projects:   []models.Project{{ID: "p1", Title: "Book"}},
		ActiveID:   "p1",
		Tombstones: []models.ProjectDeletionTombstone{{ProjectID: "p1", MarkedAt: 10}},
		SharedSources: []models.LocalSourceDocument{
			{ID: "s1", Name: "Notes", Content: "inline content"},
		},
	}
	assertBaselinePopulatedStream(t, Stream(nil, source))
}

func assertBaselineEmptyStream(t *testing.T, empty frarchive.FullBackupStream) {
	t.Helper()
	if empty.ProjectCount != 0 || empty.SharedSourceCount != 0 || empty.ActiveProjectID != "" {
		t.Fatalf("zero source stream = %+v", empty)
	}
	if empty.Settings != nil || empty.Corpus != nil || empty.Tombstones != nil {
		t.Fatalf("zero source carried settings/corpus/tombstones")
	}
	if _, err := empty.ProjectAt(0); err == nil {
		t.Fatalf("ProjectAt(0) on empty source returned nil error")
	}
	if _, err := empty.ProjectAt(-1); err == nil {
		t.Fatalf("ProjectAt(-1) on empty source returned nil error")
	}
	if _, err := empty.SharedSourceAt(0); err == nil {
		t.Fatalf("SharedSourceAt(0) on empty source returned nil error")
	}
}

func assertBaselinePopulatedStream(t *testing.T, stream frarchive.FullBackupStream) {
	t.Helper()
	if stream.ProjectCount != 1 || stream.SharedSourceCount != 1 || stream.ActiveProjectID != "p1" {
		t.Fatalf("stream counts = %+v", stream)
	}
	if len(stream.Tombstones) != 1 || stream.Tombstones[0].ProjectID != "p1" {
		t.Fatalf("stream tombstones = %+v", stream.Tombstones)
	}
	for _, index := range []int{-1, 1} {
		if _, err := stream.ProjectAt(index); err == nil {
			t.Errorf("ProjectAt(%d) out of range returned nil error", index)
		}
	}
	if _, err := stream.SharedSourceAt(-1); err == nil {
		t.Fatalf("SharedSourceAt(-1) returned nil error")
	}
	if _, err := stream.SharedSourceAt(1); err == nil {
		t.Fatalf("SharedSourceAt(1) returned nil error")
	}
	doc, err := stream.SharedSourceAt(0)
	if err != nil || doc.Content != "inline content" || doc.ID != "s1" {
		t.Fatalf("SharedSourceAt(0) = %+v, err = %v", doc, err)
	}
}

func baselineImportHeader(shared int, tombstones ...models.ProjectDeletionTombstone) *frarchive.FullBackupPlan {
	return &frarchive.FullBackupPlan{Header: frarchive.FullBackupHeader{
		SharedSourceCount:  shared,
		DeletionTombstones: tombstones,
	}}
}

func TestBaselinePrepareImport(t *testing.T) {
	t.Run("shared sources unreadable", runBaselinePrepareImportSharedUnreadable)
	t.Run("zero local state", runBaselinePrepareImportZeroLocalState)
	t.Run("shared state cloned", runBaselinePrepareImportSharedCloned)
	t.Run("tombstones delete and clear projects", runBaselinePrepareImportTombstones)
	t.Run("delete project with invalid id", runBaselinePrepareImportInvalidID)
}

func runBaselinePrepareImportSharedUnreadable(t *testing.T) {
	t.Helper()
	_, err := PrepareImport(baselineImportHeader(1), nil, LocalState{SharedSourcesErr: "denied"})
	if err == nil {
		t.Fatalf("PrepareImport returned nil error for unreadable shared sources")
	}
}

func runBaselinePrepareImportZeroLocalState(t *testing.T) {
	t.Helper()
	job, err := PrepareImport(baselineImportHeader(0), nil, LocalState{OwnerID: "owner"})
	if err != nil {
		t.Fatalf("PrepareImport error = %v", err)
	}
	if job == nil || job.OwnerID != "owner" || job.HasShared || job.HasTombstoneWork {
		t.Fatalf("job = %+v", job)
	}
	if job.LocalSources != nil || job.DeleteProjects != nil || job.ClearTombstones != nil {
		t.Fatalf("zero local state produced non-empty import job: %+v", job)
	}
}

func runBaselinePrepareImportSharedCloned(t *testing.T) {
	t.Helper()
	local := LocalState{
		SharedSources:  []models.LocalSourceDocument{{ID: "s1", Name: "a"}},
		SharedRunes:    map[string]int{"s1": 3},
		SharedPreviews: map[string]string{"s1": "abc"},
	}
	job, err := PrepareImport(baselineImportHeader(1), nil, local)
	if err != nil {
		t.Fatalf("PrepareImport error = %v", err)
	}
	if !job.HasShared || len(job.LocalSources) != 1 {
		t.Fatalf("job shared = %+v", job)
	}
	local.SharedSources[0].Name = "mutated"
	local.SharedRunes["s1"] = 99
	local.SharedPreviews["s1"] = "mutated"
	if job.LocalSources[0].Name != "a" || job.LocalRunes["s1"] != 3 || job.LocalPreviews["s1"] != "abc" {
		t.Fatalf("job shared state was not cloned: %+v", job)
	}
}

func runBaselinePrepareImportTombstones(t *testing.T) {
	t.Helper()
	existing := []models.ProjectDeletionTombstone{
		{ProjectID: "delete-me", MarkedAt: 100},
		{ProjectID: "keep-me", MarkedAt: 100},
	}
	incoming := []models.ProjectDeletionTombstone{
		{ProjectID: "delete-me", MarkedAt: 200},
		{ProjectID: "skip-zero", MarkedAt: 0},
		{ProjectID: "", MarkedAt: 500},
	}
	local := LocalState{Projects: []models.Project{
		{ID: "delete-me", UpdatedAt: models.DateFromMillis(150)},
		{ID: "keep-me", UpdatedAt: models.DateFromMillis(300)},
		{ID: "unrelated", UpdatedAt: models.DateFromMillis(50)},
	}}
	job, err := PrepareImport(baselineImportHeader(0, incoming...), existing, local)
	if err != nil {
		t.Fatalf("PrepareImport error = %v", err)
	}
	if !job.HasTombstoneWork {
		t.Fatalf("expected tombstone work")
	}
	if !reflect.DeepEqual(job.DeletedIDs, []string{"delete-me"}) {
		t.Fatalf("DeletedIDs = %v, want [delete-me]", job.DeletedIDs)
	}
	if !reflect.DeepEqual(job.ClearTombstones, []string{"keep-me"}) {
		t.Fatalf("ClearTombstones = %v, want [keep-me]", job.ClearTombstones)
	}
	if len(job.DeleteProjects) != 1 || job.DeleteProjects[0].ID != "delete-me" {
		t.Fatalf("DeleteProjects = %+v", job.DeleteProjects)
	}
	if !reflect.DeepEqual(job.IncomingTombstones, incoming) {
		t.Fatalf("IncomingTombstones = %+v, want %+v", job.IncomingTombstones, incoming)
	}
}

func runBaselinePrepareImportInvalidID(t *testing.T) {
	t.Helper()
	existing := []models.ProjectDeletionTombstone{{ProjectID: "bad/id", MarkedAt: 10}}
	local := LocalState{Projects: []models.Project{
		{ID: "bad/id", UpdatedAt: models.DateFromMillis(5)},
	}}
	if _, err := PrepareImport(baselineImportHeader(0), existing, local); err == nil {
		t.Fatalf("PrepareImport accepted invalid project id")
	}
}

func TestBaselineTransactionAndCopy(t *testing.T) {
	st := newBaselineStore(t)

	t.Run("begin transaction nil ids closes twice", func(t *testing.T) {
		runBaselineBeginTransactionNilIDs(t, st)
	})

	t.Run("begin transaction rejects invalid ids", func(t *testing.T) {
		runBaselineBeginTransactionInvalidIDs(t, st)
	})

	t.Run("begin transaction rejects file project path", func(t *testing.T) {
		runBaselineBeginTransactionFileProject(t, st)
	})

	t.Run("missing and existing project snapshots", func(t *testing.T) {
		runBaselineBeginTransactionMissingProject(t, st)
	})

	t.Run("capture and rollback restore file and remove new path", func(t *testing.T) {
		runBaselineCaptureRollback(t, st)
	})

	t.Run("capture directory snapshot", func(t *testing.T) {
		runBaselineCaptureDirectory(t, st)
	})

	t.Run("copy file and dir tree", func(t *testing.T) {
		runBaselineCopyFileAndTree(t)
	})
}

func runBaselineBeginTransactionNilIDs(t *testing.T, st *store.Store) {
	t.Helper()
	txn, err := BeginTransaction(st, nil)
	if err != nil {
		t.Fatalf("BeginTransaction error = %v", err)
	}
	if txn == nil {
		t.Fatalf("BeginTransaction returned nil transaction")
	}
	txn.Close()
	txn.Close()
}

func runBaselineBeginTransactionInvalidIDs(t *testing.T, st *store.Store) {
	t.Helper()
	for _, id := range []string{"", ".", "..", "a/b", `a\b`} {
		if _, err := BeginTransaction(st, []string{id}); err == nil {
			t.Errorf("BeginTransaction accepted invalid id %q", id)
		}
	}
}

func runBaselineBeginTransactionFileProject(t *testing.T, st *store.Store) {
	t.Helper()
	dir := st.ProjectDir("file-project")
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(dir, []byte("not a dir"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if _, err := BeginTransaction(st, []string{"file-project"}); err == nil {
		t.Fatalf("BeginTransaction accepted a file as project dir")
	}
}

func runBaselineBeginTransactionMissingProject(t *testing.T, st *store.Store) {
	t.Helper()
	txn, err := BeginTransaction(st, []string{"new-project"})
	if err != nil {
		t.Fatalf("BeginTransaction error = %v", err)
	}
	defer txn.Close()
	if len(txn.projects) != 1 || txn.projects[0].existed {
		t.Fatalf("projects = %+v", txn.projects)
	}
}

func runBaselineCaptureRollback(t *testing.T, st *store.Store) {
	t.Helper()
	root, txn := baselineBeginRollback(t, st)
	defer txn.Close()
	assertBaselineRollbackRestoresFile(t, txn, filepath.Join(root, "keep.txt"))
	assertBaselineRollbackRemovesNewPath(t, txn, root)
}

func baselineBeginRollback(t *testing.T, st *store.Store) (string, *Transaction) {
	t.Helper()
	root := t.TempDir()
	file := filepath.Join(root, "keep.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	txn, err := BeginTransaction(st, nil)
	if err != nil {
		t.Fatalf("BeginTransaction error = %v", err)
	}
	return root, txn
}

func assertBaselineRollbackRestoresFile(t *testing.T, txn *Transaction, file string) {
	t.Helper()
	snapshot, err := txn.CapturePath(file)
	if err != nil {
		t.Fatalf("CapturePath error = %v", err)
	}
	if !snapshot.existed || snapshot.isDir || snapshot.saved == "" {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	if err := os.WriteFile(file, []byte("changed"), 0o600); err != nil {
		t.Fatalf("overwrite: %v", err)
	}
	sentinel := errors.New("boom")
	if err := txn.RollbackResult(sentinel, snapshot); !errors.Is(err, sentinel) {
		t.Fatalf("RollbackResult = %v, want wrapped boom", err)
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "hello" {
		t.Fatalf("restored file = %q, err = %v", data, err)
	}
}

func assertBaselineRollbackRemovesNewPath(t *testing.T, txn *Transaction, root string) {
	t.Helper()
	missing := filepath.Join(root, "new.txt")
	missingSnapshot, err := txn.CapturePath(missing)
	if err != nil {
		t.Fatalf("CapturePath missing error = %v", err)
	}
	if missingSnapshot.existed || missingSnapshot.path != missing {
		t.Fatalf("missing snapshot = %+v", missingSnapshot)
	}
	if err := os.WriteFile(missing, []byte("created"), 0o600); err != nil {
		t.Fatalf("write missing: %v", err)
	}
	if err := txn.RollbackResult(nil, missingSnapshot); err != nil {
		t.Fatalf("RollbackResult(nil) = %v", err)
	}
	if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("new path still exists after rollback: %v", err)
	}
}

func runBaselineCaptureDirectory(t *testing.T, st *store.Store) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "tree")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	txn, err := BeginTransaction(st, nil)
	if err != nil {
		t.Fatalf("BeginTransaction error = %v", err)
	}
	defer txn.Close()
	snapshot, err := txn.CapturePath(dir)
	if err != nil {
		t.Fatalf("CapturePath dir error = %v", err)
	}
	if !snapshot.existed || !snapshot.isDir {
		t.Fatalf("dir snapshot = %+v", snapshot)
	}
}

func runBaselineCopyFileAndTree(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	runBaselineCopyFile(t, root)
	runBaselineCopyDirTree(t, root)
}

func runBaselineCopyFile(t *testing.T, root string) {
	t.Helper()
	src := filepath.Join(root, "src.txt")
	dst := filepath.Join(root, "dst.txt")
	if err := os.WriteFile(src, []byte("payload"), 0o600); err != nil {
		t.Fatalf("write src: %v", err)
	}
	if err := CopyFileStreaming(src, dst); err != nil {
		t.Fatalf("CopyFileStreaming error = %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil || string(data) != "payload" {
		t.Fatalf("copied = %q, err = %v", data, err)
	}
	if err := CopyFileStreaming(filepath.Join(root, "missing.txt"), filepath.Join(root, "x.txt")); err == nil {
		t.Fatalf("CopyFileStreaming accepted missing source")
	}
}

func runBaselineCopyDirTree(t *testing.T, root string) {
	t.Helper()
	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(filepath.Join(tree, "nested"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tree, "nested", "file.txt"), []byte("nested"), 0o600); err != nil {
		t.Fatalf("write nested: %v", err)
	}
	out := filepath.Join(root, "tree-copy")
	if err := CopyDirTree(tree, out); err != nil {
		t.Fatalf("CopyDirTree error = %v", err)
	}
	copied, err := os.ReadFile(filepath.Join(out, "nested", "file.txt"))
	if err != nil || string(copied) != "nested" {
		t.Fatalf("copied tree file = %q, err = %v", copied, err)
	}
	src := filepath.Join(root, "src.txt")
	if err := CopyDirTree(src, filepath.Join(root, "not-dir")); err == nil {
		t.Fatalf("CopyDirTree accepted a file source")
	}
	if err := CopyDirTree(filepath.Join(root, "missing"), filepath.Join(root, "y")); err == nil {
		t.Fatalf("CopyDirTree accepted missing source")
	}
}

func TestBaselineEnsurePayloadHelpers(t *testing.T) {
	st := newBaselineStore(t)
	payload := models.ProjectPayload{}

	if err := EnsurePayloadBody(st, &payload, "missing-project"); err != nil {
		t.Fatalf("EnsurePayloadBody error = %v", err)
	}
	if payload.Manuscript != "" {
		t.Fatalf("EnsurePayloadBody changed empty manuscript: %q", payload.Manuscript)
	}

	if err := EnsurePayloadChat(st, &payload, "missing-project"); err != nil {
		t.Fatalf("EnsurePayloadChat no ref error = %v", err)
	}
	payload.Messages = []models.ChatMessage{{ID: "m1"}}
	if err := EnsurePayloadChat(st, &payload, "missing-project"); err != nil {
		t.Fatalf("EnsurePayloadChat with messages error = %v", err)
	}
	if len(payload.Messages) != 1 || payload.Messages[0].ID != "m1" {
		t.Fatalf("EnsurePayloadChat modified inline messages: %+v", payload.Messages)
	}
}

func TestBaselineWriteImportedBookRoundTrip(t *testing.T) {
	st := newBaselineStore(t)
	assertBaselineImportedBookRejectsInvalidID(t, st)
	project, payload := writeBaselineImportedBook(t, st)
	assertBaselineImportedBookProjects(t, st, project)
	assertBaselineImportedBookPayload(t, st, project, payload)
	assertBaselineImportedBookArtifacts(t, st, project)
}

func assertBaselineImportedBookRejectsInvalidID(t *testing.T, st *store.Store) {
	t.Helper()
	if err := WriteImportedBook(st, "owner", frarchive.Backup{}); err == nil {
		t.Fatalf("WriteImportedBook accepted project with invalid id")
	}
}

func writeBaselineImportedBook(t *testing.T, st *store.Store) (models.Project, models.ProjectPayload) {
	t.Helper()
	project := models.NewProject("Book One")
	payload := models.NewProjectPayload()
	payload.Manuscript = "第一章 开始\n正文内容"
	backup := frarchive.Backup{
		Project:         project,
		Payload:         payload,
		SourceText:      "source text",
		Translations:    []models.TranslationSegment{{Segment: 0, Payload: "译文"}},
		Narrative:       json.RawMessage(`{"nodes":[]}`),
		StoryGraph:      json.RawMessage(`{"edges":[]}`),
		RoleplayArchive: json.RawMessage(`{"version":1}`),
		UniverseEntries: []models.UniverseEntry{{ID: "u1", Title: "U"}},
	}
	if err := WriteImportedBook(st, "owner-1", backup); err != nil {
		t.Fatalf("WriteImportedBook error = %v", err)
	}
	return project, payload
}

func assertBaselineImportedBookProjects(t *testing.T, st *store.Store, project models.Project) {
	t.Helper()
	projects, err := st.LoadProjects()
	if err != nil || len(projects) != 1 || projects[0].ID != project.ID {
		t.Fatalf("LoadProjects = %+v, err = %v", projects, err)
	}
}

func assertBaselineImportedBookPayload(t *testing.T, st *store.Store, project models.Project, payload models.ProjectPayload) {
	t.Helper()
	loadedPayload, err := st.LoadPayload(project.ID)
	if err != nil {
		t.Fatalf("LoadPayload error = %v", err)
	}
	if loadedPayload.Manuscript != payload.Manuscript {
		t.Fatalf("manuscript = %q, want %q", loadedPayload.Manuscript, payload.Manuscript)
	}
}

func assertBaselineImportedBookArtifacts(t *testing.T, st *store.Store, project models.Project) {
	t.Helper()
	source, err := st.LoadSource(project.ID)
	if err != nil || source != "source text" {
		t.Fatalf("source = %q, err = %v", source, err)
	}
	translations, err := st.LoadTranslations(project.ID)
	if err != nil || len(translations) != 1 {
		t.Fatalf("translations = %+v, err = %v", translations, err)
	}
	if translations[0].Owner != "owner-1" || translations[0].Project != project.ID || translations[0].ID == "" {
		t.Fatalf("translation ownership = %+v", translations[0])
	}
	narrative, err := st.LoadNarrative(project.ID)
	if err != nil || string(narrative) != `{"nodes":[]}` {
		t.Fatalf("narrative = %s, err = %v", narrative, err)
	}
	graph, err := st.LoadStoryGraph(project.ID)
	if err != nil || string(graph) != `{"edges":[]}` {
		t.Fatalf("story graph = %s, err = %v", graph, err)
	}
	roleplay, err := st.LoadRoleplayArchiveRaw(project.ID)
	if err != nil || string(roleplay) != `{"version":1}` {
		t.Fatalf("roleplay archive = %s, err = %v", roleplay, err)
	}
}
