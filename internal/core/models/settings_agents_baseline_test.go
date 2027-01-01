package models_test

import (
	"slices"
	"testing"

	"frthink/internal/core/models"
)

func TestAppSettingsNormalizeAgentDefaults(t *testing.T) {
	custom := models.AgentProfile{
		ID:        "custom-agent",
		Name:      "自定义 Agent",
		ModelRole: "写作模型",
		Enabled:   true,
	}
	tests := []struct {
		name  string
		input []models.AgentProfile
		want  []models.AgentProfile
	}{
		{name: "nil uses defaults", want: models.DefaultAgentProfiles()},
		{name: "empty uses defaults", input: []models.AgentProfile{}, want: models.DefaultAgentProfiles()},
		{name: "custom preserved", input: []models.AgentProfile{custom}, want: []models.AgentProfile{custom}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			settings := models.AppSettings{Agents: testCase.input}
			settings.Normalize()
			if !slices.Equal(settings.Agents, testCase.want) {
				t.Fatalf("Agents = %+v, want %+v", settings.Agents, testCase.want)
			}
		})
	}
}
