package archive

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func mustMergeJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestApplyBackupSettingsNormalizesLegacyAliases(t *testing.T) {
	dst := models.NewSettings()
	dst.OwnerID = "local-owner"
	dst.Theme = models.ThemeDark
	dst.BodyFontSize = 17
	dst.CoreServerEnabled = true
	dst.CoreServerPort = 9099
	dst.CoreBindMode = "lan"
	dst.CoreDeviceToken = "local-token"
	dst.GlobalPreset = "本地预设"
	dst.ReservedOutputTokens = 1234
	dst.RequireAgentApproval = false
	dst.GlobalPromptCacheHitTokens = 10
	dst.GlobalPromptCacheMissTokens = 20
	dst.GlobalCacheMetricsRequests = 3
	dst.Skills = []models.Skill{{ID: "local-skill", Name: "本地", Content: "本地内容"}}
	dst.UniverseEntries = []models.UniverseEntry{{
		ID: "local-u", Title: "本地世界", Body: "本地设定", Kind: models.UniversePreset, Enabled: true,
	}}
	dst.Credentials = []models.APICredentialProfile{{ID: "local-cred", Name: "本地密钥", ProviderID: "local-provider"}}
	dst.Providers = []models.ProviderSetting{{
		ID: "local-provider", Kind: models.ProviderOpenAICompatible,
		BaseURL: "https://local.example/v1", Model: "local-model",
		Temperature: 0.2, MaxTokens: 32768, Stream: true, Enabled: true,
	}}
	dst.ActiveProviderID = "local-provider"

	raw := mustMergeJSON(t, map[string]any{
		"globalPreset":       "存档预设",
		"outputBudgetTokens": 2222,
		"skills": []any{
			map[string]any{"id": "s1", "name": "语气", "prompt": "保持冷静", "enabled": true},
		},
		"requireApproval":       true,
		"promptCacheHitTokens":  111,
		"promptCacheMissTokens": 222,
		"cacheMetricsRequests":  5,
		"credentials":           []any{map[string]any{"id": "remote-cred", "name": "远程密钥"}},
		"credentialSecrets":     map[string]any{"remote-cred": "secret"},
		"activeCredentialId":    "remote-cred",
		"activeCredentialID":    "remote-cred",
		"ownerID":               "remote-owner",
		"theme":                 "light",
		"bodyFontSize":          12,
		"readingFontSize":       19,
		"coreDeviceToken":       "remote-token",
		"coreServerEnabled":     false,
		"coreServerPort":        7000,
		"coreBindMode":          "loopback",
		"activeProjectId":       "remote-project",
	})

	if err := ApplyBackupSettings(&dst, raw); err != nil {
		t.Fatalf("ApplyBackupSettings: %v", err)
	}

	if dst.GlobalPreset != "存档预设" {
		t.Fatalf("GlobalPreset = %q, want 存档预设", dst.GlobalPreset)
	}
	if dst.ReservedOutputTokens != 2222 {
		t.Fatalf("ReservedOutputTokens = %d, want 2222 (from outputBudgetTokens)", dst.ReservedOutputTokens)
	}
	if len(dst.Skills) != 1 || dst.Skills[0].Content != "保持冷静" {
		t.Fatalf("Skills = %+v, want prompt mirrored into content", dst.Skills)
	}
	if !dst.RequireAgentApproval {
		t.Fatalf("RequireAgentApproval = false, want true from requireApproval alias")
	}
	if dst.GlobalPromptCacheHitTokens != 111 || dst.GlobalPromptCacheMissTokens != 222 || dst.GlobalCacheMetricsRequests != 5 {
		t.Fatalf("cache metrics = hit:%d miss:%d requests:%d, want legacy aliases migrated",
			dst.GlobalPromptCacheHitTokens, dst.GlobalPromptCacheMissTokens, dst.GlobalCacheMetricsRequests)
	}
	if len(dst.Credentials) != 1 || dst.Credentials[0].ID != "local-cred" {
		t.Fatalf("Credentials = %+v, want local credentials preserved", dst.Credentials)
	}
	if dst.OwnerID != "local-owner" || dst.Theme != models.ThemeDark || dst.BodyFontSize != 17 {
		t.Fatalf("machine appearance overwritten: owner=%q theme=%q bodyFontSize=%v",
			dst.OwnerID, dst.Theme, dst.BodyFontSize)
	}
	if !dst.CoreServerEnabled || dst.CoreServerPort != 9099 || dst.CoreBindMode != "lan" || dst.CoreDeviceToken != "local-token" {
		t.Fatalf("local PC Core settings overwritten: enabled=%v port=%d bind=%q token=%q",
			dst.CoreServerEnabled, dst.CoreServerPort, dst.CoreBindMode, dst.CoreDeviceToken)
	}
	if dst.ActiveProviderID != "local-provider" || len(dst.Providers) != 1 || dst.Providers[0].BaseURL != "https://local.example/v1" {
		t.Fatalf("local provider overwritten: active=%q providers=%+v", dst.ActiveProviderID, dst.Providers)
	}
}

func TestApplyBackupSettingsEmptyAndInvalidRaw(t *testing.T) {
	dst := models.NewSettings()
	dst.GlobalPreset = "保持"
	before := dst

	for _, raw := range []json.RawMessage{nil, json.RawMessage("null")} {
		if err := ApplyBackupSettings(&dst, raw); err != nil {
			t.Fatalf("ApplyBackupSettings(%q): %v", raw, err)
		}
		if !reflect.DeepEqual(dst, before) {
			t.Fatalf("empty settings changed dst: %+v", dst)
		}
	}

	if err := ApplyBackupSettings(&dst, json.RawMessage("{")); err == nil || !strings.Contains(err.Error(), "settings:") {
		t.Fatalf("malformed JSON error = %v, want settings: prefix", err)
	}
	if err := ApplyBackupSettings(&dst, json.RawMessage("[]")); err == nil || !strings.Contains(err.Error(), "settings:") {
		t.Fatalf("non-object JSON error = %v, want settings: prefix", err)
	}
	if dst.GlobalPreset != "保持" {
		t.Fatalf("failed apply mutated dst: %q", dst.GlobalPreset)
	}
}

func TestMergeArchivedKeysSkipsMachineKeysAndEmptyLists(t *testing.T) {
	local := map[string]any{
		"coreDeviceToken":             "local-token",
		"coreServerEnabled":           true,
		"coreServerPort":              9099,
		"coreBindMode":                "lan",
		"ownerID":                     "local-owner",
		"owner":                       "local-name",
		"theme":                       "dark",
		"bodyFontSize":                17,
		"readingFontSize":             18,
		"limitAnimationFrameRate":     false,
		"hapticsEnabled":              true,
		"reservedOutputTokens":        1234,
		"requireAgentApproval":        false,
		"globalPromptCacheHitTokens":  1,
		"globalPromptCacheMissTokens": 2,
		"globalCacheMetricsRequests":  3,
		"activeProviderID":            "local-p",
		"providers":                   []any{map[string]any{"id": "local-p"}},
		"skills":                      []any{map[string]any{"id": "local-skill"}},
		"corpusLibraries":             []any{map[string]any{"id": "local-corpus"}},
		"universeEntries":             []any{map[string]any{"id": "u-local"}},
	}
	archived := map[string]any{
		"coreDeviceToken":         "remote-token",
		"coreServerEnabled":       false,
		"coreServerPort":          7000,
		"coreBindMode":            "loopback",
		"ownerID":                 "remote-owner",
		"owner":                   "remote-name",
		"theme":                   "light",
		"bodyFontSize":            12,
		"readingFontSize":         19,
		"limitAnimationFrameRate": true,
		"hapticsEnabled":          false,
		"outputBudgetTokens":      2222,
		"worldbooks":              []any{map[string]any{"id": "w1", "title": "港城", "content": "海雾"}},
		"corpusLibrary":           map[string]any{"id": "root", "entries": []any{map[string]any{"id": "e1"}}},
		"activeProjectId":         "remote-project",
		"requireApproval":         true,
		"promptCacheHitTokens":    111,
		"promptCacheMissTokens":   222,
		"cacheMetricsRequests":    5,
		"activeProviderID":        "",
		"providers":               []any{},
		"skills":                  []any{},
		"corpusLibraries":         []any{map[string]any{"id": "c1", "entries": []any{}}},
		"globalPreset":            "存档预设",
	}

	MergeArchivedKeys(archived, local)

	if local["coreDeviceToken"] != "local-token" || local["coreServerEnabled"] != true ||
		local["coreServerPort"] != 9099 || local["coreBindMode"] != "lan" {
		t.Fatalf("local PC Core settings overwritten: %+v", local)
	}
	if local["ownerID"] != "local-owner" || local["owner"] != "local-name" || local["theme"] != "dark" ||
		local["bodyFontSize"] != 17 || local["readingFontSize"] != 18 ||
		local["limitAnimationFrameRate"] != false || local["hapticsEnabled"] != true {
		t.Fatalf("local appearance settings overwritten: %+v", local)
	}
	if local["reservedOutputTokens"] != 1234 || local["activeProjectId"] != nil {
		t.Fatalf("legacy output budget or active project leaked: %+v", local)
	}
	if local["requireAgentApproval"] != true {
		t.Fatalf("requireApproval not migrated: %+v", local["requireAgentApproval"])
	}
	if local["globalPromptCacheHitTokens"] != 111 || local["globalPromptCacheMissTokens"] != 222 ||
		local["globalCacheMetricsRequests"] != 5 {
		t.Fatalf("cache aliases not migrated: %+v", local)
	}
	if local["globalPreset"] != "存档预设" {
		t.Fatalf("default key not copied: %+v", local["globalPreset"])
	}
	if local["activeProviderID"] != "local-p" {
		t.Fatalf("empty activeProviderID overwrote local: %+v", local["activeProviderID"])
	}
	if providers, ok := local["providers"].([]any); !ok || len(providers) != 1 || providers[0].(map[string]any)["id"] != "local-p" {
		t.Fatalf("empty providers overwrote local: %+v", local["providers"])
	}
	if skills, ok := local["skills"].([]any); !ok || len(skills) != 1 || skills[0].(map[string]any)["id"] != "local-skill" {
		t.Fatalf("empty skills overwrote local: %+v", local["skills"])
	}
	if libs, ok := local["corpusLibraries"].([]any); !ok || len(libs) != 1 || libs[0].(map[string]any)["id"] != "local-corpus" {
		t.Fatalf("entry-less corpusLibraries overwrote local: %+v", local["corpusLibraries"])
	}
	if entries, ok := local["universeEntries"].([]any); !ok || len(entries) != 1 || entries[0].(map[string]any)["id"] != "u-local" {
		t.Fatalf("worldbooks key was not skipped: %+v", local["universeEntries"])
	}
}

func TestMergeArchivedKeysPrefersModernAliasesAndMergesLists(t *testing.T) {
	local := map[string]any{
		"requireAgentApproval":        false,
		"globalPromptCacheHitTokens":  1,
		"globalPromptCacheMissTokens": 2,
		"globalCacheMetricsRequests":  3,
		"skills":                      []any{map[string]any{"id": "local-skill"}},
		"corpusLibraries":             []any{map[string]any{"id": "local-corpus"}},
		"universeEntries":             []any{map[string]any{"id": "u1", "title": "本地"}},
		"providers":                   []any{map[string]any{"id": "local-p"}},
		"activeProviderID":            "local-p",
	}
	archived := map[string]any{
		"requireAgentApproval":        true,
		"requireApproval":             false,
		"globalPromptCacheHitTokens":  100,
		"promptCacheHitTokens":        111,
		"globalPromptCacheMissTokens": 200,
		"promptCacheMissTokens":       222,
		"globalCacheMetricsRequests":  300,
		"cacheMetricsRequests":        333,
		"skills":                      []any{map[string]any{"id": "archived-skill"}},
		"agents":                      []any{map[string]any{"id": "agent-1"}},
		"skillProfiles":               []any{map[string]any{"id": "profile-1"}},
		"chatShortcuts":               []any{map[string]any{"id": "shortcut-1"}},
		"corpusLibraries": []any{map[string]any{
			"id": "archived-corpus", "entries": []any{map[string]any{"id": "e1"}},
		}},
		"universeEntries": []any{
			map[string]any{"id": "u1", "title": "存档重复"},
			map[string]any{"id": "u2", "title": "存档新增"},
		},
		"providers":        []any{map[string]any{"id": "p1"}, map[string]any{"id": "p2"}},
		"activeProviderID": "p2",
	}

	MergeArchivedKeys(archived, local)

	if local["requireAgentApproval"] != true {
		t.Fatalf("modern requireAgentApproval did not win: %+v", local["requireAgentApproval"])
	}
	if local["globalPromptCacheHitTokens"] != 100 || local["globalPromptCacheMissTokens"] != 200 ||
		local["globalCacheMetricsRequests"] != 300 {
		t.Fatalf("modern cache keys did not win: %+v", local)
	}
	skills, _ := local["skills"].([]any)
	if len(skills) != 1 || skills[0].(map[string]any)["id"] != "archived-skill" {
		t.Fatalf("non-empty skills did not replace local: %+v", local["skills"])
	}
	for key, want := range map[string]string{"agents": "agent-1", "skillProfiles": "profile-1", "chatShortcuts": "shortcut-1"} {
		items, _ := local[key].([]any)
		if len(items) != 1 || items[0].(map[string]any)["id"] != want {
			t.Fatalf("%s did not replace local: %+v", key, local[key])
		}
	}
	libs, _ := local["corpusLibraries"].([]any)
	if len(libs) != 1 || libs[0].(map[string]any)["id"] != "archived-corpus" {
		t.Fatalf("non-empty corpusLibraries did not replace local: %+v", local["corpusLibraries"])
	}
	entries, _ := local["universeEntries"].([]any)
	if len(entries) != 2 {
		t.Fatalf("universeEntries merged to %d entries, want 2: %+v", len(entries), entries)
	}
	if entries[0].(map[string]any)["title"] != "本地" || entries[1].(map[string]any)["id"] != "u2" {
		t.Fatalf("universeEntries order/content = %+v, want local first then new archived", entries)
	}
	providers, _ := local["providers"].([]any)
	if len(providers) != 2 || providers[1].(map[string]any)["id"] != "p2" {
		t.Fatalf("providers not replaced: %+v", local["providers"])
	}
	if local["activeProviderID"] != "p2" {
		t.Fatalf("activeProviderID = %+v, want p2", local["activeProviderID"])
	}
}

func TestNormalizeOutputBudgetAndSkillEntries(t *testing.T) {
	t.Run("output budget", func(t *testing.T) {
		local := map[string]any{"reservedOutputTokens": 1}
		normalizeOutputBudget(map[string]any{"globalPreset": "x"}, local)
		if local["reservedOutputTokens"] != 1 {
			t.Fatalf("missing alias changed local: %+v", local)
		}
		normalizeOutputBudget(map[string]any{"outputBudgetTokens": 2222}, local)
		if local["reservedOutputTokens"] != 2222 {
			t.Fatalf("reservedOutputTokens = %+v, want 2222", local["reservedOutputTokens"])
		}
	})

	t.Run("skill entries", func(t *testing.T) {
		promptOnly := map[string]any{"id": "1", "prompt": "P"}
		contentOnly := map[string]any{"id": "2", "content": "C"}
		both := map[string]any{"id": "3", "prompt": "P3", "content": "C3"}
		neither := map[string]any{"id": "4", "name": "无正文"}
		archived := map[string]any{
			"skills": []any{promptOnly, contentOnly, both, neither, "not-a-map"},
		}
		normalizeSkillEntries(archived)
		if promptOnly["content"] != "P" || promptOnly["prompt"] != "P" {
			t.Fatalf("prompt-only skill = %+v", promptOnly)
		}
		if contentOnly["prompt"] != "C" || contentOnly["content"] != "C" {
			t.Fatalf("content-only skill = %+v", contentOnly)
		}
		if both["prompt"] != "P3" || both["content"] != "C3" {
			t.Fatalf("both-spellings skill = %+v, want values untouched", both)
		}
		if _, exists := neither["prompt"]; exists {
			t.Fatalf("skill without body gained prompt: %+v", neither)
		}
		if _, exists := neither["content"]; exists {
			t.Fatalf("skill without body gained content: %+v", neither)
		}
		normalizeSkillEntries(map[string]any{"skills": "not-a-list"})
		normalizeSkillEntries(map[string]any{})
	})
}

func TestMergeFlatWorldbooks(t *testing.T) {
	local := map[string]any{
		"universeEntries": []any{
			map[string]any{"id": "local-1", "title": "本地", "body": "本地设定", "kind": "preset"},
		},
	}
	archived := map[string]any{
		"worldbooks": []any{
			map[string]any{"id": "local-1", "title": "重复", "content": "应跳过"},
			map[string]any{"id": "w1", "title": "港城", "content": "海雾常年不散", "enabled": false},
			map[string]any{"title": "自动编号", "content": "无编号正文"},
			map[string]any{"title": "   ", "content": "空白标题"},
			map[string]any{"title": "空白内容", "content": "   "},
			"not-a-map",
		},
	}

	mergeFlatWorldbooks(archived, local)

	entries, ok := local["universeEntries"].([]any)
	if !ok {
		t.Fatalf("universeEntries = %T, want []any", local["universeEntries"])
	}
	if len(entries) != 3 {
		t.Fatalf("universeEntries = %d entries, want 3: %+v", len(entries), entries)
	}
	first := entries[0].(map[string]any)
	if first["id"] != "local-1" || first["title"] != "本地" {
		t.Fatalf("existing entry changed: %+v", first)
	}
	worldbook := entries[1].(map[string]any)
	if worldbook["id"] != "w1" || worldbook["title"] != "港城" || worldbook["body"] != "海雾常年不散" ||
		worldbook["kind"] != string(models.UniverseWorldbook) || worldbook["enabled"] != false {
		t.Fatalf("worldbook entry = %+v", worldbook)
	}
	if updated, ok := worldbook["updatedAt"].(models.Date); !ok || updated.IsZero() {
		t.Fatalf("worldbook updatedAt = %+v, want non-zero models.Date", worldbook["updatedAt"])
	}
	generated := entries[2].(map[string]any)
	if id, ok := generated["id"].(string); !ok || id == "" {
		t.Fatalf("generated worldbook id = %+v, want non-empty", generated["id"])
	}
	if generated["title"] != "自动编号" || generated["body"] != "无编号正文" || generated["enabled"] != true {
		t.Fatalf("generated worldbook = %+v, want enabled by default", generated)
	}

	emptyLocal := map[string]any{}
	mergeFlatWorldbooks(map[string]any{"worldbooks": []any{map[string]any{"title": "新", "content": "正文"}}}, emptyLocal)
	if items, ok := emptyLocal["universeEntries"].([]any); !ok || len(items) != 1 {
		t.Fatalf("worldbooks into empty local = %+v, want one entry", emptyLocal["universeEntries"])
	}
}

func TestMergeUniverseJSON(t *testing.T) {
	localValue := []any{
		map[string]any{"id": "a", "title": "本地A"},
		map[string]any{"id": "b", "title": "本地B"},
	}
	archivedValue := []any{
		map[string]any{"id": "b", "title": "存档B"},
		map[string]any{"id": "c", "title": "存档C"},
		map[string]any{"title": "无编号"},
		map[string]any{"id": "", "title": "空编号"},
		map[string]any{"id": float64(7), "title": "非字符串编号"},
	}
	merged := mergeUniverseJSON(localValue, archivedValue).([]any)
	if len(merged) != 6 {
		t.Fatalf("merged entries = %d, want 6: %+v", len(merged), merged)
	}
	if merged[0].(map[string]any)["title"] != "本地A" || merged[1].(map[string]any)["title"] != "本地B" {
		t.Fatalf("local entries not preserved first: %+v", merged[:2])
	}
	if merged[2].(map[string]any)["id"] != "c" {
		t.Fatalf("new archived entry = %+v, want c first", merged[2])
	}
	for _, item := range merged[3:] {
		if _, ok := item.(map[string]any); !ok {
			t.Fatalf("non-map entry in merged output: %+v", item)
		}
	}

	onlyArchived := mergeUniverseJSON(nil, archivedValue).([]any)
	if len(onlyArchived) != 5 {
		t.Fatalf("nil local merged to %d entries, want 5", len(onlyArchived))
	}
	archivedNotSlice := mergeUniverseJSON(localValue, "bad").([]any)
	if len(archivedNotSlice) != 2 {
		t.Fatalf("non-slice archived changed local: %+v", archivedNotSlice)
	}
	none := mergeUniverseJSON("bad", nil).([]any)
	if len(none) != 0 {
		t.Fatalf("non-slice both = %+v, want empty slice", none)
	}
}

func TestMergeUniverseEntries(t *testing.T) {
	dst := models.NewSettings()
	existing := models.UniverseEntry{ID: "u1", Title: "已有", Body: "原正文", Kind: models.UniverseWorldbook, Enabled: true}
	dst.UniverseEntries = []models.UniverseEntry{existing}

	if MergeUniverseEntries(&dst, nil) {
		t.Fatal("nil entries reported a change")
	}
	changed := MergeUniverseEntries(&dst, []models.UniverseEntry{
		{ID: "u1", Title: "重复", Body: "新正文", Kind: models.UniversePreset, Enabled: true},
		{ID: "u2", Title: "新增", Body: "新设定", Kind: models.UniversePreset, Enabled: true},
		{ID: "u2", Title: "同一批重复", Body: "忽略", Kind: models.UniversePreset, Enabled: true},
	})
	if !changed {
		t.Fatal("new entry did not report a change")
	}
	if len(dst.UniverseEntries) != 2 {
		t.Fatalf("UniverseEntries = %+v, want 2 entries", dst.UniverseEntries)
	}
	if dst.UniverseEntries[0].Title != "已有" {
		t.Fatalf("existing entry replaced: %+v", dst.UniverseEntries[0])
	}
	if dst.UniverseEntries[1].ID != "u2" || dst.UniverseEntries[1].Title != "新增" {
		t.Fatalf("new entry = %+v", dst.UniverseEntries[1])
	}
	if MergeUniverseEntries(&dst, []models.UniverseEntry{{ID: "u2"}}) {
		t.Fatal("duplicate entries reported a change")
	}
}

func TestApplyBackupSettingsMergesUniverseAndWorldbooks(t *testing.T) {
	dst := models.NewSettings()
	dst.UniverseEntries = []models.UniverseEntry{{
		ID: "u1", Title: "本地", Body: "本地正文", Kind: models.UniversePreset, Enabled: true,
	}}
	raw := mustMergeJSON(t, map[string]any{
		"universeEntries": []any{
			map[string]any{"id": "u1", "title": "存档重复", "body": "存档正文", "kind": "preset", "enabled": true},
			map[string]any{"id": "u2", "title": "存档新增", "body": "存档新增正文", "kind": "preset", "enabled": true},
		},
		"worldbooks": []any{
			map[string]any{"id": "w1", "title": "港城", "content": "海雾常年不散"},
		},
	})

	if err := ApplyBackupSettings(&dst, raw); err != nil {
		t.Fatalf("ApplyBackupSettings: %v", err)
	}

	if len(dst.UniverseEntries) != 3 {
		t.Fatalf("UniverseEntries = %+v, want 3 entries", dst.UniverseEntries)
	}
	if dst.UniverseEntries[0].ID != "u1" || dst.UniverseEntries[0].Body != "本地正文" {
		t.Fatalf("local universe entry overwritten: %+v", dst.UniverseEntries[0])
	}
	if dst.UniverseEntries[1].ID != "w1" || dst.UniverseEntries[1].Body != "海雾常年不散" ||
		dst.UniverseEntries[1].Kind != models.UniverseWorldbook {
		t.Fatalf("flat worldbook = %+v", dst.UniverseEntries[1])
	}
	if dst.UniverseEntries[2].ID != "u2" || dst.UniverseEntries[2].Title != "存档新增" {
		t.Fatalf("archived universe entry = %+v", dst.UniverseEntries[2])
	}
}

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

func TestReconcileActiveProvider(t *testing.T) {
	providers := []any{
		map[string]any{"id": "p1"},
		"not-a-map",
		map[string]any{"id": "p2"},
	}
	cases := []struct {
		name      string
		local     map[string]any
		localID   string
		wantID    string
		wantLocal any
	}{
		{
			name:    "archive choice kept when it exists",
			local:   map[string]any{"providers": providers, "activeProviderID": "p2"},
			localID: "p1",
			wantID:  "p2",
		},
		{
			name:    "fallback to local when archive choice missing",
			local:   map[string]any{"providers": providers, "activeProviderID": "ghost"},
			localID: "p1",
			wantID:  "p1",
		},
		{
			name:    "fallback to local when archive choice non-string",
			local:   map[string]any{"providers": providers, "activeProviderID": float64(7)},
			localID: "p2",
			wantID:  "p2",
		},
		{
			name:    "fallback to first provider when neither matches",
			local:   map[string]any{"providers": providers, "activeProviderID": "ghost"},
			localID: "also-ghost",
			wantID:  "p1",
		},
		{
			name:    "no providers clears active id",
			local:   map[string]any{"activeProviderID": "p1"},
			localID: "p1",
			wantID:  "",
		},
		{
			name:    "no usable provider id clears active id",
			local:   map[string]any{"providers": []any{map[string]any{"id": float64(5)}, "bad"}, "activeProviderID": "p1"},
			localID: "p1",
			wantID:  "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reconcileActiveProvider(tc.local, tc.localID)
			if tc.local["activeProviderID"] != tc.wantID {
				t.Fatalf("activeProviderID = %#v, want %#v", tc.local["activeProviderID"], tc.wantID)
			}
		})
	}
}

func TestMergeFlatProviderFields(t *testing.T) {
	t.Run("creates android-default provider from flat fields", func(t *testing.T) {
		local := map[string]any{}
		archived := map[string]any{
			"baseUrl":      "https://android.example.com/v1",
			"primaryModel": "deepseek-chat",
			"temperature":  0.6,
			"maxTokens":    4096.0,
			"useStream":    true,
		}
		mergeFlatProviderFields(local, archived)
		providers, ok := local["providers"].([]any)
		if !ok || len(providers) != 1 {
			t.Fatalf("providers = %#v, want one created provider", local["providers"])
		}
		if local["activeProviderID"] != "android-default" {
			t.Fatalf("activeProviderID = %#v, want android-default", local["activeProviderID"])
		}
		provider := providers[0].(map[string]any)
		if provider["id"] != "android-default" || provider["displayName"] != "导入配置" ||
			provider["kind"] != "OPENAI_COMPATIBLE" {
			t.Fatalf("provider identity = %+v", provider)
		}
		if provider["baseURL"] != "https://android.example.com/v1" || provider["model"] != "deepseek-chat" {
			t.Fatalf("provider endpoint = %+v", provider)
		}
		if provider["temperature"] != 0.6 || provider["maxTokens"] != 4096 || provider["stream"] != true {
			t.Fatalf("provider tuning = %+v", provider)
		}
	})

	t.Run("writingModel is the fallback for primaryModel", func(t *testing.T) {
		local := map[string]any{}
		mergeFlatProviderFields(local, map[string]any{"writingModel": "gpt-fallback"})
		providers := local["providers"].([]any)
		provider := providers[0].(map[string]any)
		if provider["model"] != "gpt-fallback" {
			t.Fatalf("model = %#v, want writingModel fallback", provider["model"])
		}
	})

	t.Run("whitespace flat fields leave empty providers untouched", func(t *testing.T) {
		local := map[string]any{"providers": []any{}}
		mergeFlatProviderFields(local, map[string]any{"baseUrl": "   ", "primaryModel": "  "})
		if providers := local["providers"].([]any); len(providers) != 0 {
			t.Fatalf("providers = %+v, want none", providers)
		}
		if _, exists := local["activeProviderID"]; exists {
			t.Fatalf("activeProviderID set without provider: %+v", local["activeProviderID"])
		}
	})

	t.Run("fills only missing fields on the active provider", func(t *testing.T) {
		local := map[string]any{
			"activeProviderID": "p1",
			"providers": []any{
				map[string]any{"id": "p1", "baseURL": "https://local.example", "model": "", "temperature": 0.0, "maxTokens": 0.0},
				map[string]any{"id": "p2", "baseURL": "", "model": ""},
			},
		}
		archived := map[string]any{
			"baseUrl":      "https://archived.example",
			"primaryModel": "archived-model",
			"temperature":  0.9,
			"maxTokens":    8192.0,
			"useStream":    false,
		}
		mergeFlatProviderFields(local, archived)
		providers := local["providers"].([]any)
		p1 := providers[0].(map[string]any)
		if p1["baseURL"] != "https://local.example" {
			t.Fatalf("existing baseURL overwritten: %+v", p1)
		}
		if p1["model"] != "archived-model" || p1["temperature"] != 0.9 ||
			p1["maxTokens"] != 8192 || p1["stream"] != false {
			t.Fatalf("missing fields not filled: %+v", p1)
		}
		p2 := providers[1].(map[string]any)
		if p2["baseURL"] != "" || p2["model"] != "" {
			t.Fatalf("non-active provider was filled: %+v", p2)
		}
	})

	t.Run("keeps present non-zero values and explicit stream false", func(t *testing.T) {
		local := map[string]any{
			"activeProviderID": "p1",
			"providers": []any{map[string]any{
				"id": "p1", "baseURL": "https://local.example", "model": "local-model",
				"temperature": 0.3, "maxTokens": 16384.0, "stream": false,
			}},
		}
		archived := map[string]any{
			"baseUrl":      "https://archived.example",
			"primaryModel": "archived-model",
			"temperature":  0.9,
			"maxTokens":    8192.0,
			"useStream":    true,
		}
		mergeFlatProviderFields(local, archived)
		provider := local["providers"].([]any)[0].(map[string]any)
		if provider["baseURL"] != "https://local.example" || provider["model"] != "local-model" ||
			provider["temperature"] != 0.3 || provider["maxTokens"] != 16384.0 || provider["stream"] != false {
			t.Fatalf("rich provider overwritten: %+v", provider)
		}
	})

	t.Run("non-active provider entries are ignored", func(t *testing.T) {
		local := map[string]any{
			"activeProviderID": "missing",
			"providers":        []any{map[string]any{"id": "p1"}},
		}
		mergeFlatProviderFields(local, map[string]any{"baseUrl": "https://archived.example"})
		provider := local["providers"].([]any)[0].(map[string]any)
		if _, exists := provider["baseURL"]; exists {
			t.Fatalf("non-active provider gained baseURL: %+v", provider)
		}
	})
}

func TestApplyBackupSettingsReconcilesActiveProvider(t *testing.T) {
	t.Run("keeps local provider when archive omits providers", func(t *testing.T) {
		dst := models.NewSettings()
		localID := dst.ActiveProviderID
		if localID == "" || len(dst.Providers) == 0 {
			t.Fatal("fixture has no local provider")
		}
		raw := mustMergeJSON(t, map[string]any{"activeProviderID": "ghost"})
		if err := ApplyBackupSettings(&dst, raw); err != nil {
			t.Fatalf("ApplyBackupSettings: %v", err)
		}
		if dst.ActiveProviderID != localID {
			t.Fatalf("ActiveProviderID = %q, want local %q", dst.ActiveProviderID, localID)
		}
	})

	t.Run("archive active provider wins when it exists", func(t *testing.T) {
		dst := models.NewSettings()
		raw := mustMergeJSON(t, map[string]any{
			"providers": []any{
				map[string]any{"id": "p1", "kind": "OPENAI_COMPATIBLE"},
				map[string]any{"id": "p2", "kind": "OPENAI_COMPATIBLE"},
			},
			"activeProviderID": "p2",
		})
		if err := ApplyBackupSettings(&dst, raw); err != nil {
			t.Fatalf("ApplyBackupSettings: %v", err)
		}
		if dst.ActiveProviderID != "p2" || len(dst.Providers) != 2 {
			t.Fatalf("active=%q providers=%+v, want p2", dst.ActiveProviderID, dst.Providers)
		}
	})

	t.Run("falls back to first archived provider when local active is gone", func(t *testing.T) {
		dst := models.NewSettings()
		raw := mustMergeJSON(t, map[string]any{
			"providers": []any{
				map[string]any{"id": "new-1", "kind": "OPENAI_COMPATIBLE"},
				map[string]any{"id": "new-2", "kind": "OPENAI_COMPATIBLE"},
			},
		})
		if err := ApplyBackupSettings(&dst, raw); err != nil {
			t.Fatalf("ApplyBackupSettings: %v", err)
		}
		if dst.ActiveProviderID != "new-1" {
			t.Fatalf("ActiveProviderID = %q, want new-1", dst.ActiveProviderID)
		}
	})

	t.Run("empty archived providers keep local providers", func(t *testing.T) {
		dst := models.NewSettings()
		localID := dst.ActiveProviderID
		localCount := len(dst.Providers)
		raw := mustMergeJSON(t, map[string]any{"providers": []any{}, "activeProviderID": ""})
		if err := ApplyBackupSettings(&dst, raw); err != nil {
			t.Fatalf("ApplyBackupSettings: %v", err)
		}
		if dst.ActiveProviderID != localID || len(dst.Providers) != localCount {
			t.Fatalf("local providers replaced: active=%q count=%d", dst.ActiveProviderID, len(dst.Providers))
		}
	})

	t.Run("flat android fields create and activate a provider", func(t *testing.T) {
		dst := models.NewSettings()
		dst.Providers = nil
		dst.ActiveProviderID = ""
		raw := mustMergeJSON(t, map[string]any{
			"baseUrl":      "https://android.example.com/v1",
			"primaryModel": "deepseek-chat",
			"temperature":  0.5,
			"maxTokens":    2048,
			"useStream":    true,
		})
		if err := ApplyBackupSettings(&dst, raw); err != nil {
			t.Fatalf("ApplyBackupSettings: %v", err)
		}
		if dst.ActiveProviderID != "android-default" || len(dst.Providers) != 1 {
			t.Fatalf("active=%q providers=%+v", dst.ActiveProviderID, dst.Providers)
		}
		provider := dst.Providers[0]
		if provider.Kind != models.ProviderOpenAICompatible ||
			provider.BaseURL != "https://android.example.com/v1" ||
			provider.Model != "deepseek-chat" || provider.Temperature != 0.5 ||
			provider.MaxTokens != 2048 || !provider.Stream {
			t.Fatalf("provider = %+v", provider)
		}
	})

	t.Run("archive provider keeps its own fields while flat aliases fill gaps", func(t *testing.T) {
		dst := models.NewSettings()
		raw := mustMergeJSON(t, map[string]any{
			"providers": []any{
				map[string]any{"id": "p1", "kind": "OPENAI_COMPATIBLE", "baseURL": "https://ios.example/v1"},
			},
			"activeProviderID": "p1",
			"baseUrl":          "https://android.example/v1",
			"primaryModel":     "android-model",
			"temperature":      0.4,
			"maxTokens":        4096,
			"useStream":        true,
		})
		if err := ApplyBackupSettings(&dst, raw); err != nil {
			t.Fatalf("ApplyBackupSettings: %v", err)
		}
		if len(dst.Providers) != 1 {
			t.Fatalf("providers = %+v", dst.Providers)
		}
		provider := dst.Providers[0]
		if provider.BaseURL != "https://ios.example/v1" {
			t.Fatalf("archive baseURL overwritten: %q", provider.BaseURL)
		}
		if provider.Model != "android-model" || provider.Temperature != 0.4 ||
			provider.MaxTokens != 4096 || !provider.Stream {
			t.Fatalf("flat fields not applied to missing provider fields: %+v", provider)
		}
	})
}

func TestSettingsFromMergedMap(t *testing.T) {
	machine := models.NewSettings()
	machine.OwnerID = "machine-owner"
	machine.Theme = models.ThemeDark
	machine.BodyFontSize = 16
	machine.LimitAnimationFrameRate = true
	machine.HapticsEnabled = false
	machine.CoreServerEnabled = true
	machine.CoreServerPort = 9099
	machine.CoreBindMode = "lan"
	machine.CoreDeviceToken = "machine-token"

	local := map[string]any{
		"globalPreset":            "合并预设",
		"ownerID":                 "archive-owner",
		"theme":                   "light",
		"bodyFontSize":            12,
		"limitAnimationFrameRate": false,
		"hapticsEnabled":          true,
		"coreServerEnabled":       false,
		"coreServerPort":          7000,
		"coreBindMode":            "loopback",
		"coreDeviceToken":         "archive-token",
		"skills":                  nil,
	}

	merged, err := SettingsFromMergedMap(local, machine)
	if err != nil {
		t.Fatalf("SettingsFromMergedMap: %v", err)
	}
	if merged.GlobalPreset != "合并预设" {
		t.Fatalf("GlobalPreset = %q", merged.GlobalPreset)
	}
	if merged.OwnerID != machine.OwnerID || merged.Theme != machine.Theme ||
		merged.BodyFontSize != machine.BodyFontSize ||
		merged.LimitAnimationFrameRate != machine.LimitAnimationFrameRate ||
		merged.HapticsEnabled != machine.HapticsEnabled {
		t.Fatalf("machine appearance not restored: %+v", merged)
	}
	if merged.CoreServerEnabled != machine.CoreServerEnabled ||
		merged.CoreServerPort != machine.CoreServerPort ||
		merged.CoreBindMode != machine.CoreBindMode ||
		merged.CoreDeviceToken != machine.CoreDeviceToken {
		t.Fatalf("machine PC Core settings not restored: %+v", merged)
	}
	if merged.Skills == nil || merged.Providers == nil || merged.CorpusLibraries == nil {
		t.Fatalf("Normalize did not fill nil collections: %+v", merged)
	}

	if _, err := SettingsFromMergedMap(map[string]any{"bodyFontSize": "big"}, machine); err == nil ||
		!strings.Contains(err.Error(), "settings merge:") {
		t.Fatalf("type mismatch error = %v, want settings merge: prefix", err)
	}
	if _, err := SettingsFromMergedMap(map[string]any{"bad": func() {}}, machine); err == nil {
		t.Fatal("unmarshalable local map succeeded")
	}
}

func TestProviderAndFieldHelpers(t *testing.T) {
	providers := []any{
		"bad",
		map[string]any{"id": "p1"},
		map[string]any{"id": "p2"},
	}
	if !containsProviderID(providers, "p2") {
		t.Fatal("containsProviderID missed p2")
	}
	if containsProviderID(providers, "p3") || containsProviderID(nil, "p1") || containsProviderID("bad", "p1") {
		t.Fatal("containsProviderID reported a missing provider")
	}
	if got := firstProviderID(providers); got != "p1" {
		t.Fatalf("firstProviderID = %q, want p1", got)
	}
	if got := firstProviderID([]any{map[string]any{"id": float64(5)}, map[string]any{"id": "p2"}}); got != "p2" {
		t.Fatalf("firstProviderID with non-string id = %q, want p2", got)
	}
	if got := firstProviderID(nil); got != "" {
		t.Fatalf("firstProviderID(nil) = %q, want empty", got)
	}

	for _, value := range []any{nil, "", "   ", 42} {
		if !emptyString(value) {
			t.Fatalf("emptyString(%#v) = false, want true", value)
		}
	}
	if emptyString("x") {
		t.Fatal("emptyString(x) = true, want false")
	}

	for _, value := range []any{nil, "5", 0.0} {
		if !missingOrZero(value) {
			t.Fatalf("missingOrZero(%#v) = false, want true", value)
		}
	}
	if missingOrZero(0.5) {
		t.Fatal("missingOrZero(0.5) = true, want false")
	}
}
