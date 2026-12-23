package archive

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestReconcileActiveProvider(t *testing.T) {
	providers := []any{
		map[string]any{"id": "p1"},
		"not-a-map",
		map[string]any{"id": "p2"},
	}
	cases := []struct {
		name    string
		local   map[string]any
		localID string
		wantID  string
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
				map[string]any{"id": "p1", "kind": "OPENAI_COMPATIBLE", "baseURL": "https://archive.example/v1"},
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
		if provider.BaseURL != "https://archive.example/v1" {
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
