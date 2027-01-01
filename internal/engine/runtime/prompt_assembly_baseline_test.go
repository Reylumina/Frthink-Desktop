package runtime

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
	"frthink/internal/engine/workspace"
)

func TestBaselineAssembleChatPrompt(t *testing.T) {
	t.Run("zero inputs", checkAssemblePromptZero)
	t.Run("assembles configured prompt once", checkAssemblePromptConfigured)
	t.Run("excludes assistant history", checkAssemblePromptExcludesAssistant)
	t.Run("agent mode prepends system prompt", checkAssemblePromptAgentMode)
	t.Run("budget prunes older history", checkAssemblePromptBudget)
	t.Run("injects writing plan into latest user turn", checkAssemblePromptWritingPlan)
	t.Run("reports missing workspace for paged body", checkAssemblePromptMissingWorkspace)
}

func checkAssemblePromptZero(t *testing.T) {
	out := AssembleChatPrompt(PromptInputs{})
	if out.BodyLoadErr != nil || !out.AnchorHashSet || len(out.Messages) == 0 {
		t.Fatalf("AssembleChatPrompt(zero) = %+v", out)
	}
}

func checkAssemblePromptConfigured(t *testing.T) {
	out := AssembleChatPrompt(baselinePromptInputs())
	if out.BodyLoadErr != nil || !out.AnchorHashSet || out.AnchorHash != "" || out.OmittedHistory != 0 {
		t.Fatalf("assembled metadata = %+v", out)
	}
	if out.POVResolution.Kind != prompts.POVResolved || out.POVResolution.Character == nil ||
		out.POVResolution.Character.Name != "林舟" {
		t.Fatalf("POV resolution = %+v", out.POVResolution)
	}
	if len(out.SourceIDs) == 0 {
		t.Fatal("assembled prompt missing source IDs")
	}
	if !strings.Contains(renderedPrompt(out.Messages), "旧雨落在青石板上。") {
		t.Fatal("rendered prompt missing manuscript body")
	}
}

func checkAssemblePromptExcludesAssistant(t *testing.T) {
	in := baselinePromptInputs()
	in.Settings.ExcludeAssistantChatHistory = true
	out := AssembleChatPrompt(in)
	rendered := renderedPrompt(out.Messages)
	if strings.Contains(rendered, "旧回复内容") || !strings.Contains(rendered, "继续下一段") {
		t.Fatalf("history filtering mismatch: %q", rendered)
	}
}

func checkAssemblePromptAgentMode(t *testing.T) {
	in := baselinePromptInputs()
	in.AgentMode = true
	in.Agent = models.AgentProfile{ID: "agent-1", Name: "编辑", SystemPrompt: "只输出可执行的修改建议。", Enabled: true}
	out := AssembleChatPrompt(in)
	if len(out.Messages) == 0 || out.Messages[0].Role != "system" ||
		!strings.Contains(out.Messages[0].Content, "只输出可执行的修改建议。") {
		t.Fatalf("agent system message = %+v", out.Messages)
	}
}

func checkAssemblePromptBudget(t *testing.T) {
	in := baselinePromptInputs()
	in.Budget.EffectiveInputBudget = 1
	out := AssembleChatPrompt(in)
	rendered := renderedPrompt(out.Messages)
	if out.OmittedHistory == 0 || !strings.Contains(rendered, "继续下一段") {
		t.Fatalf("budgeted history omitted=%d rendered=%q", out.OmittedHistory, rendered)
	}
	if out.EstimatedTokens == 0 {
		t.Fatal("budgeted assembly did not estimate tokens")
	}
}

func checkAssemblePromptWritingPlan(t *testing.T) {
	in := baselinePromptInputs()
	in.WritingPlan = &models.WritingPlan{
		ID:      "plan-1",
		Title:   "雨夜计划",
		Goal:    "保持悬念",
		Enabled: true,
		Stages: []models.WritingPlanStage{
			{ID: "stage-1", Title: "开端", Outline: "雨夜来客", WordSharePercent: 100},
		},
	}
	out := AssembleChatPrompt(in)
	if out.POVResolution.Kind != prompts.POVResolved {
		t.Fatalf("writing plan changed POV resolution: %+v", out.POVResolution)
	}
	rendered := renderedPrompt(out.Messages)
	if !strings.Contains(rendered, "雨夜计划") && !strings.Contains(rendered, "保持悬念") {
		t.Fatalf("writing plan not injected: %q", rendered)
	}
}

func checkAssemblePromptMissingWorkspace(t *testing.T) {
	in := baselinePromptInputs()
	in.BodyPromptSendWhole = true
	in.Window = &workspace.BodyWindow{}
	in.SourceWS = nil
	out := AssembleChatPrompt(in)
	if out.BodyLoadErr == nil {
		t.Fatal("expected paged body error without workspace")
	}
}

func baselinePromptInputs() PromptInputs {
	enabled := true
	return PromptInputs{
		ProjectID:           "proj-1",
		AssistantSupplement: "补充约束",
		EnabledUniverseIDs:  nil,
		World: models.WorldBook{
			Setting:       "边城",
			CurrentState:  "雨夜",
			StyleTemplate: "冷峻短句",
			PlotOutline:   "旧桥相会",
			Characters: []models.CharacterCard{
				{ID: "c1", Name: "林舟", Voice: "低沉", Enabled: &enabled},
			},
			WorldbookEntries: []models.WorldbookEntry{
				{ID: "wb1", Title: "渡口", Body: "渡口只在子时开船。", Enabled: true},
			},
			LongTermRules: "保持第三人称。",
		},
		Settings: models.AppSettings{
			GlobalPreset:  "全局克制",
			AIFlavorRules: "避免陈词滥调",
			Skills: []models.Skill{
				{ID: "s1", Name: "克制", Content: "少用形容词。", Enabled: true},
			},
			WorldBuildInstruction: "只记录正文证据。",
		},
		History: []models.ChatMessage{
			baselineChatMessage("m1", models.RoleUser, "以林舟的视角写"),
			baselineChatMessage("m2", models.RoleAssistant, "旧回复内容"),
			baselineChatMessage("m3", models.RoleUser, "以林舟的视角继续下一段"),
		},
		BodyText: "旧雨落在青石板上。",
		LocalSources: []models.LocalSourceDocument{
			{ID: "src1", Name: "设定集", Content: "城门亥时关闭。", EnabledForPrompt: true},
		},
		Budget: Budget{EffectiveInputBudget: 4000},
	}
}

func baselineChatMessage(id string, role models.ChatRole, content string) models.ChatMessage {
	return models.ChatMessage{
		ID:              id,
		Role:            role,
		Variants:        []string{content},
		SelectedVariant: 0,
	}
}

func renderedPrompt(messages []models.LLMMessage) string {
	var builder strings.Builder
	for _, message := range messages {
		builder.WriteString(message.Content)
		builder.WriteByte('\n')
	}
	return builder.String()
}
