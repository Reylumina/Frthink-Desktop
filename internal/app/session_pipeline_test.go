package app

import (
	"errors"
	"testing"
	"time"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

func TestFinishStreamRecordsGlobalCacheMetrics(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("缓存统计")
	s := a.session
	reply := models.NewChatMessage(models.RoleAssistant, "正文回复。")
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "继续写"),
		reply,
	}
	s.Streaming = true
	s.StreamingMessageID = reply.ID
	s.generation = generationStats{
		Started:         time.Now().Add(-200 * time.Millisecond),
		PromptTokens:    1000,
		CacheReadTokens: 700,
	}

	s.finishStream(a, reply.ID, "test-model")

	if a.settings.GlobalPromptCacheHitTokens != 700 {
		t.Fatalf("GlobalPromptCacheHitTokens = %d, want 700", a.settings.GlobalPromptCacheHitTokens)
	}
	if a.settings.GlobalPromptCacheMissTokens != 300 {
		t.Fatalf("GlobalPromptCacheMissTokens = %d, want 300", a.settings.GlobalPromptCacheMissTokens)
	}
	if a.settings.GlobalCacheMetricsRequests != 1 {
		t.Fatalf("GlobalCacheMetricsRequests = %d, want 1", a.settings.GlobalCacheMetricsRequests)
	}
}

func TestFailStreamMarksAgentTaskFailed(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("失败状态")
	s := a.session
	reply := models.NewChatMessage(models.RoleAssistant, "")
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "写一段"),
		reply,
	}
	s.Streaming = true
	s.StreamingMessageID = reply.ID
	s.AgentTask = models.AgentTaskUi{
		Visible:  true,
		Status:   "running",
		Phase:    "流式生成中",
		CanPause: true,
	}

	s.failStream(a, reply.ID, errors.New("boom"))

	if s.AgentTask.Status != "failed" {
		t.Fatalf("AgentTask.Status = %q, want failed", s.AgentTask.Status)
	}
	if s.AgentTask.CanPause {
		t.Fatalf("AgentTask.CanPause = true, want false")
	}
}

func TestStopDuringRegeneratePreservesPriorVariant(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("重生成停笔")
	s := a.session
	reply := models.NewChatMessage(models.RoleAssistant, "第一版回复")
	reply.Variants = append(reply.Variants, "")
	reply.SelectedVariant = 1
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "写一段"),
		reply,
	}
	s.Streaming = true
	s.StreamingMessageID = reply.ID

	s.Stop(a)

	if len(s.Payload.Messages) != 2 {
		t.Fatalf("messages = %d, want 2 (prior variant preserved)", len(s.Payload.Messages))
	}
	got := s.Payload.Messages[1]
	if len(got.Variants) != 1 || got.Content() != "第一版回复" || got.SelectedVariant != 0 {
		t.Fatalf("prior variant corrupted: variants=%v selected=%d", got.Variants, got.SelectedVariant)
	}
}

func TestTrimHistoryToBudgetZeroReturnsLastMessage(t *testing.T) {
	msgs := []models.LLMMessage{
		models.UserMessage("第一条"),
		models.AssistantMessage("第二条"),
		models.UserMessage("最后一条"),
	}
	trimmed := trimHistoryToBudget(msgs, 0)
	if len(trimmed) != 1 || trimmed[0].Content != "最后一条" {
		t.Fatalf("trimHistoryToBudget(budget=0) = %+v, want only last message", trimmed)
	}
	_ = llm.Estimate("ok")
}

func TestFullBackupStripsPCCoreTokenAndPreservesLocalBind(t *testing.T) {
	a := newTestApp(t)
	a.settings.CoreServerEnabled = true
	a.settings.CoreServerPort = 9099
	a.settings.CoreBindMode = "lan"
	a.settings.CoreDeviceToken = "super-secret-device-token-1234"

	exported := a.backupSettingsObject()
	for _, key := range []string{"coreDeviceToken", "coreServerEnabled", "coreServerPort", "coreBindMode"} {
		if _, exists := exported[key]; exists {
			t.Fatalf("backupSettingsObject leaked %q", key)
		}
	}

	local := map[string]any{
		"coreDeviceToken":      "local-token-keep-me",
		"coreServerEnabled":    true,
		"coreServerPort":       9099,
		"coreBindMode":         "lan",
		"requireAgentApproval": false,
		"skills":               []any{map[string]any{"id": "s1"}},
	}
	archived := map[string]any{
		"coreDeviceToken":   "remote-token-overwrite",
		"coreServerEnabled": false,
		"coreServerPort":    7000,
		"coreBindMode":      "loopback",
		"requireApproval":   true,
		"skills":            []any{},
	}
	mergeArchivedKeys(archived, local)

	if local["coreDeviceToken"] != "local-token-keep-me" || local["coreBindMode"] != "lan" {
		t.Fatalf("local PC Core config overwritten: %+v", local)
	}
	if local["requireAgentApproval"] != true {
		t.Fatalf("requireApproval not migrated to requireAgentApproval: %+v", local["requireAgentApproval"])
	}
	if skills, ok := local["skills"].([]any); !ok || len(skills) != 1 {
		t.Fatalf("empty archived skills overwrote local skills: %+v", local["skills"])
	}
}
