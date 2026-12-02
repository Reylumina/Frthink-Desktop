package narrative

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestGrepManuscriptCausalLimitAndRegex(t *testing.T) {
	pages := []string{"某人走到桥边。\n雨很大。", "某人离开某门。"}
	limit := 9
	matches := GrepManuscript(pages, "某人", 1, false, &limit, 8, 32000)
	if len(matches) != 1 || matches[0].PageIndex != 0 || matches[0].LineNumber != 1 {
		t.Fatalf("matches = %+v", matches)
	}
	regexMatches := GrepManuscript(pages, `离开.*门`, 0, true, nil, 8, 32000)
	if len(regexMatches) != 1 || regexMatches[0].PageIndex != 1 {
		t.Fatalf("regex = %+v", regexMatches)
	}
}

func TestReadEntityToolByAliasAndSection(t *testing.T) {
	state := NewMaterializedState("c1")
	page := NewEntityPage("c1", EntityCharacter, "某人")
	page.Aliases = []string{"小昭"}
	page.VoiceProfile = "低沉"
	page.HardBoundaries = []string{"不杀人"}
	state.EntityPages["c1"] = page
	state.ActiveFacts["c1\x1flocation"] = WorldFactEvent{
		ID: "f1", EntityID: "c1", Attribute: "location", Value: "某门",
	}
	context := NarrativeToolContext{State: state}
	execution := ExecuteReadTool(models.LLMToolCall{
		ID: "call1", FunctionName: ReadEntityPageToolName, Arguments: `{"entity_id":"小昭","section":"声音档案"}`,
	}, context)
	if !strings.Contains(execution.Output, "低沉") || strings.Contains(execution.Output, "当前事实") {
		t.Fatalf("execution = %+v", execution)
	}
	full := ExecuteReadTool(models.LLMToolCall{
		ID: "call2", FunctionName: ReadEntityPageToolName, Arguments: `{"entity_id":"c1"}`,
	}, context)
	if !strings.Contains(full.Output, "某门") || !strings.Contains(full.Output, "不杀人") {
		t.Fatalf("full = %+v", full)
	}
}

func TestReadToolsDefinitionsAndRestore(t *testing.T) {
	if len(NarrativeReadToolDefinitions) != 3 || !SupportsNativeReadTools(&models.ProviderSetting{Kind: models.ProviderAnthropic}) {
		t.Fatal("definitions or support mismatch")
	}
	if SupportsNativeReadTools(&models.ProviderSetting{Kind: models.ProviderOpenCodeGo}) {
		t.Fatal("OpenCode should not advertise native tools")
	}
	execution := ExecuteReadTool(models.LLMToolCall{
		ID: "call1", FunctionName: RestoreTurnToolName, Arguments: `{"step_range":"0-1"}`,
	}, NarrativeToolContext{LosslessHistory: []models.LLMMessage{
		models.UserMessage("甲"), models.AssistantMessage(strings.Repeat("乙", 500)),
	}})
	if !strings.Contains(execution.Output, "步骤 #0") || len([]rune(execution.Output)) > 1900 {
		t.Fatalf("output len=%d %q", len([]rune(execution.Output)), execution.Output)
	}
}
