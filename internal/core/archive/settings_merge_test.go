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

func mustApplyBackupSettings(t *testing.T, dst *models.AppSettings, raw json.RawMessage) {
	t.Helper()
	if err := ApplyBackupSettings(dst, raw); err != nil {
		t.Fatalf("ApplyBackupSettings: %v", err)
	}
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

	mustApplyBackupSettings(t, &dst, raw)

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

	for _, tc := range []struct {
		name string
		raw  json.RawMessage
	}{
		{"malformed JSON", json.RawMessage("{")},
		{"non-object JSON", json.RawMessage("[]")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := ApplyBackupSettings(&dst, tc.raw); err == nil || !strings.Contains(err.Error(), "settings:") {
				t.Fatalf("%s error = %v, want settings: prefix", tc.name, err)
			}
		})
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

	mustApplyBackupSettings(t, &dst, raw)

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
