package app

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestSwitchingBooksClearsViewCaches(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("第一本")
	a.writer.chatThinkingOpen = map[string]bool{"m1": true}
	a.writer.chatReplyOpen = map[string]bool{"m2": false}
	a.rules.cacheLoaded = true
	a.rules.cacheID = a.session.Project.ID
	a.rules.cacheWorld = models.NewWorldBook()
	a.rules.cacheWorld.LongTermRules = strings.Repeat("规则", 1000)
	a.rules.draft = "draft"
	other, err := a.ws.Store().CreateProject("第二本")
	if err != nil {
		t.Fatal(err)
	}
	a.shelf.RefreshProjects()
	a.shelf.loadProject(other)
	if a.writer.chatThinkingOpen != nil || a.writer.chatReplyOpen != nil {
		t.Fatalf("chat disclosure maps survived the book switch")
	}
	if a.rules.cacheLoaded || a.rules.cacheID != "" || len(a.rules.cacheWorld.LongTermRules) != 0 || a.rules.draft != "" {
		t.Fatalf("rules cache survived the book switch: loaded=%v id=%q draft=%q", a.rules.cacheLoaded, a.rules.cacheID, a.rules.draft)
	}
}

func TestStreamingBuffersCoalesceAndRelease(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("流式缓冲")
	s := a.session
	s.Streaming = true
	message := models.NewChatMessage(models.RoleAssistant, "")
	s.Payload.Messages = []models.ChatMessage{message}
	s.StreamingMessageID = message.ID
	for _, part := range []string{"第一", "段", "内容"} {
		s.appendContent(message.ID, part)
	}
	for _, part := range []string{"思考", "过程"} {
		s.appendReasoning(message.ID, part)
	}
	if got := s.Payload.Messages[0].Content(); got != "" {
		t.Fatalf("deltas were concatenated immediately: %q", got)
	}
	if len(s.streamContentBuf) == 0 || len(s.streamReasonBuf) == 0 {
		t.Fatalf("buffers missing: content=%d reason=%d", len(s.streamContentBuf), len(s.streamReasonBuf))
	}
	s.Sync(a)
	if got := s.Payload.Messages[0].Content(); got != "第一段内容" {
		t.Fatalf("content = %q", got)
	}
	if got := s.Payload.Messages[0].Reasoning(); got != "思考过程" {
		t.Fatalf("reasoning = %q", got)
	}
	if s.streamContentSet || s.streamReasonSet || len(s.streamContentBuf) != 0 || len(s.streamReasonBuf) != 0 {
		t.Fatal("flush left pending stream buffers")
	}
	s.appendContent(message.ID, "续")
	s.dropStreamBuffers()
	if got := s.Payload.Messages[0].Content(); got != "第一段内容续" {
		t.Fatalf("content after drop = %q", got)
	}
	if s.streamContentBuf != nil || s.streamReasonBuf != nil {
		t.Fatal("drop kept stream buffer capacity")
	}
}
