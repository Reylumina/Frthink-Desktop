package archive

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestMergeBackupCorpusRootAndOrigins(t *testing.T) {
	dst := models.NewSettings()
	dst.CorpusEnabled = false
	dst.CorpusLibraries = nil
	raw := mustMergeJSON(t, map[string]any{
		"id":              "root-lib",
		"name":            "根语料",
		"enabled":         true,
		"rules":           "规则一",
		"processedKeys":   []any{"p1"},
		"deletedTextKeys": []any{"d1"},
		"classifiedKeys":  []any{"k1"},
		"entries": []any{
			map[string]any{
				"id": "e1", "title": "雨夜", "text": "雨线把路灯拉成细碎的针。", "category": "描写",
				"tags":    []any{"雨", "夜"},
				"origins": []any{map[string]any{"projectId": "book-1", "messageId": "m-1", "versionId": "v-1"}},
			},
			map[string]any{
				"id": "e2", "source": "已有来源", "title": "风", "text": "风从门缝钻进来。",
				"origins": []any{map[string]any{"projectId": "book-2"}},
			},
		},
		"collections": []any{},
	})

	changed, err := MergeBackupCorpus(&dst, raw)
	if err != nil {
		t.Fatalf("MergeBackupCorpus: %v", err)
	}
	if !changed {
		t.Fatal("MergeBackupCorpus reported no change")
	}
	if !dst.CorpusEnabled || len(dst.CorpusLibraries) != 1 {
		t.Fatalf("corpus enabled=%v libraries=%+v", dst.CorpusEnabled, dst.CorpusLibraries)
	}
	library := dst.CorpusLibraries[0]
	if library.ID != "root-lib" || library.Name != "根语料" || !library.Enabled || library.Rules != "规则一" {
		t.Fatalf("library = %+v", library)
	}
	if !reflect.DeepEqual(library.ProcessedKeys, []string{"p1"}) ||
		!reflect.DeepEqual(library.DeletedTextKeys, []string{"d1"}) ||
		!reflect.DeepEqual(library.ClassifiedKeys, []string{"k1"}) {
		t.Fatalf("library keys = processed:%v deleted:%v classified:%v",
			library.ProcessedKeys, library.DeletedTextKeys, library.ClassifiedKeys)
	}
	if len(library.Entries) != 2 {
		t.Fatalf("entries = %+v, want 2", library.Entries)
	}
	first := library.Entries[0]
	if first.ID != "e1" || first.Source != "book-1" || first.Title != "雨夜" || first.Text == "" ||
		first.Category != "描写" || !reflect.DeepEqual(first.Tags, []string{"雨", "夜"}) {
		t.Fatalf("first entry = %+v, want origin projectId as source", first)
	}
	second := library.Entries[1]
	if second.ID != "e2" || second.Source != "已有来源" || second.Tags == nil || len(second.Tags) != 0 {
		t.Fatalf("second entry = %+v, want explicit source kept and empty tags normalized", second)
	}

	changed, err = MergeBackupCorpus(&dst, raw)
	if err != nil {
		t.Fatalf("second MergeBackupCorpus: %v", err)
	}
	if changed {
		t.Fatal("re-importing the same corpus reported a change")
	}
	if len(dst.CorpusLibraries) != 1 || len(dst.CorpusLibraries[0].Entries) != 2 {
		t.Fatalf("re-import duplicated corpus: %+v", dst.CorpusLibraries)
	}
}

func TestMergeBackupCorpusCollectionsAndDefaults(t *testing.T) {
	t.Run("flattens nested collections and applies default id and name", func(t *testing.T) {
		dst := models.NewSettings()
		dst.CorpusEnabled = false
		dst.CorpusLibraries = nil
		raw := mustMergeJSON(t, map[string]any{
			"id":      "wrapper",
			"name":    "包装节点",
			"enabled": false,
			"collections": []any{
				map[string]any{
					"id": "c1", "name": "对白", "enabled": true,
					"entries": []any{
						map[string]any{"id": "e1", "title": "短句", "text": "原句"},
					},
				},
				map[string]any{
					"id": "c2", "name": "场景",
					"collections": []any{
						map[string]any{
							"id":      "c3",
							"entries": []any{map[string]any{"id": "e3", "title": "场景", "text": "场景文本"}},
						},
						map[string]any{"name": "空集合"},
					},
				},
			},
		})

		changed, err := MergeBackupCorpus(&dst, raw)
		if err != nil {
			t.Fatalf("MergeBackupCorpus: %v", err)
		}
		if !changed {
			t.Fatal("nested collections reported no change")
		}
		if !dst.CorpusEnabled {
			t.Fatal("enabled child library did not enable the corpus")
		}
		if len(dst.CorpusLibraries) != 2 {
			t.Fatalf("libraries = %+v, want c1 and c3", dst.CorpusLibraries)
		}
		if dst.CorpusLibraries[0].ID != "c1" || dst.CorpusLibraries[0].Name != "对白" ||
			len(dst.CorpusLibraries[0].Entries) != 1 || dst.CorpusLibraries[0].Entries[0].ID != "e1" {
			t.Fatalf("c1 = %+v", dst.CorpusLibraries[0])
		}
		c3 := dst.CorpusLibraries[1]
		if c3.ID != "c3" || c3.Name != "导入语料库" || len(c3.Entries) != 1 {
			t.Fatalf("c3 = %+v, want default name 导入语料库", c3)
		}
		if c3.Entries[0].ID != "e3" || c3.Entries[0].Tags == nil {
			t.Fatalf("c3 entry = %+v, want normalized tags", c3.Entries[0])
		}
	})

	t.Run("root entry without id or name gets defaults", func(t *testing.T) {
		dst := models.NewSettings()
		dst.CorpusEnabled = false
		dst.CorpusLibraries = nil
		raw := mustMergeJSON(t, map[string]any{
			"enabled": true,
			"entries": []any{map[string]any{"id": "e1", "title": "短句", "text": "原句"}},
		})
		changed, err := MergeBackupCorpus(&dst, raw)
		if err != nil {
			t.Fatalf("MergeBackupCorpus: %v", err)
		}
		if !changed || len(dst.CorpusLibraries) != 1 {
			t.Fatalf("changed=%v libraries=%+v", changed, dst.CorpusLibraries)
		}
		library := dst.CorpusLibraries[0]
		if library.ID != "imported-corpus" || library.Name != "导入语料库" {
			t.Fatalf("defaults = id:%q name:%q", library.ID, library.Name)
		}
	})

	t.Run("root with only enabled and no identity is ignored", func(t *testing.T) {
		dst := models.NewSettings()
		dst.CorpusEnabled = false
		dst.CorpusLibraries = nil
		changed, err := MergeBackupCorpus(&dst, json.RawMessage(`{"enabled":true}`))
		if err != nil {
			t.Fatalf("MergeBackupCorpus: %v", err)
		}
		if changed || dst.CorpusEnabled || len(dst.CorpusLibraries) != 0 {
			t.Fatalf("empty root changed corpus: changed=%v enabled=%v libs=%+v",
				changed, dst.CorpusEnabled, dst.CorpusLibraries)
		}
	})

	t.Run("root with identity and enabled but no entries only enables corpus", func(t *testing.T) {
		dst := models.NewSettings()
		dst.CorpusEnabled = false
		dst.CorpusLibraries = nil
		changed, err := MergeBackupCorpus(&dst, json.RawMessage(`{"id":"only","name":"仅启用","enabled":true}`))
		if err != nil {
			t.Fatalf("MergeBackupCorpus: %v", err)
		}
		if !changed || !dst.CorpusEnabled || len(dst.CorpusLibraries) != 0 {
			t.Fatalf("changed=%v enabled=%v libs=%+v", changed, dst.CorpusEnabled, dst.CorpusLibraries)
		}
	})
}

func TestMergeBackupCorpusMergesIntoExistingLibrary(t *testing.T) {
	dst := models.NewSettings()
	dst.CorpusEnabled = false
	dst.CorpusLibraries = []models.CorpusLibrary{{
		ID: "c1", Name: "本地", Enabled: false, Rules: "本地规则",
		Entries: []models.CorpusEntry{{ID: "e0", Title: "旧条目", Text: "旧正文"}},
	}}
	raw := mustMergeJSON(t, map[string]any{
		"id":      "root",
		"enabled": false,
		"collections": []any{
			map[string]any{
				"id": "c1", "name": "归档名称", "enabled": false, "rules": "归档规则",
				"entries": []any{
					map[string]any{"id": "e0", "title": "重复", "text": "重复正文"},
					map[string]any{"id": "e1", "title": "新增条目", "text": "新增正文"},
					map[string]any{"id": "", "title": "无编号", "text": "忽略"},
				},
			},
			map[string]any{
				"id": "c2", "name": "新库", "enabled": false,
				"entries": []any{map[string]any{"id": "e2", "title": "新库条目", "text": "正文"}},
			},
		},
	})

	changed, err := MergeBackupCorpus(&dst, raw)
	if err != nil {
		t.Fatalf("MergeBackupCorpus: %v", err)
	}
	if !changed {
		t.Fatal("MergeBackupCorpus reported no change")
	}
	if dst.CorpusEnabled {
		t.Fatal("disabled archive enabled the corpus")
	}
	if len(dst.CorpusLibraries) != 2 {
		t.Fatalf("libraries = %+v, want c1 and c2", dst.CorpusLibraries)
	}
	c1 := dst.CorpusLibraries[0]
	if c1.Name != "本地" || c1.Rules != "本地规则" {
		t.Fatalf("existing library metadata replaced: %+v", c1)
	}
	if len(c1.Entries) != 2 || c1.Entries[0].Title != "旧条目" || c1.Entries[1].ID != "e1" {
		t.Fatalf("merged entries = %+v, want e0 kept then e1 added", c1.Entries)
	}
	if dst.CorpusLibraries[1].ID != "c2" || len(dst.CorpusLibraries[1].Entries) != 1 {
		t.Fatalf("new library = %+v", dst.CorpusLibraries[1])
	}

	changed, err = MergeBackupCorpus(&dst, raw)
	if err != nil {
		t.Fatalf("second MergeBackupCorpus: %v", err)
	}
	if changed {
		t.Fatal("second import of same library reported a change")
	}
}

func TestMergeBackupCorpusDeduplicatesArchiveEntryIDs(t *testing.T) {
	dst := models.NewSettings()
	dst.CorpusLibraries = []models.CorpusLibrary{{
		ID: "c1", Name: "本地", Enabled: true,
		Entries: []models.CorpusEntry{{ID: "e0", Title: "旧条目", Text: "旧正文"}},
	}}
	raw := mustMergeJSON(t, map[string]any{
		"id": "root", "name": "归档", "enabled": true,
		"collections": []any{
			map[string]any{
				"id": "c1", "name": "归档库", "enabled": true,
				"entries": []any{
					map[string]any{"id": "e0", "title": "重复旧条目", "text": "跳过"},
					map[string]any{"id": "e1", "title": "新条目一", "text": "正文一"},
					map[string]any{"id": "e1", "title": "重复新条目一", "text": "正文一"},
					map[string]any{"id": "e2", "title": "新条目二", "text": "正文二"},
					map[string]any{"id": "e2", "title": "重复新条目二", "text": "正文二"},
				},
			},
		},
	})

	changed, err := MergeBackupCorpus(&dst, raw)
	if err != nil {
		t.Fatalf("MergeBackupCorpus: %v", err)
	}
	if !changed {
		t.Fatal("MergeBackupCorpus reported no change")
	}
	entries := dst.CorpusLibraries[0].Entries
	if len(entries) != 3 {
		t.Fatalf("merged entries = %+v, want e0, e1, e2 without duplicate archive ids", entries)
	}
	if entries[0].ID != "e0" || entries[1].ID != "e1" || entries[2].ID != "e2" {
		t.Fatalf("merged entry ids = %q, %q, %q; want e0, e1, e2", entries[0].ID, entries[1].ID, entries[2].ID)
	}
	if entries[1].Title != "新条目一" || entries[2].Title != "新条目二" {
		t.Fatalf("merged entry titles = %q, %q; want first archived occurrence kept", entries[1].Title, entries[2].Title)
	}
}

func TestMergeBackupCorpusNoopsAndErrors(t *testing.T) {
	dst := models.NewSettings()
	dst.CorpusLibraries = nil
	before := dst

	for _, raw := range []json.RawMessage{nil, json.RawMessage("null")} {
		changed, err := MergeBackupCorpus(&dst, raw)
		if err != nil || changed {
			t.Fatalf("MergeBackupCorpus(%q) = %v, %v; want false, nil", raw, changed, err)
		}
	}
	if !reflect.DeepEqual(dst, before) {
		t.Fatalf("noop corpus merge changed dst: %+v", dst)
	}

	if _, err := MergeBackupCorpus(&dst, json.RawMessage(`{"entries":`)); err == nil || !strings.Contains(err.Error(), "corpus:") {
		t.Fatalf("malformed JSON error = %v, want corpus: prefix", err)
	}
	if _, err := MergeBackupCorpus(&dst, json.RawMessage(`{"enabled":"yes"}`)); err == nil || !strings.Contains(err.Error(), "corpus:") {
		t.Fatalf("wrong field type error = %v, want corpus: prefix", err)
	}
	changed, err := MergeBackupCorpus(&dst, json.RawMessage(`{"entries":[]}`))
	if err != nil || changed {
		t.Fatalf("entry-less root = %v, %v; want false, nil", changed, err)
	}
	if !reflect.DeepEqual(dst, before) {
		t.Fatalf("failed corpus merge changed dst: %+v", dst)
	}
}

func TestCorpusHasEntries(t *testing.T) {
	if corpusHasEntries(nil) {
		t.Fatal("nil corpus list reported entries")
	}
	if corpusHasEntries([]any{
		"bad",
		map[string]any{"id": "empty"},
		map[string]any{"id": "wrong", "entries": "not-a-list"},
		map[string]any{"id": "none", "entries": []any{}},
	}) {
		t.Fatal("corpus without entries reported entries")
	}
	if !corpusHasEntries([]any{map[string]any{"id": "lib", "entries": []any{map[string]any{"id": "e1"}}}}) {
		t.Fatal("corpus with entries was not detected")
	}
}

func TestBackupCorpusNode(t *testing.T) {
	if node := BackupCorpusNode(models.NewSettings()); node != nil {
		t.Fatalf("empty corpus node = %+v, want nil", node)
	}

	settings := models.NewSettings()
	settings.CorpusEnabled = true
	settings.CorpusLibraries = []models.CorpusLibrary{{
		ID: "lib-1", Name: "描写", Enabled: true, Rules: "规则",
		ProcessedKeys: []string{"p1"}, DeletedTextKeys: nil, ClassifiedKeys: []string{"k1"},
		Entries: []models.CorpusEntry{
			{ID: "e1", Source: "书A", Title: "风", Text: "风从门缝钻进来。", Category: "描写", Tags: []string{"天气"}},
			{ID: "e2", Title: "雨", Text: "雨声。", Tags: nil},
		},
	}}

	node := BackupCorpusNode(settings)
	root, ok := node.(map[string]any)
	if !ok {
		t.Fatalf("node = %T, want map[string]any", node)
	}
	if root["id"] != "desktop-corpus" || root["name"] != "本机语料库" || root["enabled"] != true {
		t.Fatalf("root node = %+v", root)
	}
	collections, ok := root["collections"].([]map[string]any)
	if !ok || len(collections) != 1 {
		t.Fatalf("collections = %#v, want 1 library", root["collections"])
	}
	library := collections[0]
	if library["id"] != "lib-1" || library["name"] != "描写" || library["enabled"] != true || library["rules"] != "规则" {
		t.Fatalf("library node = %+v", library)
	}
	if !reflect.DeepEqual(library["processedKeys"], []string{"p1"}) ||
		!reflect.DeepEqual(library["classifiedKeys"], []string{"k1"}) {
		t.Fatalf("library keys = processed:%v classified:%v", library["processedKeys"], library["classifiedKeys"])
	}
	if deleted, ok := library["deletedTextKeys"].([]string); !ok || deleted == nil || len(deleted) != 0 {
		t.Fatalf("deletedTextKeys = %#v, want non-nil empty []string", library["deletedTextKeys"])
	}
	entries, ok := library["entries"].([]map[string]any)
	if !ok || len(entries) != 2 {
		t.Fatalf("entries = %#v, want 2", library["entries"])
	}
	first := entries[0]
	if first["id"] != "e1" || first["source"] != "书A" || first["title"] != "风" ||
		first["text"] != "风从门缝钻进来。" || first["category"] != "描写" ||
		first["createdAt"] != 0 || first["updatedAt"] != 0 {
		t.Fatalf("first entry = %+v", first)
	}
	if origins, ok := first["origins"].([]any); !ok || origins == nil || len(origins) != 0 {
		t.Fatalf("origins = %#v, want non-nil empty []any", first["origins"])
	}
	if tags, ok := first["tags"].([]string); !ok || !reflect.DeepEqual(tags, []string{"天气"}) {
		t.Fatalf("first tags = %#v", first["tags"])
	}
	if tags, ok := entries[1]["tags"].([]string); !ok || tags == nil || len(tags) != 0 {
		t.Fatalf("second tags = %#v, want non-nil empty []string", entries[1]["tags"])
	}

	// A node written by BackupCorpusNode must merge back into another settings.
	raw, err := json.Marshal(node)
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
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("exported corpus JSON invalid: %v", err)
	}
	if len(decoded.Collections) != 1 || len(decoded.Collections[0].Entries) != 2 ||
		decoded.Collections[0].Entries[0].Origins == nil {
		t.Fatalf("exported origins did not decode as object arrays: %s", raw)
	}

	dst := models.NewSettings()
	dst.CorpusEnabled = false
	dst.CorpusLibraries = nil
	changed, err := MergeBackupCorpus(&dst, raw)
	if err != nil {
		t.Fatalf("round-trip MergeBackupCorpus: %v", err)
	}
	if !changed || !dst.CorpusEnabled || len(dst.CorpusLibraries) != 1 {
		t.Fatalf("round-trip changed=%v enabled=%v libraries=%+v", changed, dst.CorpusEnabled, dst.CorpusLibraries)
	}
	roundTrip := dst.CorpusLibraries[0]
	if roundTrip.ID != "lib-1" || roundTrip.Name != "描写" || !roundTrip.Enabled ||
		roundTrip.Rules != "规则" || len(roundTrip.Entries) != 2 {
		t.Fatalf("round-trip library = %+v", roundTrip)
	}
	if !reflect.DeepEqual(roundTrip.ProcessedKeys, []string{"p1"}) ||
		!reflect.DeepEqual(roundTrip.ClassifiedKeys, []string{"k1"}) ||
		roundTrip.DeletedTextKeys == nil || len(roundTrip.DeletedTextKeys) != 0 {
		t.Fatalf("round-trip keys = processed:%v deleted:%v classified:%v",
			roundTrip.ProcessedKeys, roundTrip.DeletedTextKeys, roundTrip.ClassifiedKeys)
	}
	if roundTrip.Entries[0].Source != "书A" || roundTrip.Entries[0].Title != "风" ||
		!reflect.DeepEqual(roundTrip.Entries[0].Tags, []string{"天气"}) {
		t.Fatalf("round-trip first entry = %+v", roundTrip.Entries[0])
	}

	// The node must clone slices so an export cannot alias live settings.
	firstTags := first["tags"].([]string)
	firstTags[0] = "已修改"
	if settings.CorpusLibraries[0].Entries[0].Tags[0] != "天气" {
		t.Fatalf("BackupCorpusNode aliased live tags: %+v", settings.CorpusLibraries[0].Entries[0].Tags)
	}
}
