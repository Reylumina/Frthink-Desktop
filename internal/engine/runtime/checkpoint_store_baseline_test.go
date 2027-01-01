package runtime

import (
	"os"
	"path/filepath"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/revision"
	"frthink/internal/core/store"
	"frthink/internal/engine/workspace"
)

func TestBaselineWorkspaceCheckpointStores(t *testing.T) {
	checkNilWorkspaceCheckpointStores(t)
	checkUninitializedWorkspaceCheckpointStores(t)
	t.Run("style checkpoint store rooted at workspace", checkStyleCheckpointStoreRoot)
	t.Run("revision checkpoint store rooted at workspace", checkRevisionCheckpointStoreRoot)
}

func checkNilWorkspaceCheckpointStores(t *testing.T) {
	t.Helper()
	if StyleCheckpointStore(nil) != nil {
		t.Fatalf("StyleCheckpointStore(nil) != nil")
	}
	if RevisionCheckpointStore(nil) != nil {
		t.Fatalf("RevisionCheckpointStore(nil) != nil")
	}
	if HasStyleCheckpoint(nil, "task") || HasStyleCheckpoint(nil, "") || HasStyleCheckpoint(nil, "../escape") {
		t.Fatalf("HasStyleCheckpoint(nil) returned true")
	}
	if HasRevisionCheckpoint(nil, "key") || HasRevisionCheckpoint(nil, "") || HasRevisionCheckpoint(nil, "../escape") {
		t.Fatalf("HasRevisionCheckpoint(nil) returned true")
	}
}

func checkUninitializedWorkspaceCheckpointStores(t *testing.T) {
	t.Helper()
	ws := workspace.New(nil)
	if ws.Root() != "" {
		t.Fatalf("uninitialized workspace Root() = %q", ws.Root())
	}
	if StyleCheckpointStore(ws) != nil {
		t.Fatalf("StyleCheckpointStore(uninitialized) != nil")
	}
	if RevisionCheckpointStore(ws) != nil {
		t.Fatalf("RevisionCheckpointStore(uninitialized) != nil")
	}
	if HasStyleCheckpoint(ws, "task") || HasStyleCheckpoint(ws, "") {
		t.Fatalf("HasStyleCheckpoint(uninitialized) returned true")
	}
	if HasRevisionCheckpoint(ws, "key") || HasRevisionCheckpoint(ws, "") {
		t.Fatalf("HasRevisionCheckpoint(uninitialized) returned true")
	}
}

func newBaselineCheckpointWorkspace(t *testing.T) *workspace.Service {
	t.Helper()
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("store.New error = %v", err)
	}
	return workspace.New(st)
}

func checkStyleCheckpointStoreRoot(t *testing.T) {
	t.Helper()
	ws := newBaselineCheckpointWorkspace(t)
	checkStyleCheckpointRoundTrip(t, ws)
	checkStyleCheckpointKeySafety(t, ws)
}

func checkStyleCheckpointRoundTrip(t *testing.T, ws *workspace.Service) {
	t.Helper()
	cpStore := StyleCheckpointStore(ws)
	if cpStore == nil {
		t.Fatalf("StyleCheckpointStore(real workspace) = nil")
	}
	want := models.StyleCheckpoint{Completed: 2, Exclusions: []string{"rule"}, ResultID: "style-result"}
	if err := cpStore.Save("task-1", want); err != nil {
		t.Fatalf("style Save error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(ws.Root(), "style_checkpoints", "task-1.json")); err != nil {
		t.Fatalf("style checkpoint not rooted under ws.Root(): %v", err)
	}
	got, ok, err := cpStore.Load("task-1")
	if err != nil || !ok || got.Completed != want.Completed || got.ResultID != want.ResultID || len(got.Exclusions) != 1 || got.Exclusions[0] != "rule" {
		t.Fatalf("style Load = %+v, %v, %v", got, ok, err)
	}
	if !HasStyleCheckpoint(ws, "task-1") {
		t.Fatalf("HasStyleCheckpoint(saved) = false")
	}
}

func checkStyleCheckpointKeySafety(t *testing.T, ws *workspace.Service) {
	t.Helper()
	cpStore := StyleCheckpointStore(ws)
	dir := filepath.Join(ws.Root(), "style_checkpoints")
	if HasStyleCheckpoint(ws, "") || HasStyleCheckpoint(ws, "   ") || HasStyleCheckpoint(ws, "missing") {
		t.Fatalf("HasStyleCheckpoint reported a missing checkpoint")
	}
	dirtyKey := "../escape/style-task"
	if err := cpStore.Save(dirtyKey, models.StyleCheckpoint{Completed: 1, ResultID: "dirty"}); err != nil {
		t.Fatalf("style dirty Save error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".._escape_style-task.json")); err != nil {
		t.Fatalf("dirty style checkpoint escaped style_checkpoints: %v", err)
	}
	if !HasStyleCheckpoint(ws, dirtyKey) {
		t.Fatalf("HasStyleCheckpoint(dirty saved) = false")
	}
	if err := os.WriteFile(filepath.Join(dir, "corrupt.json"), []byte("{bad"), 0o600); err != nil {
		t.Fatalf("write corrupt style checkpoint: %v", err)
	}
	if HasStyleCheckpoint(ws, "corrupt") {
		t.Fatalf("HasStyleCheckpoint(corrupt) = true")
	}
}

func checkRevisionCheckpointStoreRoot(t *testing.T) {
	t.Helper()
	ws := newBaselineCheckpointWorkspace(t)
	checkRevisionCheckpointRoundTrip(t, ws)
	checkRevisionCheckpointKeySafety(t, ws)
}

func checkRevisionCheckpointRoundTrip(t *testing.T, ws *workspace.Service) {
	t.Helper()
	cpStore := RevisionCheckpointStore(ws)
	if cpStore == nil {
		t.Fatalf("RevisionCheckpointStore(real workspace) = nil")
	}
	want := revision.Manifest{
		Identity:   revision.TaskIdentity{ProjectID: "p1", MessageID: "m1", Mode: revision.ModeStructure},
		BatchCount: 2,
	}
	if err := cpStore.Save("rev-key", want); err != nil {
		t.Fatalf("revision Save error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(ws.Root(), "revision_checkpoints", "rev-key.json")); err != nil {
		t.Fatalf("revision checkpoint not rooted under ws.Root(): %v", err)
	}
	got, ok, err := cpStore.Load("rev-key")
	if err != nil || !ok || got.BatchCount != want.BatchCount ||
		got.Identity.ProjectID != "p1" || got.Identity.MessageID != "m1" || got.Identity.Mode != revision.ModeStructure {
		t.Fatalf("revision Load = %+v, %v, %v", got, ok, err)
	}
	if !HasRevisionCheckpoint(ws, "rev-key") {
		t.Fatalf("HasRevisionCheckpoint(saved) = false")
	}
}

func checkRevisionCheckpointKeySafety(t *testing.T, ws *workspace.Service) {
	t.Helper()
	cpStore := RevisionCheckpointStore(ws)
	dir := filepath.Join(ws.Root(), "revision_checkpoints")
	if HasRevisionCheckpoint(ws, "") || HasRevisionCheckpoint(ws, "   ") || HasRevisionCheckpoint(ws, "missing") {
		t.Fatalf("HasRevisionCheckpoint reported a missing checkpoint")
	}
	dirtyKey := "../escape/rev-task"
	if err := cpStore.Save(dirtyKey, revision.Manifest{BatchCount: 1}); err != nil {
		t.Fatalf("revision dirty Save error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".._escape_rev-task.json")); err != nil {
		t.Fatalf("dirty revision checkpoint escaped revision_checkpoints: %v", err)
	}
	if !HasRevisionCheckpoint(ws, dirtyKey) {
		t.Fatalf("HasRevisionCheckpoint(dirty saved) = false")
	}
	if err := os.WriteFile(filepath.Join(dir, "corrupt.json"), []byte("{bad"), 0o600); err != nil {
		t.Fatalf("write corrupt revision checkpoint: %v", err)
	}
	if HasRevisionCheckpoint(ws, "corrupt") {
		t.Fatalf("HasRevisionCheckpoint(corrupt) = true")
	}
}
