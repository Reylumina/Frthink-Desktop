package workflow

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

func TestPendingUserMessagesAndMarkEvaluated(t *testing.T) {
	u1 := models.NewChatMessage(models.RoleUser, "要求一")
	u2 := models.NewChatMessage(models.RoleUser, "要求二")
	u3 := models.NewChatMessage(models.RoleUser, "   ")
	a1 := models.NewChatMessage(models.RoleAssistant, "回复")
	messages := []models.ChatMessage{u1, a1, u3, u2}

	pending := PendingUserMessages(messages, []string{u1.ID}, 12)
	if len(pending) != 1 || pending[0].ID != u2.ID {
		t.Fatalf("pending = %+v", pending)
	}

	var world models.WorldBook
	MarkEvaluatedSummaryKeys(&world, []string{"user:msg-42:abcdef", "m1:abc", "m1:abc"})
	if len(world.SummarySourceMessageKeys) != 2 {
		t.Fatalf("SummarySourceMessageKeys = %+v", world.SummarySourceMessageKeys)
	}
	if len(world.SummarizedMessageIDs) != 2 || world.SummarizedMessageIDs[0] != "msg-42" || world.SummarizedMessageIDs[1] != "m1:abc" {
		t.Fatalf("SummarizedMessageIDs = %+v", world.SummarizedMessageIDs)
	}
}

func TestBuildLongTermRulesRequestAndAutoSummarize(t *testing.T) {
	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.Model = "test-model"
	provider.MaxTokens = 0

	settings := models.AppSettings{}
	settings.Providers = []models.ProviderSetting{provider}
	settings.ActiveProviderID = provider.ID
	settings.InputBudgetTokens = 12000
	settings.ConversationSummaryThresholdPercent = 80

	req, status := BuildLongTermRulesRequest(settings, provider, "旧规则", []string{"不要写天气"})
	if status != "" {
		t.Fatalf("unexpected status: %q", status)
	}
	if req.Stream || !req.FailOnLength || req.MaxTokens != MinCompletionTokens {
		t.Fatalf("unexpected request: stream=%v failOnLen=%v maxTokens=%d", req.Stream, req.FailOnLength, req.MaxTokens)
	}

	msgs := []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "简短"),
		models.NewChatMessage(models.RoleAssistant, strings.Repeat("好", 50)),
	}
	if ShouldAutoSummarize(settings, provider, msgs) {
		t.Fatal("disabled auto summary should return false")
	}
	settings.AutoConversationSummary = true
	if ShouldAutoSummarize(settings, provider, msgs) {
		t.Fatal("short conversation should not trigger auto summary")
	}
	msgs[1].SetContent(strings.Repeat("嗯", 10000))
	if !ShouldAutoSummarize(settings, provider, msgs) {
		t.Fatal("long conversation should trigger auto summary")
	}
}

func TestApplyLongTermRulesText(t *testing.T) {
	var world models.WorldBook

	status, changed, markSaved := ApplyLongTermRulesText(&world, "   ", []string{"m1:a"}, 1)
	if status != "长期规则更新返回了空响应。" || changed || markSaved {
		t.Fatalf("empty = (%q, %v, %v)", status, changed, markSaved)
	}

	status, changed, markSaved = ApplyLongTermRulesText(&world, prompts.NoAdditionsMarker, []string{"m1:a"}, 2)
	if status != "长期规则没有变化。" || changed || !markSaved {
		t.Fatalf("no additions = (%q, %v, %v)", status, changed, markSaved)
	}
	if len(world.SummarizedMessageIDs) != 1 || world.SummarizedMessageIDs[0] != "m1:a" {
		t.Fatalf("expected m1:a marked evaluated: %+v", world.SummarizedMessageIDs)
	}

	status, changed, markSaved = ApplyLongTermRulesText(&world, "1. 少用副词。", []string{"m2:b"}, 3)
	if status != "长期规则已更新。" || !changed || !markSaved {
		t.Fatalf("update = (%q, %v, %v)", status, changed, markSaved)
	}
	if world.LongTermRules != "1. 少用副词。" {
		t.Fatalf("LongTermRules = %q", world.LongTermRules)
	}

	status, changed, markSaved = ApplyLongTermRulesText(&world, prompts.MarkerNoLongTermRules, []string{"m3:c"}, 4)
	if status != "长期规则已更新。" || !changed || !markSaved || world.LongTermRules != "" {
		t.Fatalf("clear = (%q, %v, %v, %q)", status, changed, markSaved, world.LongTermRules)
	}
}
