package models

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestAllModelRoles(t *testing.T) {
	roles := AllModelRoles()
	want := []ModelRole{
		ModelRolePrimary,
		ModelRoleStructureEdit,
		ModelRoleStyleEdit,
		ModelRoleWorld,
		ModelRoleSummary,
		ModelRoleRoleplay,
		ModelRoleTranslation,
	}
	if len(roles) != len(want) {
		t.Fatalf("AllModelRoles len = %d, want %d", len(roles), len(want))
	}
	for i, desc := range roles {
		if desc.Role != want[i] {
			t.Errorf("roles[%d].Role = %q, want %q", i, desc.Role, want[i])
		}
		if desc.Title == "" || desc.UsageSummary == "" || desc.FallbackSummary == "" {
			t.Errorf("roles[%d] has empty descriptor fields: %+v", i, desc)
		}
	}
}

func TestResolveModelFallbackChains(t *testing.T) {
	active := ProviderSetting{ID: "p-active", Kind: ProviderDeepSeek, Model: "  provider-default  "}
	trans := ProviderSetting{ID: "p-trans", Kind: ProviderOpenRouter, Model: "  trans-provider-model  "}
	base := AppSettings{
		Providers:             []ProviderSetting{active, trans},
		ActiveProviderID:      "p-active",
		TranslationProviderID: "p-trans",
	}

	if got := base.ResolveModel(ModelRolePrimary); got != "provider-default" {
		t.Fatalf("primary fallback to provider = %q, want provider-default", got)
	}
	if got := base.ResolveModel(ModelRoleTranslation); got != "trans-provider-model" {
		t.Fatalf("translation fallback to translation provider = %q, want trans-provider-model", got)
	}

	withWriting := base
	withWriting.WritingModel = "  writing-m  "
	for _, role := range []ModelRole{
		ModelRolePrimary, ModelRoleStructureEdit, ModelRoleStyleEdit,
		ModelRoleWorld, ModelRoleSummary, ModelRoleRoleplay,
	} {
		if got := withWriting.ResolveModel(role); got != "writing-m" {
			t.Errorf("%s with writingModel = %q, want writing-m", role, got)
		}
	}

	withPrimary := withWriting
	withPrimary.PrimaryModel = "  primary-m  "
	for _, role := range []ModelRole{
		ModelRolePrimary, ModelRoleStructureEdit, ModelRoleStyleEdit,
		ModelRoleWorld, ModelRoleSummary, ModelRoleRoleplay,
	} {
		if got := withPrimary.ResolveModel(role); got != "primary-m" {
			t.Errorf("%s with primaryModel = %q, want primary-m", role, got)
		}
	}

	withSummaryAndStyle := withPrimary
	withSummaryAndStyle.SummaryModel = "  summary-m  "
	withSummaryAndStyle.StyleEditModel = "  style-m  "
	if got := withSummaryAndStyle.ResolveModel(ModelRoleSummary); got != "summary-m" {
		t.Errorf("summary = %q, want summary-m", got)
	}
	if got := withSummaryAndStyle.ResolveModel(ModelRoleWorld); got != "summary-m" {
		t.Errorf("world fallback to summary = %q, want summary-m", got)
	}
	if got := withSummaryAndStyle.ResolveModel(ModelRoleStyleEdit); got != "style-m" {
		t.Errorf("style_edit = %q, want style-m", got)
	}
	if got := withSummaryAndStyle.ResolveModel(ModelRoleStructureEdit); got != "style-m" {
		t.Errorf("structure_edit fallback to style_edit = %q, want style-m", got)
	}

	all := withSummaryAndStyle
	all.StructureEditModel = "  struct-m  "
	all.WorldModel = "  world-m  "
	all.RoleplayModel = "  rp-m  "
	all.TranslationModel = "  trans-m  "
	checks := map[ModelRole]string{
		ModelRolePrimary:       "primary-m",
		ModelRoleStructureEdit: "struct-m",
		ModelRoleStyleEdit:     "style-m",
		ModelRoleWorld:         "world-m",
		ModelRoleSummary:       "summary-m",
		ModelRoleRoleplay:      "rp-m",
		ModelRoleTranslation:   "trans-m",
	}
	for role, want := range checks {
		if got := all.ResolveModel(role); got != want {
			t.Errorf("%s = %q, want %q", role, got, want)
		}
	}

	noProviders := AppSettings{PrimaryModel: "  only-primary  "}
	if got := noProviders.ResolveModel(ModelRoleTranslation); got != "only-primary" {
		t.Errorf("translation with no providers = %q, want only-primary", got)
	}
	empty := AppSettings{}
	if got := empty.ResolveModel(ModelRolePrimary); got != "" {
		t.Errorf("empty settings primary = %q, want empty", got)
	}
}

func TestGlobalPresetsAndAIFlavorRules(t *testing.T) {
	compliance := DefaultCompliancePresetItem()
	if compliance.ID != "official-compliance-default" || !compliance.Enabled || compliance.Title == "" || compliance.Content == "" {
		t.Fatalf("unexpected DefaultCompliancePresetItem: %+v", compliance)
	}

	migrated := MigrateLegacyAIFlavorRules("  禁用排比  \r\n\n禁用排比\n  少用形容词 \n   \n禁止总结性结尾\n")
	if len(migrated) != 3 {
		t.Fatalf("migrated len = %d, want 3: %+v", len(migrated), migrated)
	}
	if migrated[0].ID != "legacy-ai-flavor-1" || migrated[0].Text != "禁用排比" || !migrated[0].Enabled || migrated[0].Kind != "rule" {
		t.Errorf("unexpected migrated[0]: %+v", migrated[0])
	}
	if migrated[1].ID != "legacy-ai-flavor-2" || migrated[1].Text != "少用形容词" {
		t.Errorf("unexpected migrated[1]: %+v", migrated[1])
	}
	if migrated[2].ID != "legacy-ai-flavor-3" || migrated[2].Text != "禁止总结性结尾" {
		t.Errorf("unexpected migrated[2]: %+v", migrated[2])
	}

	legacy := AppSettings{
		GlobalPreset:  "  legacy preset  ",
		AIFlavorRules: "  legacy rule  ",
	}
	if got := legacy.EffectiveGlobalPreset(); got != "legacy preset" {
		t.Errorf("EffectiveGlobalPreset legacy = %q, want legacy preset", got)
	}
	if got := legacy.EffectiveAIFlavorRules(); got != "legacy rule" {
		t.Errorf("EffectiveAIFlavorRules legacy = %q, want legacy rule", got)
	}

	composite := AppSettings{
		GlobalPreset: "ignored",
		GlobalPresetItems: []GlobalPresetItem{
			{ID: "1", Title: "A", Content: "  First  ", Enabled: true},
			{ID: "2", Title: "B", Content: "Disabled", Enabled: false},
			{ID: "3", Title: "C", Content: "   ", Enabled: true},
			{ID: "4", Title: "D", Content: "Second", Enabled: true},
		},
		AIFlavorRules: "ignored",
		AIFlavorRuleItems: []AIFlavorRule{
			{ID: "r1", Text: "  Rule 1  ", Enabled: true, Kind: "rule"},
			{ID: "r2", Text: "Rule 2", Enabled: false, Kind: "rule"},
			{ID: "r3", Text: "Rule 3", Enabled: true, Kind: "rule"},
		},
	}
	if got := composite.EffectiveGlobalPreset(); got != "First\n\nSecond" {
		t.Errorf("EffectiveGlobalPreset composite = %q, want First\\n\\nSecond", got)
	}
	if got := composite.EffectiveAIFlavorRules(); got != "Rule 1\nRule 3" {
		t.Errorf("EffectiveAIFlavorRules composite = %q, want Rule 1\\nRule 3", got)
	}

	var norm AppSettings
	norm.Normalize()
	if norm.GlobalPresetItems == nil || norm.AIFlavorRuleItems == nil || norm.PromptBlockPreferences == nil {
		t.Fatalf("Normalize should initialize GlobalPresetItems, AIFlavorRuleItems, and PromptBlockPreferences to non-nil slices")
	}

	seeded := MigrateLegacyGlobalPreset("")
	if len(seeded) != 1 || seeded[0].ID != "official-compliance-default" {
		t.Fatalf("MigrateLegacyGlobalPreset empty = %+v", seeded)
	}
	migratedPreset := MigrateLegacyGlobalPreset("  保持冷静  ")
	if len(migratedPreset) != 1 || migratedPreset[0].Content != "保持冷静" || !migratedPreset[0].Enabled {
		t.Fatalf("MigrateLegacyGlobalPreset legacy = %+v", migratedPreset)
	}

	composite.PromptBlockPreferences = []PromptBlockPreference{{Category: "全局预设", Enabled: false, Order: 20}}
	cloned := CloneAppSettings(composite)
	cloned.GlobalPresetItems[0].Content = "mutated"
	cloned.AIFlavorRuleItems[0].Text = "mutated"
	cloned.PromptBlockPreferences[0].Enabled = true
	if composite.GlobalPresetItems[0].Content == "mutated" || composite.AIFlavorRuleItems[0].Text == "mutated" || composite.PromptBlockPreferences[0].Enabled {
		t.Fatalf("CloneAppSettings should copy GlobalPresetItems, AIFlavorRuleItems, and PromptBlockPreferences")
	}
}

func TestDiagnosticEvent29FieldsRoundTrip(t *testing.T) {
	ev := DiagnosticEvent{
		Timestamp:          1735550000000,
		TaskRef:            "task-1",
		Operation:          "generate",
		Stage:              "stream",
		Result:             "ok",
		Failure:            "none",
		HTTPStatus:         200,
		Completed:          1,
		Total:              1,
		ElapsedMs:          1234,
		Streaming:          true,
		CompatibilityRetry: true,
		OutputBudget:       4096,
		InputTokens:        512,
		OutputTokens:       256,
		ResponseChunks:     10,
		VisibleChunks:      8,
		ReasoningChunks:    2,
		UnrecognizedChunks: 1,
		Finish:             "stop",
		RetryCount:         2,
		QueueMs:            150,
		TaskState:          "completed",
		FailureCategory:    "timeout",
		Capabilities:       "tools,reasoning",
		GatewayFailure:     "bad_gateway",
		TransportDetail:    "h2_reset",
		RequestBytes:       8192,
		WritingBudget:      "standard",
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		t.Fatalf("unmarshal keys: %v", err)
	}
	if len(keys) != 29 {
		t.Fatalf("DiagnosticEvent JSON field count = %d, want 29: %v", len(keys), keys)
	}
	var decoded DiagnosticEvent
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal event: %v", err)
	}
	if decoded != ev {
		t.Fatalf("round-trip mismatch:\ngot:  %+v\nwant: %+v", decoded, ev)
	}
}

func TestEffectiveSkillProfiles(t *testing.T) {
	settings := AppSettings{
		Skills: []Skill{
			{ID: "s1", Name: "节奏控制", Content: "保持紧凑节奏", Enabled: true},
			{ID: "s2", Name: "禁用技能", Content: "忽略", Enabled: false},
		},
	}
	projected := settings.EffectiveSkillProfiles()
	if len(projected) != 2 {
		t.Fatalf("projected len = %d, want 2", len(projected))
	}
	if projected[0].ID != "s1" || projected[0].Name != "节奏控制" || projected[0].Prompt != "保持紧凑节奏" || !projected[0].Enabled {
		t.Errorf("unexpected projected[0]: %+v", projected[0])
	}
	if len(settings.SkillProfiles) != 0 {
		t.Errorf("EffectiveSkillProfiles mutated SkillProfiles: %+v", settings.SkillProfiles)
	}

	explicit := []SkillProfile{
		{ID: "sp1", Name: "结构校对", Prompt: "检查伏笔", Enabled: true, Category: "editing"},
	}
	settings.SkillProfiles = explicit
	got := settings.EffectiveSkillProfiles()
	if len(got) != 1 || got[0].Category != "editing" || !slices.Equal(got[0].BoundAgentIDs, explicit[0].BoundAgentIDs) {
		t.Fatalf("expected explicit SkillProfiles, got %+v", got)
	}
}
