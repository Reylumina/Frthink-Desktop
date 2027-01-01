package app

import (
	"testing"

	"frthink/internal/core/models"
)

func TestBaselineNewSettingsMigratesLegacyCollections(t *testing.T) {
	custom := models.AgentProfile{
		ID:        "custom-agent",
		Name:      "自定义 Agent",
		ModelRole: "写作模型",
		Enabled:   true,
	}
	settings := newSettings(models.AppSettings{
		Agents:        []models.AgentProfile{custom},
		GlobalPreset:  "旧版全局预设",
		AIFlavorRules: "第一条规则\n第二条规则\n第一条规则",
	})

	if agents := settings.agents.Peek(); len(agents) != 1 || agents[0].ID != custom.ID {
		t.Fatalf("agents = %+v, want custom agent", agents)
	}
	presets := settings.globalPresets.Peek()
	if len(presets) != 1 || presets[0].Content != "旧版全局预设" {
		t.Fatalf("global presets = %+v, want migrated legacy preset", presets)
	}
	rules := settings.aiFlavorRules.Peek()
	if len(rules) != 2 || rules[0].Text != "第一条规则" || rules[1].Text != "第二条规则" {
		t.Fatalf("AI flavor rules = %+v, want two deduplicated legacy rules", rules)
	}
}
