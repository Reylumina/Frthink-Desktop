package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"frthink/internal/core/models"
)

func testCipher(t *testing.T) *Cipher {
	t.Helper()
	cipher, err := NewCipher(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return cipher
}

func TestCipherRoundTrip(t *testing.T) {
	cipher := testCipher(t)
	sealed, err := cipher.Seal([]byte("书稿"))
	if err != nil {
		t.Fatal(err)
	}
	if !IsEncrypted(sealed) {
		t.Fatal("sealed payload is not marked encrypted")
	}
	if bytes.Contains(sealed, []byte("书稿")) {
		t.Fatal("sealed payload leaks plaintext")
	}
	plain, err := cipher.Open(sealed)
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != "书稿" {
		t.Fatalf("plain = %q", plain)
	}
}

func TestStoreProjectRoundTrip(t *testing.T) {
	root := t.TempDir()
	st, err := New(root, testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("测试书")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := st.LoadPayload(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	payload.Manuscript = "正文"
	payload.World.LongTermRules = "规则"
	if err := st.SavePayload(project.ID, payload); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "projects", project.ID, "payload.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !IsEncrypted(raw) {
		t.Fatal("payload.json is not encrypted")
	}
	loaded, err := st.LoadPayload(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Manuscript != "正文" || loaded.World.LongTermRules != "规则" {
		t.Fatalf("loaded = %+v", loaded)
	}
	projects, err := st.LoadProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 || projects[0].Title != "测试书" {
		t.Fatalf("projects = %+v", projects)
	}
}

func TestLoadPayloadRejectsWrongKey(t *testing.T) {
	root := t.TempDir()
	st, err := New(root, testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("测试书")
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := st.LoadPayload(project.ID)
	payload.Manuscript = "正文"
	if err := st.SavePayload(project.ID, payload); err != nil {
		t.Fatal(err)
	}
	other, err := NewCipher(bytes.Repeat([]byte{8}, 32))
	if err != nil {
		t.Fatal(err)
	}
	st.Cipher = other
	if _, err := st.LoadPayload(project.ID); !errors.Is(err, ErrCorrupted) {
		t.Fatalf("err = %v, want ErrCorrupted", err)
	}
}

func TestTranslationFilesRoundTrip(t *testing.T) {
	root := t.TempDir()
	st, err := New(root, testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("翻译测试")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveSource(project.ID, "Hello. World."); err != nil {
		t.Fatal(err)
	}
	segments := []models.TranslationSegment{
		models.NewTranslationSegment("owner", project.ID, models.ContentHash("Hello."), 0, "你好。"),
	}
	if err := st.SaveTranslations(project.ID, segments); err != nil {
		t.Fatal(err)
	}
	source, err := st.LoadSource(project.ID)
	if err != nil || source != "Hello. World." {
		t.Fatalf("source = %q, err = %v", source, err)
	}
	loaded, err := st.LoadTranslations(project.ID)
	if err != nil || len(loaded) != 1 || loaded[0].Payload != "你好。" {
		t.Fatalf("translations = %+v, err = %v", loaded, err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "projects", project.ID, "translations.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !IsEncrypted(raw) {
		t.Fatal("translations.json is not encrypted")
	}
}

func TestNarrativeFileRoundTrip(t *testing.T) {
	root := t.TempDir()
	st, err := New(root, testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("叙事测试")
	if err != nil {
		t.Fatal(err)
	}
	if data, err := st.LoadNarrative(project.ID); err != nil || data != nil {
		t.Fatalf("missing narrative = %s, %v", data, err)
	}
	if err := st.SaveNarrative(project.ID, []byte(`{"atNodeID":"n1"}`)); err != nil {
		t.Fatal(err)
	}
	data, err := st.LoadNarrative(project.ID)
	if err != nil || string(data) != `{"atNodeID":"n1"}` {
		t.Fatalf("narrative = %s, err = %v", data, err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "projects", project.ID, "narrative.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !IsEncrypted(raw) {
		t.Fatal("narrative.json is not encrypted")
	}
}

func TestStoryGraphFileRoundTrip(t *testing.T) {
	root := t.TempDir()
	st, err := New(root, testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("剧情图测试")
	if err != nil {
		t.Fatal(err)
	}
	if data, err := st.LoadStoryGraph(project.ID); err != nil || data != nil {
		t.Fatalf("missing graph = %s, %v", data, err)
	}
	if err := st.SaveStoryGraph(project.ID, []byte(`{"rootNodeID":"root"}`)); err != nil {
		t.Fatal(err)
	}
	data, err := st.LoadStoryGraph(project.ID)
	if err != nil || string(data) != `{"rootNodeID":"root"}` {
		t.Fatalf("graph = %s, err = %v", data, err)
	}
}

func TestSettingsDefaults(t *testing.T) {
	root := t.TempDir()
	st, err := New(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := st.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings.OwnerID == "" || len(settings.Providers) == 0 {
		t.Fatalf("settings = %+v", settings)
	}
	settings.Theme = models.ThemeDark
	if err := st.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Theme != models.ThemeDark {
		t.Fatalf("theme = %q", loaded.Theme)
	}
}

func TestMergeDeletionTombstonesKeepsNewest(t *testing.T) {
	st, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.MergeDeletionTombstones([]models.ProjectDeletionTombstone{
		{ProjectID: "book-1", MarkedAt: 100},
		{ProjectID: "book-2", MarkedAt: 200},
	}); err != nil {
		t.Fatal(err)
	}
	items, err := st.MergeDeletionTombstones([]models.ProjectDeletionTombstone{
		{ProjectID: "book-1", MarkedAt: 50},
		{ProjectID: "book-1", MarkedAt: 300},
		{ProjectID: "", MarkedAt: 400},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("tombstones = %+v", items)
	}
	byID := map[string]int64{}
	for _, item := range items {
		byID[item.ProjectID] = item.MarkedAt
	}
	if byID["book-1"] != 300 || byID["book-2"] != 200 {
		t.Fatalf("tombstones = %+v", items)
	}
}

func TestSharedSourcesRoundTrip(t *testing.T) {
	st, err := New(t.TempDir(), testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	docs := []models.LocalSourceDocument{{
		ID:               "shared-1",
		Name:             "共享设定",
		MediaType:        "text/plain",
		Content:          "跨书共享的设定内容",
		EnabledForPrompt: true,
		SendWholeSource:  true,
		ImportedAt:       1700000000000,
	}}
	if err := st.SaveSharedSources(docs); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(st.Root, "shared-sources.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !IsEncrypted(raw) {
		t.Fatal("shared-sources.json is stored in plaintext")
	}
	got, err := st.LoadSharedSources()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Documents) != 1 || got.Documents[0].ID != "shared-1" ||
		got.Documents[0].Content != docs[0].Content {
		t.Fatalf("shared sources = %+v", got.Documents)
	}
}

func TestSharedSourcesMissingFileIsEmpty(t *testing.T) {
	st, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.LoadSharedSources()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Documents) != 0 {
		t.Fatalf("shared sources = %+v", got.Documents)
	}
}

func TestDeletionTombstonesRoundTrip(t *testing.T) {
	st, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.RecordDeletionTombstone("book-1"); err != nil {
		t.Fatal(err)
	}
	items, err := st.LoadDeletionTombstones()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ProjectID != "book-1" || items[0].MarkedAt <= 0 {
		t.Fatalf("tombstones = %+v", items)
	}
	if err := st.ClearDeletionTombstone("book-1"); err != nil {
		t.Fatal(err)
	}
	items, err = st.LoadDeletionTombstones()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("tombstones after clear = %+v", items)
	}
}

func TestInvalidProjectIDRejected(t *testing.T) {
	st, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, badID := range []string{"", ".", "..", "../escape", `a\b`} {
		if err := st.SaveProject(models.Project{ID: badID}); err == nil {
			t.Fatalf("SaveProject(%q) should fail", badID)
		}
		if err := st.DeleteProject(badID); err == nil {
			t.Fatalf("DeleteProject(%q) should fail", badID)
		}
		if _, err := st.LoadPayload(badID); err == nil {
			t.Fatalf("LoadPayload(%q) should fail", badID)
		}
		if err := st.SavePayload(badID, models.NewProjectPayload()); err == nil {
			t.Fatalf("SavePayload(%q) should fail", badID)
		}
		if _, _, err := st.LoadBody(badID); err == nil {
			t.Fatalf("LoadBody(%q) should fail", badID)
		}
		if err := st.SaveBody(badID, "text", nil); err == nil {
			t.Fatalf("SaveBody(%q) should fail", badID)
		}
	}
}

func TestConcurrentDeletionTombstones(t *testing.T) {
	st, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			id := fmt.Sprintf("book-%d", idx)
			if err := st.RecordDeletionTombstone(id); err != nil {
				t.Errorf("RecordDeletionTombstone(%s): %v", id, err)
			}
		}(i)
	}
	wg.Wait()
	items, err := st.LoadDeletionTombstones()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 16 {
		t.Fatalf("expected 16 tombstones, got %d", len(items))
	}
}
