package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

type streamStubClient struct {
	stubLLMClient
	events []llm.Event
}

func (s *streamStubClient) Stream(_ context.Context, _ llm.Request) <-chan llm.Event {
	ch := make(chan llm.Event, len(s.events))
	for _, ev := range s.events {
		ch <- ev
	}
	close(ch)
	return ch
}

func TestRewriteMessagesAndRequest(t *testing.T) {
	msgs := RewriteMessages(RewriteInput{
		Selected:      "他走了。",
		Before:        "门开了。",
		After:         "走廊很静。",
		StyleTemplate: "冷峻短句",
		FlavorRules:   "少用副词",
	})
	if len(msgs) != 2 {
		t.Fatalf("len(msgs) = %d, want 2", len(msgs))
	}
	if !strings.Contains(msgs[0].Content, "冷峻短句") || !strings.Contains(msgs[0].Content, "少用副词") {
		t.Fatalf("system message missing style/flavor: %q", msgs[0].Content)
	}
	if !strings.Contains(msgs[1].Content, "保留原意和人物视角") {
		t.Fatalf("expected default instruction, got %q", msgs[1].Content)
	}

	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.Model = "test"
	provider.Stream = true
	provider.MaxTokens = 200
	req := BuildRewriteRequest(provider, true, RewriteInput{Selected: "a"})
	if !req.Stream || req.MaxTokens != 1024 || !req.FailOnLength {
		t.Fatalf("unexpected request: stream=%v maxTokens=%d failOnLen=%v", req.Stream, req.MaxTokens, req.FailOnLength)
	}

	provider.MaxTokens = 32000
	req = BuildRewriteRequest(provider, false, RewriteInput{Selected: "a"})
	if req.Stream || req.MaxTokens != RewriteMaxTokens {
		t.Fatalf("unexpected capped request: stream=%v maxTokens=%d", req.Stream, req.MaxTokens)
	}
}

func TestRunRewriteCompleteAndStream(t *testing.T) {
	completeClient := &stubLLMClient{
		completeFn: func(_ context.Context, _ llm.Request) (string, error) {
			return "  改写完成  ", nil
		},
	}
	got, err := RunRewrite(context.Background(), completeClient, llm.Request{Stream: false}, nil)
	if err != nil || got != "改写完成" {
		t.Fatalf("complete = (%q, %v)", got, err)
	}

	var deltas []string
	streamClient := &streamStubClient{
		events: []llm.Event{
			{Type: llm.EventDelta, Text: "第一段"},
			{Type: llm.EventDelta, Text: "第二段"},
			{Type: llm.EventFinished},
		},
	}
	got, err = RunRewrite(context.Background(), streamClient, llm.Request{Stream: true}, func(d string) {
		deltas = append(deltas, d)
	})
	if err != nil || got != "第一段第二段" || len(deltas) != 2 {
		t.Fatalf("stream = (%q, %v, %+v)", got, err, deltas)
	}

	errStream := &streamStubClient{
		events: []llm.Event{{Type: llm.EventError, Err: errors.New("boom")}},
	}
	if _, err := RunRewrite(context.Background(), errStream, llm.Request{Stream: true}, nil); err == nil {
		t.Fatal("expected stream error")
	}
}
