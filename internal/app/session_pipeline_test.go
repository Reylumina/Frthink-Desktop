package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	frarchive "frthink/internal/core/archive"
	"frthink/internal/core/backup"
	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/engine/runtime"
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
		Reported:        true,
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

// An estimate is not a provider report and must not move the advertised cache
// hit rate.
func TestFinishStreamSkipsGlobalCacheMetricsForEstimates(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("估算统计")
	s := a.session
	reply := models.NewChatMessage(models.RoleAssistant, "正文回复。")
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "继续写"),
		reply,
	}
	s.Streaming = true
	s.StreamingMessageID = reply.ID
	s.generation = generationStats{
		Started:      time.Now().Add(-200 * time.Millisecond),
		PromptTokens: 1000,
	}

	s.finishStream(a, reply.ID, "test-model")

	if a.settings.GlobalPromptCacheMissTokens != 0 || a.settings.GlobalCacheMetricsRequests != 0 {
		t.Fatalf("estimated usage entered the cache rate: miss=%d requests=%d",
			a.settings.GlobalPromptCacheMissTokens, a.settings.GlobalCacheMetricsRequests)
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
	s.AgentTask = models.AgentTaskUI{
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
	if n := len(s.AgentTask.Events); n == 0 || s.AgentTask.Events[n-1].Status != "failed" {
		t.Fatalf("AgentTask.Events = %+v", s.AgentTask.Events)
	}
}

func TestRecordAgentTaskEventDeduplicatesAndCaps(t *testing.T) {
	s := &Session{}
	s.AgentTask.Visible = true
	s.recordAgentTaskEvent("running", "准备上下文")
	s.recordAgentTaskEvent("running", "准备上下文")
	if len(s.AgentTask.Events) != 1 || s.AgentTask.Events[0].TaskID == "" {
		t.Fatalf("events = %+v", s.AgentTask.Events)
	}
	for i := range maxAgentTaskEvents + 5 {
		s.recordAgentTaskEvent("running", fmt.Sprintf("step-%d", i))
	}
	if len(s.AgentTask.Events) != maxAgentTaskEvents {
		t.Fatalf("events = %d, want %d", len(s.AgentTask.Events), maxAgentTaskEvents)
	}
	last := s.AgentTask.Events[len(s.AgentTask.Events)-1]
	if last.Seq != s.AgentTask.EventSeq || last.Summary != "step-28" {
		t.Fatalf("last event = %+v seq=%d", last, s.AgentTask.EventSeq)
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
	trimmed, _, _ := runtime.PruneHistory(msgs, 0)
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

	exported := backup.SettingsObject(models.CloneAppSettings(a.settings))
	for _, key := range []string{"coreDeviceToken", "coreServerEnabled", "coreServerPort", "coreBindMode"} {
		if _, exists := exported[key]; exists {
			t.Fatalf("backupSettingsObject leaked %q", key)
		}
	}

	local := map[string]json.RawMessage{
		"coreDeviceToken":      json.RawMessage(`"local-token-keep-me"`),
		"coreServerEnabled":    json.RawMessage(`true`),
		"coreServerPort":       json.RawMessage(`9099`),
		"coreBindMode":         json.RawMessage(`"lan"`),
		"requireAgentApproval": json.RawMessage(`false`),
		"skills":               json.RawMessage(`[{"id":"s1"}]`),
	}
	archived := map[string]json.RawMessage{
		"coreDeviceToken":   json.RawMessage(`"remote-token-overwrite"`),
		"coreServerEnabled": json.RawMessage(`false`),
		"coreServerPort":    json.RawMessage(`7000`),
		"coreBindMode":      json.RawMessage(`"loopback"`),
		"requireApproval":   json.RawMessage(`true`),
		"skills":            json.RawMessage(`[]`),
	}
	frarchive.MergeArchivedKeys(archived, local)

	if string(local["coreDeviceToken"]) != `"local-token-keep-me"` || string(local["coreBindMode"]) != `"lan"` {
		t.Fatalf("local PC Core config overwritten: %+v", local)
	}
	if string(local["requireAgentApproval"]) != `true` {
		t.Fatalf("requireApproval not migrated to requireAgentApproval: %s", local["requireAgentApproval"])
	}
	var skills []map[string]any
	if err := json.Unmarshal(local["skills"], &skills); err != nil || len(skills) != 1 {
		t.Fatalf("empty archived skills overwrote local skills: %s", local["skills"])
	}
}
