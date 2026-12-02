package store

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

// testCipherWithKey builds a cipher from a repeated byte, so two stores can seal with
// different keys.
func testCipherWithKey(t *testing.T, fill byte) *Cipher {
	t.Helper()
	cipher, err := NewCipher(bytes.Repeat([]byte{fill}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return cipher
}

// Deleting a book has to remove every file that belongs to it, not only the metadata, or
// a later project that reuses the id would inherit stale pages.
func TestDeleteProjectRemovesEverything(t *testing.T) {
	st, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("删除")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveBody(project.ID, strings.Repeat("雨。\n", BodyPageSize), nil); err != nil {
		t.Fatal(err)
	}
	dir := st.ProjectDir(project.ID)
	if _, err := os.Stat(filepath.Join(dir, "payload.json")); err != nil {
		t.Fatalf("the project was not created: %v", err)
	}

	if err := st.DeleteProject(project.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the project directory survived the delete: %v", err)
	}
	// Deleting again is the ordinary case after a failed refresh, so it must not error.
	if err := st.DeleteProject(project.ID); err != nil {
		t.Fatalf("deleting a missing project failed: %v", err)
	}
}

// The open path asks this question before loading, so it has to answer for every state a
// directory can be in.
func TestHasPayloadTracksTheFile(t *testing.T) {
	st, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("载荷")
	if err != nil {
		t.Fatal(err)
	}
	if exists, err := st.HasPayload(project.ID); err != nil || !exists {
		t.Fatalf("a new project reported exists=%v err=%v", exists, err)
	}

	path := filepath.Join(st.ProjectDir(project.ID), "payload.json")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if exists, err := st.HasPayload(project.ID); err != nil || exists {
		t.Fatalf("a missing payload reported exists=%v err=%v", exists, err)
	}
	// An empty file is as unusable as a missing one, and LoadPayload would decode it
	// into a blank book.
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if exists, err := st.HasPayload(project.ID); err != nil || exists {
		t.Fatalf("an empty payload reported exists=%v err=%v", exists, err)
	}
	if exists, err := st.HasPayload("never-created"); err != nil || exists {
		t.Fatalf("an unknown project reported exists=%v err=%v", exists, err)
	}
}

// Touching a book is what the shelf uses to sort it to the front, so the revision and the
// timestamp both have to move and reach the disk.
func TestTouchProjectAdvancesRevision(t *testing.T) {
	st, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("排序")
	if err != nil {
		t.Fatal(err)
	}
	before := project.Revision
	touched, err := st.TouchProject(project)
	if err != nil {
		t.Fatal(err)
	}
	if touched.Revision != before+1 {
		t.Fatalf("revision = %d, want %d", touched.Revision, before+1)
	}
	if touched.UpdatedAt == project.UpdatedAt {
		t.Fatalf("UpdatedAt did not change: %v", project.UpdatedAt)
	}
	projects, err := st.LoadProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 || projects[0].Revision != touched.Revision {
		t.Fatalf("the stored revision is %+v, want %d", projects, touched.Revision)
	}
}

// HasBodyPages decides whether a missing page index is a fault, so it must tell a fresh
// project from one that has pages on disk.
func TestHasBodyPagesTracksThePages(t *testing.T) {
	st, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("分页")
	if err != nil {
		t.Fatal(err)
	}
	if st.HasBodyPages(project.ID) {
		t.Fatal("a new project reported body pages")
	}
	if err := st.SaveBody(project.ID, strings.Repeat("雨落在铁皮屋顶上。\n", BodyPageSize), nil); err != nil {
		t.Fatal(err)
	}
	if !st.HasBodyPages(project.ID) {
		t.Fatal("a saved book reported no body pages")
	}
	if st.HasBodyPages("never-created") {
		t.Fatal("an unknown project reported body pages")
	}
}

// The default root is where every book of every user lives; it has to be absolute and
// end in the product directory.
func TestDefaultRootIsAbsoluteAndNamed(t *testing.T) {
	root, err := DefaultRoot()
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(root) {
		t.Fatalf("root %q is not absolute", root)
	}
	if filepath.Base(root) != "Frthink" {
		t.Fatalf("root %q does not end in Frthink", root)
	}
}

// a payload sealed with another key must be reported as corrupted rather than decoded
// into an empty book, which is what the open path relies on.
func TestLoadPayloadRejectsAnotherStoresCipher(t *testing.T) {
	first, err := New(t.TempDir(), testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	project, err := first.CreateProject("换钥")
	if err != nil {
		t.Fatal(err)
	}
	payload := models.NewProjectPayload()
	payload.Manuscript = "只读一遍的书"
	if err := first.SavePayload(project.ID, payload); err != nil {
		t.Fatal(err)
	}
	second, err := New(first.Root, testCipherWithKey(t, 9))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := second.LoadPayload(project.ID); err == nil {
		t.Fatal("a payload sealed with another key loaded")
	}
}
