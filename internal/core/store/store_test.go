package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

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

func TestCipherSealInPlaceHandlesTightAndSpareCapacity(t *testing.T) {
	cipher := testCipher(t)
	for _, text := range []string{"", "书稿", strings.Repeat("长正文。", 500)} {
		plain := []byte(text)
		tight := slices.Clip(plain)
		sealed, err := cipher.SealInPlace(tight)
		if err != nil {
			t.Fatal(err)
		}
		if !IsEncrypted(sealed) {
			t.Fatal("sealed in place is not encrypted")
		}
		opened, err := cipher.Open(sealed)
		if err != nil || string(opened) != text {
			t.Fatalf("round trip = %q err=%v", opened, err)
		}
		loose := make([]byte, 0, len(plain)+64)
		loose = append(loose, plain...)
		sealed, err = cipher.SealInPlace(loose)
		if err != nil {
			t.Fatal(err)
		}
		opened, err = cipher.Open(sealed)
		if err != nil || string(opened) != text {
			t.Fatalf("loose round trip = %q err=%v", opened, err)
		}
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

func TestSharedSourcesIndexSeparatesContentFiles(t *testing.T) {
	root := t.TempDir()
	st, err := New(root, testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	docs := []models.LocalSourceDocument{
		{
			ID: "shared-a", Name: "资料甲", Content: "甲的内容。",
			EnabledForPrompt: true, SendWholeSource: true,
			PromptStartCodePoint: -1, PromptEndCodePoint: -1, ImportedAt: 1,
		},
		{
			ID: "shared-b", Name: "资料乙", Content: "乙的正文。",
			EnabledForPrompt: true, SendWholeSource: true,
			PromptStartCodePoint: -1, PromptEndCodePoint: -1, ImportedAt: 2,
		},
	}
	if err := st.SaveSharedSources(docs); err != nil {
		t.Fatal(err)
	}
	indexRaw, err := os.ReadFile(filepath.Join(root, "shared-sources.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !IsEncrypted(indexRaw) || bytes.Contains(indexRaw, []byte("甲的内容")) {
		t.Fatal("shared source index is not encrypted or still carries inline content")
	}
	entries, err := os.ReadDir(st.sharedSourcesDir())
	if err != nil || len(entries) != 2 {
		t.Fatalf("content files = %d, err = %v", len(entries), err)
	}
	for _, entry := range entries {
		raw, err := os.ReadFile(filepath.Join(st.sharedSourcesDir(), entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if !IsEncrypted(raw) || bytes.Contains(raw, []byte("的内容")) || bytes.Contains(raw, []byte("的正文")) {
			t.Fatalf("content file %s is not encrypted properly", entry.Name())
		}
	}

	meta, err := st.LoadSharedSourcesMeta()
	if err != nil {
		t.Fatal(err)
	}
	if len(meta.Documents) != 2 {
		t.Fatalf("meta documents = %+v", meta.Documents)
	}
	for _, doc := range meta.Documents {
		if doc.Content != "" {
			t.Fatalf("metadata retained content: %+v", doc)
		}
	}
	if meta.ContentRunes["shared-a"] != 5 || meta.Previews["shared-a"] != "甲的内容。" {
		t.Fatalf("meta stats = %+v / %+v", meta.ContentRunes, meta.Previews)
	}
	content, err := st.LoadSharedSourceContent("shared-b")
	if err != nil || content != "乙的正文。" {
		t.Fatalf("loaded content = %q, err = %v", content, err)
	}

	// Saving a renamed metadata-only document keeps the content file intact.
	renamed := meta.Documents[0]
	renamed.Name = "资料甲改名"
	if err := st.SaveSharedSources([]models.LocalSourceDocument{renamed}); err != nil {
		t.Fatal(err)
	}
	content, err = st.LoadSharedSourceContent("shared-a")
	if err != nil || content != "甲的内容。" {
		t.Fatalf("renamed content = %q, err = %v", content, err)
	}
	entries, err = os.ReadDir(st.sharedSourcesDir())
	if err != nil || len(entries) != 1 {
		t.Fatalf("orphan content files were not cleaned: %d, err = %v", len(entries), err)
	}
}

func TestSaveSharedSourcesPropagatesIndexReadErrors(t *testing.T) {
	root := t.TempDir()
	st, err := New(root, testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	wrongKey, err := NewCipher(bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatal(err)
	}
	original, err := wrongKey.Seal([]byte(`{"version":1,"documents":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	path := st.sharedSourcesPath()
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	err = st.SaveSharedSources([]models.LocalSourceDocument{{ID: "doc", Content: "新内容"}})
	if !errors.Is(err, ErrCorrupted) {
		t.Fatalf("SaveSharedSources error = %v, want ErrCorrupted", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, after) {
		t.Fatal("corrupted shared-sources index was overwritten")
	}
}

func TestLegacyInlineSharedSourcesMigrateToContentFiles(t *testing.T) {
	root := t.TempDir()
	cipher := testCipher(t)
	st, err := New(root, cipher)
	if err != nil {
		t.Fatal(err)
	}
	legacyContent := strings.Repeat("旧资料正文。", 20) + "末尾标记"
	legacy := SharedSources{Version: 1, Documents: []models.LocalSourceDocument{{
		ID: "legacy", Name: "旧资料", Content: legacyContent,
		EnabledForPrompt: true, SendWholeSource: true,
		PromptStartCodePoint: -1, PromptEndCodePoint: -1, ImportedAt: 1,
	}}}
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := cipher.Seal(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(st.sharedSourcesPath(), sealed, 0o600); err != nil {
		t.Fatal(err)
	}

	meta, err := st.LoadSharedSourcesMeta()
	if err != nil {
		t.Fatal(err)
	}
	if len(meta.Documents) != 1 || meta.Documents[0].Content != "" {
		t.Fatalf("legacy inline content was not externalized: %+v", meta.Documents)
	}
	if meta.ContentRunes["legacy"] != len([]rune(legacyContent)) {
		t.Fatalf("legacy rune count = %d", meta.ContentRunes["legacy"])
	}
	content, err := st.LoadSharedSourceContent("legacy")
	if err != nil || content != legacyContent {
		t.Fatalf("migrated content = %q err=%v", content, err)
	}
	indexRaw, err := os.ReadFile(st.sharedSourcesPath())
	if err != nil {
		t.Fatal(err)
	}
	plain, err := cipher.Open(indexRaw)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(plain, []byte("末尾标记")) || bytes.Contains(plain, []byte(`"content"`)) {
		t.Fatal("legacy migration left content in the metadata index")
	}
}

func TestProjectCoverStoredExternallyAndMigrated(t *testing.T) {
	root := t.TempDir()
	st, err := New(root, testCipher(t))
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("封面书")
	if err != nil {
		t.Fatal(err)
	}
	cover := "data:image/png;base64,AAAA"
	project.CoverImagePayload = &cover
	if err := st.SaveProject(project); err != nil {
		t.Fatal(err)
	}
	projectJSON, err := os.ReadFile(filepath.Join(st.ProjectDir(project.ID), "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(projectJSON, []byte("AAAA")) || bytes.Contains(projectJSON, []byte("coverImagePayload")) {
		t.Fatalf("project.json still carries the inline cover: %s", projectJSON)
	}
	coverRaw, err := os.ReadFile(filepath.Join(st.ProjectDir(project.ID), "cover.b64"))
	if err != nil || !IsEncrypted(coverRaw) {
		t.Fatalf("cover file is missing or not encrypted: err=%v", err)
	}
	loaded, err := st.LoadProjects()
	if err != nil || len(loaded) != 1 {
		t.Fatalf("projects = %+v err=%v", loaded, err)
	}
	if loaded[0].CoverImagePayload != nil || !loaded[0].CoverImageExternal {
		t.Fatalf("loaded project cover state = %+v", loaded[0])
	}
	if got, err := st.LoadProjectCover(project.ID); err != nil || got != cover {
		t.Fatalf("loaded cover = %q err=%v", got, err)
	}
	// A metadata-only save keeps the external file.
	if err := st.SaveProject(loaded[0]); err != nil {
		t.Fatal(err)
	}
	if got, err := st.LoadProjectCover(project.ID); err != nil || got != cover {
		t.Fatalf("cover lost after metadata save: %q err=%v", got, err)
	}
	if err := st.DeleteProjectCover(project.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := st.LoadProjectCover(project.ID); err != nil || got != "" {
		t.Fatalf("cover after delete = %q err=%v", got, err)
	}

	// Simulate an old project.json with the cover inline; loading migrates it.
	legacy := models.NewProject("旧封面")
	legacyCover := "data:image/png;base64,BBBB"
	legacy.CoverImagePayload = &legacyCover
	legacyDir := filepath.Join(root, "projects", legacy.ID)
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	legacyData, err := json.MarshalIndent(legacy, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "project.json"), legacyData, 0o600); err != nil {
		t.Fatal(err)
	}
	projects, err := st.LoadProjects()
	if err != nil {
		t.Fatal(err)
	}
	var migrated models.Project
	for _, item := range projects {
		if item.ID == legacy.ID {
			migrated = item
		}
	}
	if !migrated.CoverImageExternal || migrated.CoverImagePayload != nil {
		t.Fatalf("legacy cover not migrated in memory: %+v", migrated)
	}
	if got, err := st.LoadProjectCover(legacy.ID); err != nil || got != legacyCover {
		t.Fatalf("migrated cover = %q err=%v", got, err)
	}
	rewritten, err := os.ReadFile(filepath.Join(legacyDir, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(rewritten, []byte("BBBB")) {
		t.Fatalf("migrated project.json still carries inline cover: %s", rewritten)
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

func TestDeleteProjectClearsDraftClearedClock(t *testing.T) {
	st, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("清理时钟")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.ClearDraftJournal(project.ID); err != nil {
		t.Fatal(err)
	}
	st.draftMu.Lock()
	_, recorded := st.draftClearedAt[project.ID]
	st.draftMu.Unlock()
	if !recorded {
		t.Fatal("ClearDraftJournal did not record its timestamp")
	}
	if err := st.DeleteProject(project.ID); err != nil {
		t.Fatal(err)
	}
	st.draftMu.Lock()
	_, leaked := st.draftClearedAt[project.ID]
	st.draftMu.Unlock()
	if leaked {
		t.Fatal("DeleteProject left a draftClearedAt entry behind")
	}
}

func TestClearDraftJournalUsesStoreClock(t *testing.T) {
	original := Now
	fixed := time.UnixMilli(1_700_000_123_456)
	Now = func() time.Time { return fixed }
	t.Cleanup(func() { Now = original })

	st, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateProject("时钟")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.ClearDraftJournal(project.ID); err != nil {
		t.Fatal(err)
	}
	st.draftMu.Lock()
	got := st.draftClearedAt[project.ID]
	st.draftMu.Unlock()
	if got != fixed.UnixMilli() {
		t.Fatalf("draft cleared timestamp = %d, want %d", got, fixed.UnixMilli())
	}
}
