package app

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/models"
)

// An archive written by the Android client names several fields differently: a skill
// body is prompt, a universe body is content, a translation ordinal is index with the
// text in text, and the provider block is flat. This test packs such an archive the way
// that client does, reads it back through the real reader and checks that the book, its
// translation and the migrated settings all arrive.
func TestAndroidFullBackupImportsEndToEnd(t *testing.T) {
	inner := map[string]any{
		"formatVersion": 1,
		"createdAt":     1764374400000,
		"settings": map[string]any{
			"globalPreset":       "安卓越野",
			"outputBudgetTokens": 2222,
			"activeProviderID":   "p1",
			"providers":          []any{map[string]any{"id": "p1", "displayName": "安卓服务商", "kind": "OPENAI_COMPATIBLE"}},
			"baseUrl":            "https://api.example.com",
			"primaryModel":       "android-model",
			"temperature":        0.4,
			"maxTokens":          4096,
			"useStream":          true,
			"skills":             []any{map[string]any{"id": "s1", "name": "语气", "prompt": "保持冷静", "enabled": true}},
			"worldbooks":         []any{map[string]any{"id": "w1", "title": "港城", "content": "海雾常年不散", "enabled": true}},
		},
		"projects": []any{map[string]any{
			"formatVersion": 1,
			"createdAt":     1764374400000,
			"projectId":     "android-book",
			"title":         "安卓旧稿",
			"snapshot": map[string]any{
				"schemaVersion":        1,
				"manuscript":           "雨落在铁皮屋顶上。",
				"authoritativeBody":    "雨落在铁皮屋顶上。",
				"messages":             []any{},
				"characterCards":       []any{},
				"worldbooks":           []any{},
				"localSourceDocuments": []any{},
			},
			"translations": []any{
				map[string]any{"id": "t1", "project": "android-book", "index": 2, "text": "雨停在铁皮屋顶上。", "sourceHash": "hash-1"},
			},
			"universeEntries": []any{
				map[string]any{"id": "u1", "title": "北境", "content": "常年落雪", "kind": "preset", "enabled": true},
			},
		}},
		"corpusLibrary": map[string]any{
			"enabled":     true,
			"collections": []any{map[string]any{"id": "c1", "name": "对白", "entries": []any{map[string]any{"id": "e1", "title": "短句", "text": "雾散之后只剩一道白。"}}}},
		},
	}
	raw, err := json.Marshal(inner)
	if err != nil {
		t.Fatal(err)
	}
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	envelope, err := json.Marshal(map[string]any{
		"format":      frarchive.FullFormat,
		"version":     1,
		"compression": "gzip+base64",
		"createdAt":   1764374400000,
		"payload":     base64.StdEncoding.EncodeToString(compressed.Bytes()),
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "android.frthink")
	if err := os.WriteFile(path, envelope, 0o600); err != nil {
		t.Fatal(err)
	}

	full, err := frarchive.ReadFull(path)
	if err != nil {
		t.Fatalf("the Android archive was rejected: %v", err)
	}
	if len(full.Projects) != 1 || full.Projects[0].Project.Title != "安卓旧稿" {
		t.Fatalf("projects = %+v", full.Projects)
	}
	if got := full.Projects[0].Payload.Manuscript; got != "雨落在铁皮屋顶上。" {
		t.Fatalf("manuscript = %q", got)
	}
	if len(full.Projects[0].Translations) != 1 {
		t.Fatalf("translations = %+v", full.Projects[0].Translations)
	}
	if got := full.Projects[0].Translations[0]; got.Segment != 2 || got.Payload != "雨停在铁皮屋顶上。" {
		t.Fatalf("the index/text row decoded as %+v", got)
	}

	a := newTestApp(t)
	imported, err := a.applyArchive(full.Projects)
	if err != nil {
		t.Fatal(err)
	}
	if imported != 1 {
		t.Fatalf("imported %d books", imported)
	}
	if err := a.mergeBackupSettings(full.Settings); err != nil {
		t.Fatal(err)
	}
	if err := a.mergeBackupCorpus(full.CorpusLibrary); err != nil {
		t.Fatal(err)
	}
	if a.settings.GlobalPreset != "安卓越野" || a.settings.ReservedOutputTokens != 2222 {
		t.Fatalf("settings = %+v", a.settings)
	}
	if len(a.settings.Skills) != 1 || a.settings.Skills[0].Content != "保持冷静" {
		t.Fatalf("skills = %+v", a.settings)
	}
	found := false
	for _, entry := range a.settings.UniverseEntries {
		if entry.ID == "w1" && entry.Body == "海雾常年不散" {
			found = true
		}
	}
	if !found {
		t.Fatalf("worldbook not merged: %+v", a.settings.UniverseEntries)
	}
	provider := a.settings.ActiveProvider()
	if provider == nil || provider.Model != "android-model" || provider.BaseURL != "https://api.example.com" {
		t.Fatalf("provider = %+v", provider)
	}
	if !a.settings.CorpusEnabled || len(a.settings.CorpusLibraries) != 1 {
		t.Fatalf("corpus = %+v", a.settings.CorpusLibraries)
	}

	// The imported book is readable from the store, which is what the shelf opens. The
	// body may be paged out of payload.json, so it is read the way the app reads it.
	// The import gives the book a new id, so it is looked up the way the shelf finds it.
	projects := a.visibleProjects(false)
	if len(projects) != 1 || projects[0].Title != "安卓旧稿" {
		t.Fatalf("projects = %+v", projects)
	}
	stored, err := a.store.LoadPayload(projects[0].ID)
	if err != nil {
		t.Fatalf("the imported book has no payload: %v", err)
	}
	if stored.Manuscript != "雨落在铁皮屋顶上。" {
		t.Fatalf("stored manuscript = %q", stored.Manuscript)
	}
}

func TestAndroidRootCorpusAndFlatProviderImport(t *testing.T) {
	a := newTestApp(t)
	a.settings.Providers = nil
	a.settings.ActiveProviderID = ""

	rawSettings, err := json.Marshal(map[string]any{
		"baseUrl":      "https://android.example.com/v1",
		"primaryModel": "deepseek-chat",
		"temperature":  0.6,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.mergeBackupSettings(rawSettings); err != nil {
		t.Fatal(err)
	}
	provider := a.settings.ActiveProvider()
	if provider == nil || provider.BaseURL != "https://android.example.com/v1" || provider.Model != "deepseek-chat" {
		t.Fatalf("flat provider was not created: %+v", provider)
	}

	rawCorpus, err := json.Marshal(map[string]any{
		"id":      "root-lib",
		"name":    "默认语料",
		"enabled": true,
		"entries": []any{
			map[string]any{
				"id":       "ce-1",
				"title":    "雨夜",
				"text":     "雨线把路灯拉成细碎的针。",
				"category": "描写",
				"origins":  []any{map[string]any{"projectId": "book-1", "messageId": "m-1", "versionId": "v-1"}},
			},
		},
		"collections": []any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.mergeBackupCorpus(rawCorpus); err != nil {
		t.Fatal(err)
	}
	if !a.settings.CorpusEnabled || len(a.settings.CorpusLibraries) != 1 {
		t.Fatalf("root corpus not imported: enabled=%v libs=%+v", a.settings.CorpusEnabled, a.settings.CorpusLibraries)
	}
	if got := a.settings.CorpusLibraries[0].Entries[0]; got.Source != "book-1" || got.Text != "雨线把路灯拉成细碎的针。" {
		t.Fatalf("entry = %+v", got)
	}
}

func TestBackupExportMatchesAndroidRequiredFields(t *testing.T) {
	a := newTestApp(t)
	a.settings.CorpusEnabled = true
	a.settings.CorpusLibraries = []models.CorpusLibrary{{
		ID:      "lib-1",
		Name:    "描写",
		Enabled: true,
		Entries: []models.CorpusEntry{{ID: "e-1", Title: "风", Text: "风从门缝钻进来。", Source: "书A"}},
	}}

	settingsObj := a.backupSettingsObject()
	required := []string{
		"requireApproval", "baseUrl", "primaryModel", "writingModel", "supportModel",
		"availableModels", "modelCapabilities", "composerDraft", "apiConfigured",
		"promptTokens", "completionTokens", "credentials", "activeCredentialId",
		"agents", "skills", "worldbooks", "globalPreset", "aiFlavorRules",
		"aiFlavorRulesDraft", "promptBlocks", "motionFrameRate", "inputBudgetTokens",
		"autoConversationSummary", "conversationSummaryThresholdPercent",
	}
	for _, key := range required {
		if _, ok := settingsObj[key]; !ok {
			t.Fatalf("missing Android required StoredSettings key %q", key)
		}
	}

	corpusData, err := json.Marshal(a.backupCorpusNode())
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Collections []struct {
			Entries []struct {
				Origins []map[string]any `json:"origins"`
			} `json:"entries"`
		} `json:"collections"`
	}
	if err := json.Unmarshal(corpusData, &decoded); err != nil {
		t.Fatalf("corpus origins must be object array, not strings: %v", err)
	}
	if len(decoded.Collections) != 1 || len(decoded.Collections[0].Entries) != 1 {
		t.Fatalf("decoded = %+v", decoded)
	}
}
