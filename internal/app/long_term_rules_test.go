package app

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/workflow"
)

func rulesTestProvider(server *httptest.Server) models.ProviderSetting {
	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.BaseURL = server.URL
	provider.Model = "test-model"
	provider.MaxTokens = 256
	return provider
}

func TestPendingUserMessagesSkipsCoveredTurns(t *testing.T) {
	first := models.NewChatMessage(models.RoleUser, "第一条要求")
	second := models.NewChatMessage(models.RoleUser, "第二条要求")
	empty := models.NewChatMessage(models.RoleUser, "   ")
	reply := models.NewChatMessage(models.RoleAssistant, "回复")
	messages := []models.ChatMessage{first, reply, empty, second}

	pending := workflow.PendingUserMessages(messages, []string{first.ID}, 12)
	if len(pending) != 1 || pending[0].ID != second.ID {
		t.Fatalf("pending = %+v", pending)
	}
	limited := workflow.PendingUserMessages(messages, nil, 1)
	if len(limited) != 1 || limited[0].ID != second.ID {
		t.Fatalf("limited = %+v", limited)
	}
}

func TestLongTermRulesUpdateAppliesTheModelAnswer(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "长期写作规则日志") || !strings.Contains(string(body), "不要写天气") {
			t.Errorf("request body = %s", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"1. 少用副词。\n2. 环境描写不超过两句。"},"finish_reason":"stop"}]}`)
	}))
	t.Cleanup(server.Close)

	a := newTestApp(t)
	a.NewProject("长期规则")
	s := a.session
	provider := rulesTestProvider(server)
	a.settings.Providers = []models.ProviderSetting{provider}
	a.settings.ActiveProviderID = provider.ID
	a.providerCtrl.apiKeys[provider.ID] = "test-key"
	user := models.NewChatMessage(models.RoleUser, "以后每章开头不要写天气。")
	s.Payload.Messages = append(s.Payload.Messages, user, models.NewChatMessage(models.RoleAssistant, "记下了。"))

	a.rules.startUpdate(s, nil, false)
	waitFor(t, "the long-term rules update", func() bool { return a.rules.status == "长期规则已更新。" })
	if !strings.Contains(s.Payload.World.LongTermRules, "少用副词") {
		t.Fatalf("rules = %q", s.Payload.World.LongTermRules)
	}
	if len(s.Payload.World.SummarizedMessageIDs) != 1 || s.Payload.World.SummarizedMessageIDs[0] != user.ID {
		t.Fatalf("summarized = %+v", s.Payload.World.SummarizedMessageIDs)
	}
	if requests.Load() != 1 {
		t.Fatalf("requests = %d", requests.Load())
	}

	a.rules.startUpdate(s, nil, false)
	if requests.Load() != 1 {
		t.Fatalf("an already covered conversation sent another request: %d", requests.Load())
	}
	if !strings.Contains(a.rules.status, "没有新的用户消息") {
		t.Fatalf("status = %q", a.rules.status)
	}
}

func TestAutoSummaryWaitsForTheConfiguredShare(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"1. 保持短句。"},"finish_reason":"stop"}]}`)
	}))
	t.Cleanup(server.Close)

	a := newTestApp(t)
	a.NewProject("对话总结")
	s := a.session
	provider := rulesTestProvider(server)
	a.settings.Providers = []models.ProviderSetting{provider}
	a.settings.ActiveProviderID = provider.ID
	a.providerCtrl.apiKeys[provider.ID] = "test-key"
	a.settings.InputBudgetTokens = 12000
	a.settings.ConversationSummaryThresholdPercent = 80
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "把对白写得更克制。"),
		models.NewChatMessage(models.RoleAssistant, strings.Repeat("好", 100)),
	}

	a.rules.maybeAutoSummarize(s)
	if requests.Load() != 0 || a.rules.task.Active() {
		t.Fatal("a disabled summary ran")
	}
	a.settings.AutoConversationSummary = true
	a.rules.maybeAutoSummarize(s)
	if requests.Load() != 0 || a.rules.task.Active() {
		t.Fatal("a short conversation triggered the summary")
	}

	s.Payload.Messages[1].SetContent(strings.Repeat("嗯", 10000))
	a.rules.maybeAutoSummarize(s)
	waitFor(t, "the automatic summary", func() bool { return a.rules.status == "长期规则已更新。" })
	if requests.Load() != 1 {
		t.Fatalf("requests = %d", requests.Load())
	}
	if s.Payload.World.LongTermRules != "1. 保持短句。" {
		t.Fatalf("rules = %q", s.Payload.World.LongTermRules)
	}
}
