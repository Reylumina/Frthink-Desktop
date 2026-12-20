package app

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestSwitchingBooksClearsViewCaches(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("第一本")
	a.chatThinkingOpen = map[string]bool{"m1": true}
	a.chatReplyOpen = map[string]bool{"m2": false}
	a.rulesCacheLoaded = true
	a.rulesCacheID = a.session.Project.ID
	a.rulesCacheWorld = models.NewWorldBook()
	a.rulesCacheWorld.LongTermRules = strings.Repeat("规则", 1000)
	a.rulesDraft = "draft"
	other, err := a.store.CreateProject("第二本")
	if err != nil {
		t.Fatal(err)
	}
	a.RefreshProjects()
	a.loadProject(other)
	if a.chatThinkingOpen != nil || a.chatReplyOpen != nil {
		t.Fatalf("chat disclosure maps survived the book switch")
	}
	if a.rulesCacheLoaded || a.rulesCacheID != "" || len(a.rulesCacheWorld.LongTermRules) != 0 || a.rulesDraft != "" {
		t.Fatalf("rules cache survived the book switch: loaded=%v id=%q draft=%q", a.rulesCacheLoaded, a.rulesCacheID, a.rulesDraft)
	}
}

func TestWorldRefreshChunksMatchRuneRanges(t *testing.T) {
	text := strings.Repeat("雨😀a\n", 800)
	runes := []rune(text)
	chunks := worldRefreshChunks(text, 0, 1500, 200)
	for _, chunk := range chunks {
		want := string(runes[chunk.start:chunk.end])
		if got := chunk.textFrom(text); got != want {
			t.Fatalf("chunk [%d,%d) = %q, want %q", chunk.start, chunk.end, got, want)
		}
	}
	wantStarts, wantEnds := legacyRefreshChunkRanges(runes, 0, 1500, 200)
	if len(chunks) != len(wantStarts) {
		t.Fatalf("plan has %d chunks, legacy plan has %d", len(chunks), len(wantStarts))
	}
	for i, chunk := range chunks {
		if chunk.start != wantStarts[i] || chunk.end != wantEnds[i] {
			t.Fatalf("chunk %d = [%d,%d), want [%d,%d)", i, chunk.start, chunk.end, wantStarts[i], wantEnds[i])
		}
	}
	resumed := worldRefreshChunks(text, 300, 1500, 200)
	wantStarts, wantEnds = legacyRefreshChunkRanges(runes, 300, 1500, 200)
	if len(resumed) != len(wantStarts) {
		t.Fatalf("resumed plan has %d chunks, legacy plan has %d", len(resumed), len(wantStarts))
	}
	for i, chunk := range resumed {
		if chunk.start != wantStarts[i] || chunk.end != wantEnds[i] {
			t.Fatalf("resumed chunk %d = [%d,%d), want [%d,%d)", i, chunk.start, chunk.end, wantStarts[i], wantEnds[i])
		}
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

func legacyRefreshChunkRanges(runes []rune, start, size, overlap int) (starts, ends []int) {
	if start < 0 {
		start = 0
	}
	if size < 1000 {
		size = 1000
	}
	if overlap < 0 {
		overlap = 0
	}
	if overlap >= size/2 {
		overlap = size / 4
	}
	for pos := start; pos < len(runes); {
		end := min(pos+size, len(runes))
		if end < len(runes) {
			for cut := end; cut > pos+size*3/4; cut-- {
				if runes[cut-1] == '\n' {
					end = cut
					break
				}
			}
		}
		starts = append(starts, pos)
		ends = append(ends, end)
		if end >= len(runes) {
			break
		}
		next := end - overlap
		if next <= pos {
			next = end
		}
		pos = next
	}
	return starts, ends
}
