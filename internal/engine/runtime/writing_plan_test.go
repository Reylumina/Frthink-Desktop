package runtime

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/workflow"
)

func TestAssembleChatPromptWritingPlanInjection(t *testing.T) {
	plan := &models.WritingPlan{
		ID:               "plan-1",
		Title:            "第一章大纲",
		Goal:             "完成雨夜遭遇",
		TotalTargetWords: 6000,
		ActiveStageIndex: 1,
		Enabled:          true,
		Stages: []models.WritingPlanStage{
			{ID: "s1", Title: "开端", Outline: "铺陈雨夜", WordSharePercent: 25, Status: models.WritingPlanStageDone},
			{ID: "s2", Title: "冲突", Outline: "正面交锋停在拔刀瞬间", WordSharePercent: 50, Status: models.WritingPlanStageActive},
			{ID: "s3", Title: "收束", Outline: "抽身离去", WordSharePercent: 25, Status: models.WritingPlanStagePending},
		},
	}

	assembled := AssembleChatPrompt(PromptInputs{
		BodyText:    "雨越下越大。",
		WritingPlan: plan,
		History:     []models.ChatMessage{models.NewChatMessage(models.RoleUser, "继续写")},
	})
	if slices.Contains(assembled.SourceIDs, "task:writing-plan") {
		t.Fatalf("task:writing-plan should be injected into user message, not system SourceIDs: %v", assembled.SourceIDs)
	}
	if len(assembled.Messages) == 0 || assembled.Messages[len(assembled.Messages)-1].Role != "user" {
		t.Fatalf("expected final message to be user, got %#v", assembled.Messages)
	}
	if strings.Contains(assembled.Messages[0].Content, "【写作计划硬约束】") {
		t.Fatalf("writing plan leaked into system message: %s", assembled.Messages[0].Content)
	}
	lastUser := assembled.Messages[len(assembled.Messages)-1].Content
	if !strings.HasPrefix(lastUser, "继续写\n\n【写作计划硬约束】") {
		t.Fatalf("expected plan appended with \\n\\n to current user message, got: %q", lastUser)
	}
	for _, want := range []string{
		"【写作计划硬约束】第一章大纲 · 全章约 6000 字",
		"全章目标：完成雨夜遭遇",
		"1. [已完成] 开端",
		"2. [当前] 冲突",
		"3. [待写] 收束",
		"本轮唯一写作目标：第 2/3 阶段 · 冲突 · 目标约 3000 字",
		"正面交锋停在拔刀瞬间",
	} {
		if !strings.Contains(lastUser, want) {
			t.Fatalf("user message missing %q", want)
		}
	}

	// Disabled plan must not be injected.
	disabled := models.ClonePlan(plan)
	disabled.Enabled = false
	outDisabled := AssembleChatPrompt(PromptInputs{
		BodyText:    "雨越下越大。",
		WritingPlan: disabled,
		History:     []models.ChatMessage{models.NewChatMessage(models.RoleUser, "继续写")},
	})
	if strings.Contains(joinMessageContents(outDisabled.Messages), "【写作计划硬约束】") {
		t.Fatalf("disabled plan must not inject writing plan")
	}

	// Completed plan must not be injected.
	completed := models.ClonePlan(plan)
	completed.SetActiveStage(len(completed.Stages))
	outCompleted := AssembleChatPrompt(PromptInputs{
		BodyText:    "雨越下越大。",
		WritingPlan: completed,
		History:     []models.ChatMessage{models.NewChatMessage(models.RoleUser, "继续写")},
	})
	if strings.Contains(joinMessageContents(outCompleted.Messages), "【写作计划硬约束】") {
		t.Fatalf("completed plan must not inject writing plan")
	}
}

func TestProviderRuntimeGenerateAndPatchWritingPlan(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"title\":\"测试计划\",\"goal\":\"推进冲突\",\"stages\":[{\"title\":\"起\",\"outline\":\"开端\",\"wordSharePercent\":40},{\"title\":\"合\",\"outline\":\"收尾\",\"wordSharePercent\":60}]}"}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"title\":\"测试计划\",\"goal\":\"推进冲突\",\"stages\":[{\"number\":1,\"title\":\"起\",\"outline\":\"开端微调\",\"wordSharePercent\":35},{\"number\":2,\"title\":\"合\",\"outline\":\"收尾反转\",\"wordSharePercent\":65}]}"}}]}`))
	}))
	defer srv.Close()

	rt := NewProviderRuntime(nil)
	provider := models.ProviderSetting{
		ID:      "p1",
		BaseURL: srv.URL,
		Model:   "test-model",
	}
	settings := models.AppSettings{}

	plan, err := rt.GenerateWritingPlan(t.Context(), settings, provider, "sk-test", workflowInputForTest())
	if err != nil {
		t.Fatalf("GenerateWritingPlan: %v", err)
	}
	if plan.Title != "测试计划" || plan.TotalTargetWords != 5000 || len(plan.Stages) != 2 {
		t.Fatalf("unexpected generated plan: %+v", plan)
	}

	patched, err := rt.PatchWritingPlan(t.Context(), settings, provider, "sk-test", workflowInputForTest(), plan, "第二阶段改成反转")
	if err != nil {
		t.Fatalf("PatchWritingPlan: %v", err)
	}
	if patched.ID != plan.ID || patched.Stages[1].Outline != "收尾反转" {
		t.Fatalf("unexpected patched plan: %+v", patched)
	}
}

func workflowInputForTest() workflow.WritingPlanInput {
	return workflow.WritingPlanInput{
		Goal:             "推进冲突",
		TotalTargetWords: 5000,
		Manuscript:       "正文末尾",
	}
}

func joinMessageContents(msgs []models.LLMMessage) string {
	var b strings.Builder
	for _, m := range msgs {
		b.WriteString(m.Content)
		b.WriteByte('\n')
	}
	return b.String()
}
