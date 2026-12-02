package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

func TestAdoptedProseExtractsOnlyWhenTheSwitchIsOn(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"facts\":[{\"entity_id\":\"e1\",\"attribute\":\"location\",\"value\":\"门廊\",\"quote\":\"雨\"}],\"scene_transition\":{\"shifted\":true,\"previous_layer\":\"canon_closed\",\"time_anchor\":\"次日\",\"neutral_bridge\":\"他离开了某城。\"}}"},"finish_reason":"stop"}]}`)
	}))
	t.Cleanup(server.Close)

	a := newTestApp(t)
	a.NewProject("采纳补记")
	s := a.session
	provider := rulesTestProvider(server)
	a.settings.Providers = []models.ProviderSetting{provider}
	a.settings.ActiveProviderID = provider.ID
	a.apiKeys[provider.ID] = "test-key"
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "接着写"),
		models.NewChatMessage(models.RoleAssistant, "采纳的正文"),
	}
	source := s.Payload.Messages[1].ID

	a.settings.SleepTimeStateSync = false
	short := models.BodyAppendReceipt{Text: strings.Repeat("雨", 60), Location: 100}
	s.commitInsertNarrative(a, &short, source)
	if a.commitExtracting || requests.Load() != 0 {
		t.Fatal("the disabled switch extracted the passage")
	}

	a.settings.SleepTimeStateSync = true
	long := models.BodyAppendReceipt{Text: strings.Repeat("雨", 60), Location: 640}
	s.commitInsertNarrative(a, &long, source)
	if !a.commitExtracting {
		t.Fatal("the enabled switch did not start the extraction")
	}
	waitFor(t, "the adoption extraction", func() bool {
		return strings.HasPrefix(a.commitExtractStatus, "采纳补记") ||
			strings.HasPrefix(a.commitExtractStatus, "补记失败")
	})
	if requests.Load() != 1 {
		t.Fatalf("requests = %d", requests.Load())
	}
	if !strings.HasPrefix(a.commitExtractStatus, "采纳补记") {
		t.Fatalf("status = %q", a.commitExtractStatus)
	}
	if s.Payload.SceneBoundaryOffset == nil || *s.Payload.SceneBoundaryOffset != 640 {
		t.Fatalf("boundary = %v", s.Payload.SceneBoundaryOffset)
	}
	if s.Payload.Messages[0].ContextMode != models.MessageContextSummaryOnly ||
		s.Payload.Messages[0].PrunedSummary != "[次日] 他离开了某城。" {
		t.Fatalf("bridge = %+v", s.Payload.Messages[0])
	}
}

func TestSceneBoundaryMovesOnlyForwardOnAnExplicitBreak(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("换场")
	s := a.session
	a.autoSetSceneBoundaryOnInsert(s, "第一章 归途\n雨停了。", 120)
	if s.Payload.SceneBoundaryOffset == nil || *s.Payload.SceneBoundaryOffset != 120 {
		t.Fatalf("boundary = %v", s.Payload.SceneBoundaryOffset)
	}
	a.autoSetSceneBoundaryOnInsert(s, "第二章 灯\n她推门。", 80)
	if *s.Payload.SceneBoundaryOffset != 120 {
		t.Fatalf("a chapter before the boundary moved it back to %d", *s.Payload.SceneBoundaryOffset)
	}
	a.autoSetSceneBoundaryOnInsert(s, "她推门进来，雨声灌满了屋子。", 200)
	if *s.Payload.SceneBoundaryOffset != 120 {
		t.Fatalf("prose without a break moved the boundary to %d", *s.Payload.SceneBoundaryOffset)
	}
	a.settings.AutoSceneContextPruning = false
	a.autoSetSceneBoundaryOnInsert(s, "第三章 风\n灯灭了。", 300)
	if *s.Payload.SceneBoundaryOffset != 120 {
		t.Fatalf("the disabled setting still moved the boundary to %d", *s.Payload.SceneBoundaryOffset)
	}
	a.settings.AutoSceneContextPruning = true
	a.autoSetSceneBoundaryOnInsert(s, "\n\n***\n\n第二场", 400)
	if *s.Payload.SceneBoundaryOffset != 400 {
		t.Fatalf("a typographic break left the boundary at %d", *s.Payload.SceneBoundaryOffset)
	}
}

func TestSceneShiftFoldsEarlierTurnsIntoOneBridge(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("收起前场")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "第一场的开头"),
		models.NewChatMessage(models.RoleAssistant, "第一场的回复"),
		models.NewChatMessage(models.RoleUser, "接着写"),
		models.NewChatMessage(models.RoleAssistant, "采纳的正文"),
	}
	source := s.Payload.Messages[3].ID
	signal := &narrative.SceneTransitionSignal{
		Shifted: true, PreviousLayer: "canon_closed", TimeAnchor: "次日", NeutralBridge: "船已离港。",
	}
	a.applySceneShift(s, 640, source, signal)
	if s.Payload.SceneBoundaryOffset == nil || *s.Payload.SceneBoundaryOffset != 640 {
		t.Fatalf("boundary = %v", s.Payload.SceneBoundaryOffset)
	}
	for i := 0; i < 2; i++ {
		if s.Payload.Messages[i].ContextModeValue() != models.MessageContextExcluded {
			t.Fatalf("turn %d stayed %q", i, s.Payload.Messages[i].ContextModeValue())
		}
	}
	if s.Payload.Messages[2].ContextMode != models.MessageContextSummaryOnly ||
		s.Payload.Messages[2].PrunedSummary != "[次日] 船已离港。" {
		t.Fatalf("bridge = %+v", s.Payload.Messages[2])
	}
	if s.Payload.Messages[3].ContextModeValue() != models.MessageContextNormal {
		t.Fatalf("the adopted turn was pruned: %+v", s.Payload.Messages[3])
	}
}

func TestSceneShiftHonoursTheSettingAndWeakSignals(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("弱信号")
	s := a.session
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "开头"),
		models.NewChatMessage(models.RoleAssistant, "回复"),
	}
	source := s.Payload.Messages[1].ID
	a.settings.AutoSceneContextPruning = false
	a.applySceneShift(s, 100, source, &narrative.SceneTransitionSignal{Shifted: true})
	if s.Payload.SceneBoundaryOffset != nil || s.Payload.Messages[0].ContextModeValue() != models.MessageContextNormal {
		t.Fatal("the disabled setting still pruned the scene")
	}
	a.settings.AutoSceneContextPruning = true
	a.applySceneShift(s, 100, source, &narrative.SceneTransitionSignal{PreviousLayer: "canon_ongoing"})
	if s.Payload.SceneBoundaryOffset != nil {
		t.Fatal("a weak signal moved the boundary")
	}
	if s.Payload.Messages[0].ContextModeValue() != models.MessageContextNormal {
		t.Fatal("a weak signal pruned the transcript")
	}
}

func TestAutoPruneFoldsTheOnlyEarlierTurnIntoASummary(t *testing.T) {
	s := &Session{}
	s.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleAssistant, "开场"),
		models.NewChatMessage(models.RoleUser, "接着"),
	}
	if pruned := s.autoPruneMessagesBefore(s.Payload.Messages[1].ID, "桥"); pruned != 1 {
		t.Fatalf("pruned %d turns", pruned)
	}
	if s.Payload.Messages[0].ContextModeValue() != models.MessageContextSummaryOnly ||
		s.Payload.Messages[0].PrunedSummary != "桥" {
		t.Fatalf("the earlier turn = %+v", s.Payload.Messages[0])
	}
	if s.Payload.Messages[1].ContextModeValue() != models.MessageContextNormal {
		t.Fatal("the source turn was pruned")
	}
}
