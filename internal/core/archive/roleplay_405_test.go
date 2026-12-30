package archive

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"frthink/internal/core/models"
)

func compactJSON(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		t.Fatalf("compact JSON: %v", err)
	}
	return buf.String()
}

func TestRoleplayArchiveRoundTrip(t *testing.T) {
	roleplay := json.RawMessage(`{"sessions":[{"id":"rp-1","title":"试戏"}],"version":1}`)
	project := models.NewProject("测试书")
	payload := models.NewProjectPayload()

	raw, err := ExportFullJSON(models.NewSettings(), []ExportProject{
		{
			Project:         project,
			Payload:         payload,
			RoleplayArchive: roleplay,
		},
	}, project.ID, nil, nil, nil)
	if err != nil {
		t.Fatalf("ExportFullJSON: %v", err)
	}

	full, err := ParseFull(raw)
	if err != nil {
		t.Fatalf("ParseFull: %v", err)
	}
	if len(full.Projects) != 1 {
		t.Fatalf("projects len = %d, want 1", len(full.Projects))
	}
	if got := compactJSON(t, full.Projects[0].RoleplayArchive); got != string(roleplay) {
		t.Fatalf("ParseFull RoleplayArchive = %s, want %s", got, roleplay)
	}

	path := filepath.Join(t.TempDir(), "full.frthink")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	plan, err := PlanFullImport(path)
	if err != nil {
		t.Fatalf("PlanFullImport: %v", err)
	}
	defer func() { _ = plan.Close() }()

	var streamed json.RawMessage
	if err := plan.EachProject(func(b Backup) error {
		streamed = b.RoleplayArchive
		return nil
	}); err != nil {
		t.Fatalf("EachProject: %v", err)
	}
	if got := compactJSON(t, streamed); got != string(roleplay) {
		t.Fatalf("streamed RoleplayArchive = %s, want %s", got, roleplay)
	}
}

func TestApplyBackupSettings405Fields(t *testing.T) {
	src := models.NewSettings()
	src.PrimaryModel = "primary-405"
	src.WritingModel = "writing-405"
	src.TranslationModel = "translation-405"
	src.StructureEditModel = "structure-405"
	src.StyleEditModel = "style-405"
	src.WorldModel = "world-405"
	src.RoleplayModel = "roleplay-405"
	src.GlobalPresetItems = []models.GlobalPresetItem{models.DefaultCompliancePresetItem()}
	src.AIFlavorRuleItems = models.MigrateLegacyAIFlavorRules("少用比喻\n禁用总结句")

	raw, err := json.Marshal(src)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	dst := models.NewSettings()
	if err := ApplyBackupSettings(&dst, raw); err != nil {
		t.Fatalf("ApplyBackupSettings: %v", err)
	}

	if dst.PrimaryModel != "primary-405" ||
		dst.WritingModel != "writing-405" ||
		dst.TranslationModel != "translation-405" ||
		dst.StructureEditModel != "structure-405" ||
		dst.StyleEditModel != "style-405" ||
		dst.WorldModel != "world-405" ||
		dst.RoleplayModel != "roleplay-405" {
		t.Fatalf("model role fields did not round-trip: %+v", dst)
	}
	if len(dst.GlobalPresetItems) != 1 || dst.GlobalPresetItems[0].ID != "official-compliance-default" {
		t.Fatalf("GlobalPresetItems did not round-trip: %+v", dst.GlobalPresetItems)
	}
	if len(dst.AIFlavorRuleItems) != 2 || dst.AIFlavorRuleItems[0].Text != "少用比喻" {
		t.Fatalf("AIFlavorRuleItems did not round-trip: %+v", dst.AIFlavorRuleItems)
	}

	// Empty lists in an incoming archive must not wipe existing local items.
	emptyLists := json.RawMessage(`{"globalPresetItems":[],"aiFlavorRuleItems":[]}`)
	if err := ApplyBackupSettings(&dst, emptyLists); err != nil {
		t.Fatalf("ApplyBackupSettings empty lists: %v", err)
	}
	if len(dst.GlobalPresetItems) != 1 || len(dst.AIFlavorRuleItems) != 2 {
		t.Fatalf("empty archive lists overwrote local items: presets=%+v rules=%+v", dst.GlobalPresetItems, dst.AIFlavorRuleItems)
	}
}
